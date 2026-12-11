package schema

import (
	"encoding/json"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/pkg/errors"
	"github.com/qlik-oss/gopherciser/enummap"
	"github.com/qlik-oss/gopherciser/generatedocs/generated"
	"github.com/qlik-oss/gopherciser/generatedocs/pkg/common"
	"github.com/qlik-oss/gopherciser/scenario"
	"github.com/qlik-oss/gopherciser/scheduler"
	"github.com/qlik-oss/gopherciser/users"
)

type (
	obj map[string]any

	enumer interface{ GetEnumMap() *enummap.EnumMap }

	unmarshaler interface{ UnmarshalJSON([]byte) error }
)

const actionRef = "#/definitions/action"

// anyType accepts every JSON type, for values parsed by custom unmarshalers.
var anyType = []string{"object", "array", "string", "number", "boolean", "null"}

var actionType = reflect.TypeFor[scenario.Action]()

// Generate returns a draft-07 JSON schema of the registered actions, schedulers and config sections.
func Generate(d generated.DocSet) ([]byte, error) {
	fields, err := common.Fields()
	if err != nil {
		return nil, errors.WithStack(err)
	}

	properties := obj{}
	for name, field := range fields {
		switch name {
		case "scenario":
			properties[name] = obj{"type": "array", "items": obj{"$ref": actionRef}}
		case "scheduler":
			properties[name] = schedulerSchema(d)
		case "loginSettings":
			properties[name] = loginSettingsSchema(reflect.TypeOf(field), d)
		default:
			prop := walk(reflect.TypeOf(field), d.Params)
			prop["type"] = "object"
			prop["defaultSnippets"] = []obj{{"label": name, "description": firstSentence(d.Config[name].Description), "body": defaults(field)}}
			properties[name] = prop
		}
	}

	return json.MarshalIndent(obj{
		"$schema":     "http://json-schema.org/draft-07/schema#",
		"title":       "Gopherciser script",
		"type":        "object",
		"properties":  properties,
		"definitions": obj{"action": actionSchema(d)},
	}, "", "  ")
}

func actionSchema(d generated.DocSet) obj {
	actions := common.Actions()
	names := common.ActionStrings()
	branches := make([]obj, 0, len(names))
	snippets := make([]obj, 0, len(names))
	for _, name := range names {
		snippets = append(snippets, actionSnippet(name, actions[name], d.Actions[name].Description))
		settings := structSchema(reflect.TypeOf(actions[name]), d.Params)
		withDescription(settings, d.Actions[name].Description)
		branches = append(branches, branch("action", name, obj{"properties": obj{"settings": settings}}))
	}
	return obj{
		"type": "object",
		"properties": obj{
			"action":   obj{"type": "string", "examples": names, "pattern": caseInsensitive(names...), "patternErrorMessage": "Unknown action"},
			"label":    obj{"type": "string"},
			"disabled": obj{"type": "boolean"},
			"settings": obj{"type": "object"},
		},
		"required":        []string{"action"},
		"allOf":           branches,
		"defaultSnippets": snippets,
	}
}

func actionSnippet(name string, settings any, description string) obj {
	body := obj{"action": name, "label": "$1"}
	if v := defaults(settings); v != nil {
		body["settings"] = v
	}
	return obj{"label": name, "description": firstSentence(description), "body": body}
}

func defaults(v any) any {
	if rv := reflect.ValueOf(v); rv.Kind() != reflect.Pointer {
		cp := reflect.New(rv.Type())
		cp.Elem().Set(rv)
		v = cp.Interface()
	}
	fillNilSlices(reflect.ValueOf(v), map[uintptr]bool{})
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return escapeSnippet(out)
}

func firstSentence(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	return ""
}

func fillNilSlices(v reflect.Value, seen map[uintptr]bool) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() && !seen[v.Pointer()] {
			seen[v.Pointer()] = true
			fillNilSlices(v.Elem(), seen)
		}
	case reflect.Struct:
		for _, f := range v.Fields() {
			fillNilSlices(f, seen)
		}
	case reflect.Slice:
		if v.IsNil() && v.CanSet() {
			v.Set(reflect.MakeSlice(v.Type(), 0, 0))
		}
	}
}

