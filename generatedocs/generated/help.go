package generated

import (
	"strings"

	"github.com/qlik-oss/gopherciser/generatedocs/pkg/common"
)

type DocSet struct {
	Actions    map[string]common.DocEntry
	Config     map[string]common.DocEntry
	Schedulers map[string]common.DocEntry
	Params     map[string][]string
}

var docs = DocSet{Actions: Actions, Config: Config, Schedulers: Schedulers, Params: Params}

func SetDocs(d DocSet) { docs = d }

func Docs() DocSet { return docs }

func lookup(docs map[string]common.DocEntry, name string) (common.DocEntry, bool) {
	doc, ok := docs[name]
	if !ok {
		doc, ok = docs[strings.ToLower(name)]
	}
	return doc, ok
}

// Help returns markdown help for name in entries. If schedType names a scheduler, its help is appended.
func Help(entries map[string]common.DocEntry, name, schedType string) (string, bool) {
	doc, ok := lookup(entries, name)
	if !ok {
		return "", false
	}
	list := []common.DocEntry{doc}
	if schedType != "" {
		if sched, ok := lookup(docs.Schedulers, schedType); ok {
			list = append(list, sched)
		}
	}
	parts := make([]string, 0, 3*len(list))
	for _, e := range list {
		for _, part := range []string{e.Description, e.Params, e.Examples} {
			if part != "" {
				parts = append(parts, part)
			}
		}
	}
	return strings.Join(parts, "\n\n"), true
}
