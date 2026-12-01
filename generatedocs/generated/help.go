package generated

import (
	"strings"

	"github.com/qlik-oss/gopherciser/generatedocs/pkg/common"
)

func lookup(docs map[string]common.DocEntry, name string) (common.DocEntry, bool) {
	doc, ok := docs[name]
	if !ok {
		doc, ok = docs[strings.ToLower(name)]
	}
	return doc, ok
}

// Help returns markdown help for name in docs. If schedType names a scheduler, its help is appended.
func Help(docs map[string]common.DocEntry, name, schedType string) (string, bool) {
	doc, ok := lookup(docs, name)
	if !ok {
		return "", false
	}
	entries := []common.DocEntry{doc}
	if schedType != "" {
		if sched, ok := lookup(Schedulers, schedType); ok {
			entries = append(entries, sched)
		}
	}
	parts := make([]string, 0, 3*len(entries))
	for _, e := range entries {
		for _, part := range []string{e.Description, e.Params, e.Examples} {
			if part != "" {
				parts = append(parts, part)
			}
		}
	}
	return strings.Join(parts, "\n\n"), true
}