func escapeSnippet(v any) any {
	switch v := v.(type) {
	case string:
		return strings.NewReplacer(`\`, `\\`, "$", `\$`, "}", `\}`).Replace(v)
	case []any:
		for i := range v {
			v[i] = escapeSnippet(v[i])
		}
	case map[string]any:
		for k := range v {
			if v[k] == nil {
				delete(v, k)
				continue
			}
			v[k] = escapeSnippet(v[k])
		}
	}
	return v
}

func schedulerSchema(d generated.DocSet) obj {
	scheds := common.Schedulers()
	names := make([]string, 0, len(scheds))
	for name := range scheds {
		names = append(names, name)
	}
	sort.Strings(names)

	branches := make([]obj, 0, len(names))
	snippets := make([]obj, 0, len(names))
	for _, name := range names {
		handler := scheduler.SchedHandler(name)
		marshaled, _ := defaults(handler).(map[string]any)
		snippets = append(snippets, obj{"label": name, "description": firstSentence(d.Schedulers[name].Description), "body": obj{"type": name, "settings": marshaled["settings"]}})
		then := structSchema(reflect.TypeOf(scheduler.SchedHandler(name)), d.Params)
		withDescription(then, d.Schedulers[name].Description)
		branches = append(branches, branch("type", name, then))
	}
	return obj{
		"type":            "object",
		"properties":      obj{"type": obj{"type": "string", "enum": names}},
		"required":        []string{"type"},
		"allOf":           branches,
		"defaultSnippets": snippets,
	}
}

func loginSettingsSchema(t reflect.Type, d generated.DocSet) obj {
	s := walk(t, d.Params)
	s["type"] = "object"
	enum := users.Type(0).GetEnumMap()
	names := enum.Keys()
	sort.Strings(names)

	var branches, snippets []obj
	for _, name := range names {
		i, err := enum.Int(name)
		if err != nil {
			continue
		}
		handler := users.UserGenHandler(users.Type(i))
		if handler == nil {
			continue
		}
		body := obj{"type": name}
		if v := defaults(handler); v != nil {
			body["settings"] = v
		}
		snippets = append(snippets, obj{"label": name, "description": firstSentence(d.Config["loginSettings"].Description), "body": body})
		branches = append(branches, branch("type", name, obj{"properties": obj{"settings": structSchema(reflect.TypeOf(handler), d.Params)}}))
	}
	s["properties"].(obj)["type"] = obj{"type": "string", "examples": names, "pattern": caseInsensitive(names...), "patternErrorMessage": "Unknown login type"}
	s["allOf"] = branches
	s["defaultSnippets"] = snippets
	return s
}

// branch applies then when the string property key matches name. Every node has a
// type because JsonTools rejects schemas without one.
func branch(key, name string, then obj) obj {
	then["type"] = "object"
	return obj{
		"type": "object",
		"if": obj{
			"type":       "object",
			"properties": obj{key: obj{"type": "string", "pattern": caseInsensitive(name)}},
			"required":   []string{key},
		},
		"then": then,
	}
}

func caseInsensitive(names ...string) string {
	var b strings.Builder
	b.WriteString("^(?:")
	for i, s := range names {
		if i > 0 {
			b.WriteByte('|')
		}
		for _, r := range s {
			if unicode.IsLetter(r) {
				b.WriteByte('[')
				b.WriteRune(unicode.ToLower(r))
				b.WriteRune(unicode.ToUpper(r))
				b.WriteByte(']')
			} else {
				b.WriteString(regexp.QuoteMeta(string(r)))
			}
		}
	}
	b.WriteString(")$")
	return b.String()
}

func withDescription(s obj, text string) {
	if text != "" {
		s["description"] = text
		s["markdownDescription"] = text
	}
}

func docs(params map[string][]string, key string) string {
	lines := params[key]
	if len(lines) == 0 {
		return ""
	}
	var text strings.Builder
	text.WriteString(lines[0])
	for _, line := range lines[1:] {
		text.WriteString("\n- ")
		text.WriteString(line)
	}
	return text.String()
}

func walk(t reflect.Type, params map[string][]string) obj {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == actionType {
		return obj{"$ref": actionRef}
	}
	if e, ok := reflect.TypeAssert[enumer](reflect.New(t)); ok {
		keys := e.GetEnumMap().Keys()
		sort.Strings(keys)
		return obj{"type": "string", "enum": keys}
	}

	if _, ok := reflect.TypeAssert[unmarshaler](reflect.New(t)); ok {
		if t.Kind() != reflect.Struct {
			return obj{"type": anyType}
		}
		s := structSchema(t, params)
		s["type"] = anyType
		return s
	}

	switch t.Kind() {
	case reflect.Struct:
		return structSchema(t, params)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return obj{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return obj{"type": "number"}
	case reflect.Bool:
		return obj{"type": "boolean"}
	case reflect.String:
		return obj{"type": "string"}
	case reflect.Slice, reflect.Array:
		return obj{"type": "array", "items": walk(t.Elem(), params)}
	case reflect.Map:
		return obj{"type": "object", "additionalProperties": walk(t.Elem(), params)}
	}
	return obj{"type": anyType}
}

func structSchema(t reflect.Type, params map[string][]string) obj {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	properties := obj{}
	addFields(t, params, properties)
	return obj{"type": "object", "properties": properties}
}

func addFields(t reflect.Type, params map[string][]string, properties obj) {
	if t.String() == "synced.Template" {
		return
	}
	for field := range t.Fields() {
		field := field
		name, ignore := common.JsonTagName(field.Tag)
		if ignore || (field.PkgPath != "" && !field.Anonymous) {
			continue
		}

		docKey, flags, _ := strings.Cut(field.Tag.Get("doc-key"), ",")
		if strings.Contains(flags, "recursive") {
			continue
		}

		if field.Anonymous && name == "" {
			ft := field.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				addFields(ft, params, properties)
			}
			continue
		}
		if name == "" {
			name = field.Name
		}

		prop := walk(field.Type, params)
		withDescription(prop, docs(params, docKey))
		properties[name] = prop
	}
}
