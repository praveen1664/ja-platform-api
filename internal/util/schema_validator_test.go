package util

import (
	"strings"
	"testing"
)

const testSchema = `{
	"$schema": "http://json-schema.org/draft-07/schema#",
	"type": "object",
	"required": ["name", "age"],
	"additionalProperties": false,
	"properties": {
		"name": { "type": "string", "minLength": 1 },
		"age": { "type": "integer", "minimum": 0 },
		"email": { "type": "string" }
	}
}`

func TestNewSchemaValidatorFromContent(t *testing.T) {
	t.Run("valid schema", func(t *testing.T) {
		v, err := NewSchemaValidatorFromContent([]byte(testSchema))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if v == nil {
			t.Fatal("expected non-nil validator")
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		_, err := NewSchemaValidatorFromContent([]byte("{not valid json"))
		if err == nil {
			t.Fatal("expected error for invalid JSON")
		}
		if !strings.Contains(err.Error(), "failed to parse schema JSON") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("invalid schema", func(t *testing.T) {
		// Valid JSON but bad schema reference
		_, err := NewSchemaValidatorFromContent([]byte(`{"$ref": "file:///nonexistent"}`))
		if err == nil {
			t.Fatal("expected error for invalid schema reference")
		}
	})
}

func TestSchemaValidator_Validate(t *testing.T) {
	v, err := NewSchemaValidatorFromContent([]byte(testSchema))
	if err != nil {
		t.Fatalf("setup error: %v", err)
	}

	t.Run("valid data", func(t *testing.T) {
		data := map[string]interface{}{
			"name": "Alice",
			"age":  30,
		}
		if err := v.Validate(data); err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	})

	t.Run("valid data with optional field", func(t *testing.T) {
		data := map[string]interface{}{
			"name":  "Bob",
			"age":   25,
			"email": "bob@example.com",
		}
		if err := v.Validate(data); err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	})

	t.Run("missing required field", func(t *testing.T) {
		data := map[string]interface{}{
			"name": "Charlie",
		}
		err := v.Validate(data)
		if err == nil {
			t.Fatal("expected error for missing required field")
		}
		if !strings.Contains(err.Error(), "age") {
			t.Errorf("expected error about 'age', got %v", err)
		}
	})

	t.Run("wrong type", func(t *testing.T) {
		data := map[string]interface{}{
			"name": "Dave",
			"age":  "not-a-number",
		}
		err := v.Validate(data)
		if err == nil {
			t.Fatal("expected error for wrong type")
		}
		if !strings.Contains(err.Error(), "schema validation failed") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("additional property not allowed", func(t *testing.T) {
		data := map[string]interface{}{
			"name":    "Eve",
			"age":     28,
			"unknown": "field",
		}
		err := v.Validate(data)
		if err == nil {
			t.Fatal("expected error for additional property")
		}
	})

	t.Run("empty name fails minLength", func(t *testing.T) {
		data := map[string]interface{}{
			"name": "",
			"age":  20,
		}
		err := v.Validate(data)
		if err == nil {
			t.Fatal("expected error for empty name")
		}
	})

	t.Run("negative age fails minimum", func(t *testing.T) {
		data := map[string]interface{}{
			"name": "Frank",
			"age":  -1,
		}
		err := v.Validate(data)
		if err == nil {
			t.Fatal("expected error for negative age")
		}
	})
}

func TestSchemaValidator_ValidateYAML(t *testing.T) {
	v, err := NewSchemaValidatorFromContent([]byte(testSchema))
	if err != nil {
		t.Fatalf("setup error: %v", err)
	}

	t.Run("valid YAML", func(t *testing.T) {
		yaml := []byte("name: Alice\nage: 30\n")
		if err := v.ValidateYAML(yaml); err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	})

	t.Run("valid YAML with optional field", func(t *testing.T) {
		yaml := []byte("name: Bob\nage: 25\nemail: bob@example.com\n")
		if err := v.ValidateYAML(yaml); err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	})

	t.Run("invalid YAML syntax", func(t *testing.T) {
		yaml := []byte("name: [invalid\n")
		err := v.ValidateYAML(yaml)
		if err == nil {
			t.Fatal("expected error for invalid YAML")
		}
		if !strings.Contains(err.Error(), "failed to parse YAML") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("YAML missing required field", func(t *testing.T) {
		yaml := []byte("name: Charlie\n")
		err := v.ValidateYAML(yaml)
		if err == nil {
			t.Fatal("expected error for missing required field")
		}
		if !strings.Contains(err.Error(), "age") {
			t.Errorf("expected error about 'age', got %v", err)
		}
	})
}

func TestConvertYAMLToJSONCompatible(t *testing.T) {
	t.Run("map[interface{}]interface{} is converted", func(t *testing.T) {
		input := map[interface{}]interface{}{
			"key1": "value1",
			42:     "numeric-key",
			"nested": map[interface{}]interface{}{
				"inner": "value",
			},
		}
		result := convertYAMLToJSONCompatible(input)
		m, ok := result.(map[string]interface{})
		if !ok {
			t.Fatalf("expected map[string]interface{}, got %T", result)
		}
		if m["key1"] != "value1" {
			t.Errorf("key1: got %v", m["key1"])
		}
		if m["42"] != "numeric-key" {
			t.Errorf("42: got %v", m["42"])
		}
		nested, ok := m["nested"].(map[string]interface{})
		if !ok {
			t.Fatalf("expected nested map[string]interface{}")
		}
		if nested["inner"] != "value" {
			t.Errorf("nested.inner: got %v", nested["inner"])
		}
	})

	t.Run("slice elements are converted", func(t *testing.T) {
		input := []interface{}{
			map[interface{}]interface{}{"a": "b"},
			"plain",
		}
		result := convertYAMLToJSONCompatible(input)
		arr, ok := result.([]interface{})
		if !ok {
			t.Fatalf("expected []interface{}, got %T", result)
		}
		m, ok := arr[0].(map[string]interface{})
		if !ok {
			t.Fatalf("expected first element to be map[string]interface{}")
		}
		if m["a"] != "b" {
			t.Errorf("expected a=b, got %v", m["a"])
		}
		if arr[1] != "plain" {
			t.Errorf("expected 'plain', got %v", arr[1])
		}
	})

	t.Run("primitive values pass through", func(t *testing.T) {
		if convertYAMLToJSONCompatible("hello") != "hello" {
			t.Error("string should pass through")
		}
		if convertYAMLToJSONCompatible(42) != 42 {
			t.Error("int should pass through")
		}
		if convertYAMLToJSONCompatible(nil) != nil {
			t.Error("nil should pass through")
		}
	})
}
