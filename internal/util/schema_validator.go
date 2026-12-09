package util

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/xeipuuv/gojsonschema"
	"gopkg.in/yaml.v3"
)

// SchemaValidator validates YAML content against a JSON Schema.
type SchemaValidator struct {
	schema *gojsonschema.Schema
}

// NewSchemaValidatorFromContent creates a new SchemaValidator from schema content (e.g., fetched from GitHub).
func NewSchemaValidatorFromContent(schemaContent []byte) (*SchemaValidator, error) {
	// Parse the schema JSON
	var schemaData interface{}
	if err := json.Unmarshal(schemaContent, &schemaData); err != nil {
		return nil, fmt.Errorf("failed to parse schema JSON: %w", err)
	}

	// Create a schema loader from the parsed data
	schemaLoader := gojsonschema.NewGoLoader(schemaData)
	schema, err := gojsonschema.NewSchema(schemaLoader)
	if err != nil {
		return nil, fmt.Errorf("failed to create schema: %w", err)
	}

	return &SchemaValidator{
		schema: schema,
	}, nil
}

// Validate validates a Go value (struct, map, etc.) against the loaded JSON Schema.
func (v *SchemaValidator) Validate(data interface{}) error {
	documentLoader := gojsonschema.NewGoLoader(data)

	result, err := v.schema.Validate(documentLoader)
	if err != nil {
		return fmt.Errorf("validation error: %w", err)
	}

	if !result.Valid() {
		errMsg := "schema validation failed:"
		var errMsgSb47 strings.Builder
		for _, desc := range result.Errors() {
			fmt.Fprintf(&errMsgSb47, "\n  - %s", desc)
		}
		errMsg += errMsgSb47.String()
		return fmt.Errorf("%s", errMsg)
	}

	return nil
}

// ValidateYAML validates YAML content against the loaded JSON Schema.
// It converts the YAML to JSON internally before validation.
func (v *SchemaValidator) ValidateYAML(yamlContent []byte) error {
	// Parse YAML into a generic map
	var data interface{}
	if err := yaml.Unmarshal(yamlContent, &data); err != nil {
		return fmt.Errorf("failed to parse YAML: %w", err)
	}

	// Convert to JSON for schema validation
	// This is necessary because gojsonschema expects JSON-compatible data
	data = convertYAMLToJSONCompatible(data)

	// Create a document loader from the data
	documentLoader := gojsonschema.NewGoLoader(data)

	// Validate the document against the schema
	result, err := v.schema.Validate(documentLoader)
	if err != nil {
		return fmt.Errorf("validation error: %w", err)
	}

	// Check if validation passed
	if !result.Valid() {
		// Collect all validation errors
		errMsg := "schema validation failed:"
		var errMsgSb82 strings.Builder
		for _, desc := range result.Errors() {
			fmt.Fprintf(&errMsgSb82, "\n  - %s", desc)
		}
		errMsg += errMsgSb82.String()
		return fmt.Errorf("%s", errMsg)
	}

	return nil
}

// convertYAMLToJSONCompatible converts YAML-parsed data to JSON-compatible types.
// YAML parser uses map[interface{}]interface{} but JSON expects map[string]interface{}.
func convertYAMLToJSONCompatible(i interface{}) interface{} {
	switch x := i.(type) {
	case map[interface{}]interface{}:
		m := map[string]interface{}{}
		for k, v := range x {
			m[fmt.Sprintf("%v", k)] = convertYAMLToJSONCompatible(v)
		}
		return m
	case []interface{}:
		for i, v := range x {
			x[i] = convertYAMLToJSONCompatible(v)
		}
	}
	return i
}
