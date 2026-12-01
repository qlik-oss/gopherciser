package statistics

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/qlik-oss/gopherciser/atomichandlers"
)

// CustomCounterPrefix is prepended to custom counter names when used as log info type and short summary title
const CustomCounterPrefix = "Custom_"

type (
	// CustomCounters holds named counters registered by actions or extensions, e.g. actions defined in other modules.
	// Counters are created on first use and are safe for concurrent use. The zero value is ready to use.
	//
	// Two kinds of counters exist:
	//   - Counter: a single named numeric counter.
	//   - Group: a named set of numeric counters keyed by label, e.g. visited objects per type.
	//
	// A name is either a Counter or a Group, the first call decides which. At the end of the execution each counter
	// is logged as an info row and added to the summary, with CustomCounterPrefix prepended to the name, so custom
	// rows can't clash with built-in rows, e.g. "VisitedObjects" is logged as "Custom_VisitedObjects".
	CustomCounters struct {
		// counters is a lazily created *sync.Map, name -> *atomichandlers.AtomicCounter or *CounterGroup. Kept behind
		// a pointer so structs embedding ExecutionCounters (e.g. config.Config) can still be passed by value.
		counters atomic.Value
	}

	// CounterGroup is a named set of counters keyed by label, e.g. number of visited objects per type.
	// Safe for concurrent use.
	CounterGroup struct {
		counters sync.Map // label -> *atomichandlers.AtomicCounter
	}
)

// Counter returns the custom counter with name, the counter is created if it does not exist. The returned counter can
// be kept and used directly to avoid the name lookup on hot paths. Panics if name is already registered as a Group.
func (custom *CustomCounters) Counter(name string) *atomichandlers.AtomicCounter {
	return getOrAdd(custom, name, func() *atomichandlers.AtomicCounter { return &atomichandlers.AtomicCounter{} })
}

// Group returns the custom counter group with name, the group is created if it does not exist. The returned group can
// be kept and used directly to avoid the name lookup on hot paths. Panics if name is already registered as a Counter.
func (custom *CustomCounters) Group(name string) *CounterGroup {
	return getOrAdd(custom, name, func() *CounterGroup { return &CounterGroup{} })
}

// getMap returns the map of counters, creating it on first use
func (custom *CustomCounters) getMap() *sync.Map {
	if m, ok := custom.counters.Load().(*sync.Map); ok {
		return m
	}
	custom.counters.CompareAndSwap(nil, &sync.Map{})
	return custom.counters.Load().(*sync.Map)
}

func getOrAdd[T any](custom *CustomCounters, name string, newT func() T) T {
	v, ok := custom.getMap().Load(name)
	if !ok {
		v, _ = custom.getMap().LoadOrStore(name, newT())
	}
	return mustType[T](name, v)
}

func mustType[T any](name string, v any) T {
	t, ok := v.(T)
	if !ok {
		var expected T
		panic(fmt.Sprintf("custom counter<%s> is registered as %T, not %T", name, v, expected))
	}
	return t
}

// Names returns sorted names of all registered custom counters and groups
func (custom *CustomCounters) Names() []string {
	names := make([]string, 0)
	custom.getMap().Range(func(key, _ any) bool {
		names = append(names, key.(string))
		return true
	})
	sort.Strings(names)
	return names
}

// Value returns current value of the Counter with name, 0 if no such Counter exists. Does not create the counter.
func (custom *CustomCounters) Value(name string) uint64 {
	v, ok := custom.getMap().Load(name)
	if !ok {
		return 0
	}
	counter, ok := v.(*atomichandlers.AtomicCounter)
	if !ok {
		return 0
	}
	return counter.Current()
}

// Values returns current values of the Group with name, nil if no such Group exists. Does not create the group.
func (custom *CustomCounters) Values(name string) map[string]uint64 {
	v, ok := custom.getMap().Load(name)
	if !ok {
		return nil
	}
	group, ok := v.(*CounterGroup)
	if !ok {
		return nil
	}
	return group.Values()
}

// String returns value of custom counter or group with name, empty string if it does not exist. A Group is formatted
// as "label1: value1, label2: value2" sorted by label.
func (custom *CustomCounters) String(name string) string {
	v, ok := custom.getMap().Load(name)
	if !ok {
		return ""
	}
	switch c := v.(type) {
	case *atomichandlers.AtomicCounter:
		return c.String()
	case *CounterGroup:
		return c.String()
	}
	return ""
}

// Counter returns counter for label, the counter is created if it does not exist
func (group *CounterGroup) Counter(label string) *atomichandlers.AtomicCounter {
	if v, ok := group.counters.Load(label); ok {
		return v.(*atomichandlers.AtomicCounter)
	}
	v, _ := group.counters.LoadOrStore(label, &atomichandlers.AtomicCounter{})
	return v.(*atomichandlers.AtomicCounter)
}

// Inc increases counter for label by 1 and returns the new value
func (group *CounterGroup) Inc(label string) uint64 {
	return group.Counter(label).Inc()
}

// Add value to counter for label and returns the new value
func (group *CounterGroup) Add(label string, u uint64) uint64 {
	return group.Counter(label).Add(u)
}

// Value returns current value for label, 0 if label does not exist
func (group *CounterGroup) Value(label string) uint64 {
	v, ok := group.counters.Load(label)
	if !ok {
		return 0
	}
	return v.(*atomichandlers.AtomicCounter).Current()
}

// Values returns a snapshot of current values per label
func (group *CounterGroup) Values() map[string]uint64 {
	values := make(map[string]uint64)
	group.counters.Range(func(key, value any) bool {
		values[key.(string)] = value.(*atomichandlers.AtomicCounter).Current()
		return true
	})
	return values
}

// Total returns sum of all counters in group
func (group *CounterGroup) Total() uint64 {
	var total uint64
	group.counters.Range(func(_, value any) bool {
		total += value.(*atomichandlers.AtomicCounter).Current()
		return true
	})
	return total
}

// String returns group values formatted as "label1: value1, label2: value2" sorted by label
func (group *CounterGroup) String() string {
	values := group.Values()
	labels := make([]string, 0, len(values))
	for label := range values {
		labels = append(labels, label)
	}
	sort.Strings(labels)

	var buf strings.Builder
	for i, label := range labels {
		if i > 0 {
			buf.WriteString(", ")
		}
		fmt.Fprintf(&buf, "%s: %d", label, values[label])
	}
	return buf.String()
}
