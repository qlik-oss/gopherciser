package schema

import (
	"encoding/json"
	"fmt"
	"regexp"
	"testing"

	"github.com/qlik-oss/gopherciser/generatedocs/generated"
)

func TestGenerate(t *testing.T) {
	out, err := Generate(generated.Docs())
	if err != nil {
		t.Fatal(err)
	}
	var s obj
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}

	props := s["properties"].(map[string]any)
	branch := func(section, key, pattern string) map[string]any {
		node := props[section].(map[string]any)
		if section == "scenario" {
			node = s["definitions"].(map[string]any)["action"].(map[string]any)
		}
		all := node["allOf"].([]any)
		for _, b := range all {
			ifProps := b.(map[string]any)["if"].(map[string]any)["properties"].(map[string]any)
			if ifProps[key].(map[string]any)["pattern"] == pattern {
				return b.(map[string]any)["then"].(map[string]any)
			}
		}
		t.Fatalf("no %s branch for %s", section, pattern)
		return nil
	}

	actionProp := s["definitions"].(map[string]any)["action"].(map[string]any)["properties"].(map[string]any)["action"].(map[string]any)
	actionRe := regexp.MustCompile(actionProp["pattern"].(string))
	for in, want := range map[string]bool{"openapp": true, "OpenApp": true, "notanaction": false, "openappx": false} {
		if actionRe.MatchString(in) != want {
			t.Errorf("action pattern match of %q should be %v", in, want)
		}
	}

	openapp := branch("scenario", "action", caseInsensitive("openapp"))
	settings := openapp["properties"].(map[string]any)["settings"].(map[string]any)["properties"].(map[string]any)
	appmode, ok := settings["appmode"].(map[string]any)
	if !ok || appmode["description"] == "" {
		t.Errorf("openapp appmode missing or without description: %v", settings["appmode"])
	}
	if appmode["enum"] == nil {
		t.Errorf("openapp appmode should be an enum: %v", appmode)
	}

	if ref := props["scenario"].(map[string]any)["items"].(map[string]any)["$ref"]; ref != "#/definitions/action" {
		t.Errorf("scenario items should reference action definition: %v", ref)
	}
	iterated := branch("scenario", "action", caseInsensitive("iterated"))
	actions := iterated["properties"].(map[string]any)["settings"].(map[string]any)["properties"].(map[string]any)["actions"].(map[string]any)
	if ref := actions["items"].(map[string]any)["$ref"]; ref != "#/definitions/action" {
		t.Errorf("iterated actions items should reference action definition: %v", actions)
	}

	var openappSnippet map[string]any
	for _, sn := range s["definitions"].(map[string]any)["action"].(map[string]any)["defaultSnippets"].([]any) {
		if sn.(map[string]any)["label"] == "openapp" {
			openappSnippet = sn.(map[string]any)
		}
	}
	if openappSnippet == nil {
		t.Fatal("no openapp snippet")
	}
	body := openappSnippet["body"].(map[string]any)
	if body["action"] != "openapp" {
		t.Errorf("openapp snippet action: %v", body)
	}
	if _, ok := body["settings"].(map[string]any); !ok {
		t.Errorf("openapp snippet should have settings object: %v", body)
	}

	var simpleSnippet map[string]any
	for _, sn := range props["scheduler"].(map[string]any)["defaultSnippets"].([]any) {
		if sn.(map[string]any)["label"] == "simple" {
			simpleSnippet = sn.(map[string]any)["body"].(map[string]any)
		}
	}
	if simpleSnippet["type"] != "simple" {
		t.Errorf("simple scheduler snippet type: %v", simpleSnippet)
	}
	if _, ok := simpleSnippet["settings"].(map[string]any); !ok {
		t.Errorf("simple scheduler snippet should have settings object: %v", simpleSnippet)
	}

	simple := branch("scheduler", "type", caseInsensitive("simple"))
	timeBuf := simple["properties"].(map[string]any)["iterationtimebuffer"].(map[string]any)["properties"].(map[string]any)
	duration := timeBuf["duration"].(map[string]any)
	if _, ok := duration["type"].([]any); !ok {
		t.Errorf("iterationtimebuffer.duration should accept any type (custom unmarshaler): %v", duration)
	}

	login := props["loginSettings"].(map[string]any)
	loginProps := login["properties"].(map[string]any)
	if loginProps["type"] == nil || loginProps["settings"] == nil {
		t.Errorf("loginSettings should have type and settings: %v", loginProps)
	}
	loginTypeRe := regexp.MustCompile(loginProps["type"].(map[string]any)["pattern"].(string))
	for in, want := range map[string]bool{"prefix": true, "Prefix": true, "nosuchtype": false} {
		if loginTypeRe.MatchString(in) != want {
			t.Errorf("login type pattern match of %q should be %v", in, want)
		}
	}
	prefix := branch("loginSettings", "type", caseInsensitive("prefix"))
	prefixSettings := prefix["properties"].(map[string]any)["settings"].(map[string]any)["properties"].(map[string]any)
	if prefixSettings["prefix"] == nil {
		t.Errorf("prefix settings should have prefix: %v", prefixSettings)
	}

	conn := props["connectionSettings"].(map[string]any)
	if len(conn["properties"].(map[string]any)) == 0 {
		t.Errorf("connectionSettings should have properties: %v", conn)
	}
	if len(conn["defaultSnippets"].([]any)) == 0 {
		t.Errorf("connectionSettings should have a snippet: %v", conn)
	}

	var check func(path string, n any)
	check = func(path string, n any) {
		m, ok := n.(map[string]any)
		if !ok {
			return
		}
		if !hasAny(m, "$ref", "anyOf", "type", "enum") {
			t.Errorf("schema node without $ref, anyOf, type or enum (rejected by JsonTools): %s", path)
		}
		for _, key := range []string{"properties", "definitions"} {
			children, _ := m[key].(map[string]any)
			for name, child := range children {
				check(path+"/"+key+"/"+name, child)
			}
		}
		for _, key := range []string{"items", "additionalProperties", "if", "then"} {
			check(path+"/"+key, m[key])
		}
		for _, key := range []string{"allOf", "anyOf"} {
			children, _ := m[key].([]any)
			for i, child := range children {
				check(fmt.Sprintf("%s/%s/%d", path, key, i), child)
			}
		}
	}
	check("", s)
}

func hasAny(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}
