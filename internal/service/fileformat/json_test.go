package fileformat

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONFormat_CanHandle(t *testing.T) {
	f := &JSONFormat{}
	if !f.CanHandle(".json") {
		t.Error("should handle .json")
	}
	if f.CanHandle(".yaml") {
		t.Error("should not handle .yaml")
	}
}

func TestJSONFormat_Flatten(t *testing.T) {
	content := []byte(`{"name":"test","count":42,"nested":{"key":"val"},"items":[1,2,3]}`)
	f := &JSONFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "name"); !ok || v != "test" {
		t.Errorf("name = %v, want test", v)
	}
	if v, ok := findFlatPath(vals, "count"); !ok {
		t.Error("count not found")
	} else if v != json.Number("42") {
		t.Errorf("count = %v (%T), want json.Number(42)", v, v)
	}
	if v, ok := findFlatPath(vals, "nested.key"); !ok || v != "val" {
		t.Errorf("nested.key = %v, want val", v)
	}
}

func TestJSONFormat_LargeInteger(t *testing.T) {
	content := []byte(`{"block_number":9007199254740993}`)
	f := &JSONFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(vals) == 0 {
		t.Fatal("no values")
	}
	v, ok := findFlatPath(vals, "block_number")
	if !ok {
		t.Fatal("block_number not found")
	}
	num, ok := v.(json.Number)
	if !ok {
		t.Fatalf("block_number = %T, want json.Number", v)
	}
	if num.String() != "9007199254740993" {
		t.Errorf("block_number = %s, want 9007199254740993", num)
	}
}

func TestJSONFormat_BOM(t *testing.T) {
	content := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"key":"val"}`)...)
	f := &JSONFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "key"); !ok || v != "val" {
		t.Errorf("key = %v, want val", v)
	}
}

func TestJSONFormat_Apply(t *testing.T) {
	content := []byte(`{"replicas": 1, "image": {"tag": "v1"}}`)
	f := &JSONFormat{}
	updated, changes, err := f.Apply(content, []FileOperation{
		{Path: "replicas", Value: 3},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("got %d changes, want 1", len(changes))
	}
	if !json.Valid(updated) {
		t.Error("output is not valid JSON")
	}
	if !strings.Contains(string(updated), "3") {
		t.Error("updated value not in output")
	}
}

func TestJSONFormat_Apply_NewKey(t *testing.T) {
	content := []byte(`{"existing": "val"}`)
	f := &JSONFormat{}
	_, changes, err := f.Apply(content, []FileOperation{
		{Path: "new.key", Value: "hello"},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) == 0 {
		t.Fatal("expected one change, got none")
	}
	if changes[0].Previous != nil {
		t.Errorf("previous = %v, want nil", changes[0].Previous)
	}
}

func TestJSONFormat_Apply_Empty(t *testing.T) {
	f := &JSONFormat{}
	updated, _, err := f.Apply([]byte{}, []FileOperation{
		{Path: "key", Value: "value"},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !json.Valid(updated) {
		t.Error("output is not valid JSON")
	}
}

func TestJSONFormat_Flatten_Empty(t *testing.T) {
	f := &JSONFormat{}
	vals, err := f.Flatten([]byte{})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(vals) != 0 {
		t.Errorf("got %d values, want 0", len(vals))
	}
}

func TestJSONFormat_Apply_SetObjectValue(t *testing.T) {
	content := []byte(`{"config": {}}` + "\n")
	f := &JSONFormat{}
	// Simulate what CoerceValue produces for a JSON object
	ops := []FileOperation{
		{Kind: OpSet, Path: "config.teams", Value: &OrderedMap{
			Pairs: []OrderedMapPair{
				{Key: "name", Value: "devops"},
				{Key: "access", Value: "admin"},
			},
		}},
	}
	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	output := string(updated)
	// Must NOT contain "Pairs" or "Key" (struct field names)
	if strings.Contains(output, "Pairs") || strings.Contains(output, "\"Key\"") {
		t.Errorf("output contains OrderedMap struct fields instead of proper JSON:\n%s", output)
	}
	// Must contain the actual values
	if !strings.Contains(output, `"name"`) || !strings.Contains(output, `"devops"`) {
		t.Errorf("output missing expected values:\n%s", output)
	}
}

func TestJSONFormat_Flatten_Null(t *testing.T) {
	content := []byte(`{"key": null}`)
	f := &JSONFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "key"); !ok || v != nil {
		t.Errorf("key = %v, want nil", v)
	}
}
