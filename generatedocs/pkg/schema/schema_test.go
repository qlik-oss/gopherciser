package schema

import (
	"encoding/json"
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
	if _, ok := duration["type"]; ok {
		t.Errorf("iterationtimebuffer.duration should not have a type (custom unmarshaler): %v", duration)
	}

	login := props["loginSettings"].(map[string]any)
	loginProps := login["properties"].(map[string]any)
	if loginProps["type"] == nil || loginProps["settings"] == nil {
		t.Errorf("loginSettings should have type and settings: %v", loginProps)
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
}
