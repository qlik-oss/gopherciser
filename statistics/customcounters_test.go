package statistics

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func TestCustomCounter(t *testing.T) {
	var counters ExecutionCounters

	if v := counters.Custom.Value("Missing"); v != 0 {
		t.Errorf("expected missing counter to be 0, was %d", v)
	}
	if names := counters.Custom.Names(); len(names) != 0 {
		t.Errorf("expected no custom counters, got %v", names)
	}

	counter := counters.Custom.Counter("MyCounter")
	counter.Inc()
	counters.Custom.Counter("MyCounter").Add(2)

	if v := counters.Custom.Value("MyCounter"); v != 3 {
		t.Errorf("expected MyCounter to be 3, was %d", v)
	}
	if s := counters.Custom.String("MyCounter"); s != "3" {
		t.Errorf("expected MyCounter string to be <3>, was <%s>", s)
	}
	if values := counters.Custom.Values("MyCounter"); values != nil {
		t.Errorf("expected Values of a Counter to be nil, was %v", values)
	}
	if names := counters.Custom.Names(); !reflect.DeepEqual(names, []string{"MyCounter"}) {
		t.Errorf("expected names [MyCounter], got %v", names)
	}
}

func TestCustomCounterGroup(t *testing.T) {
	var counters ExecutionCounters

	if values := counters.Custom.Values("VisitedObjects"); values != nil {
		t.Errorf("expected missing group to be nil, was %v", values)
	}

	group := counters.Custom.Group("VisitedObjects")
	group.Inc("Sheets")
	group.Inc("Objects")
	group.Add("Objects", 2)
	counters.Custom.Group("VisitedObjects").Inc("Sheets")

	expected := map[string]uint64{"Objects": 3, "Sheets": 2}
	if values := counters.Custom.Values("VisitedObjects"); !reflect.DeepEqual(values, expected) {
		t.Errorf("expected values %v, got %v", expected, values)
	}
	if v := group.Value("Objects"); v != 3 {
		t.Errorf("expected Objects to be 3, was %d", v)
	}
	if v := group.Value("Variables"); v != 0 {
		t.Errorf("expected Variables to be 0, was %d", v)
	}
	if total := group.Total(); total != 5 {
		t.Errorf("expected total 5, was %d", total)
	}
	if s := counters.Custom.String("VisitedObjects"); s != "Objects: 3, Sheets: 2" {
		t.Errorf("unexpected group string <%s>", s)
	}
	if v := counters.Custom.Value("VisitedObjects"); v != 0 {
		t.Errorf("expected Value of a Group to be 0, was %d", v)
	}
	if s := counters.Custom.String("Missing"); s != "" {
		t.Errorf("expected missing counter string to be empty, was <%s>", s)
	}
	if names := counters.Custom.Names(); len(names) != 1 {
		t.Errorf("read functions should not create counters, got names %v", names)
	}
}

func TestCustomCounterKindMismatch(t *testing.T) {
	var custom CustomCounters
	custom.Counter("Name")

	defer func() {
		if recover() == nil {
			t.Error("expected panic when using Counter name as Group")
		}
	}()
	custom.Group("Name")
}

func TestCustomCountersConcurrent(t *testing.T) {
	var counters ExecutionCounters

	const (
		workers    = 32
		iterations = 1000
		labels     = 4
	)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				counters.Custom.Counter("Plain").Inc()
				counters.Custom.Group("Grouped").Inc(fmt.Sprintf("label-%d", (w+i)%labels))
				_ = counters.Custom.Names()
				_ = counters.Custom.String("Grouped")
				_ = counters.Custom.Values("Grouped")
			}
		}(w)
	}
	wg.Wait()

	if v := counters.Custom.Value("Plain"); v != workers*iterations {
		t.Errorf("expected Plain to be %d, was %d", workers*iterations, v)
	}
	values := counters.Custom.Values("Grouped")
	if len(values) != labels {
		t.Errorf("expected %d labels, got %v", labels, values)
	}
	if total := counters.Custom.Group("Grouped").Total(); total != workers*iterations {
		t.Errorf("expected Grouped total to be %d, was %d", workers*iterations, total)
	}
}

func BenchmarkCustomGroupInc(b *testing.B) {
	var counters ExecutionCounters
	counters.Custom.Group("VisitedObjects").Inc("Objects")
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			counters.Custom.Group("VisitedObjects").Inc("Objects")
		}
	})
}
