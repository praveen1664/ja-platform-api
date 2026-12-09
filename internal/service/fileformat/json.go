package fileformat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// JSONFormat handles JSON files using encoding/json with UseNumber for large integer precision.
type JSONFormat struct{}

// CanHandle reports whether the extension is .json.
func (f *JSONFormat) CanHandle(ext string) bool {
	return ext == ".json"
}

// Flatten returns dot-path key-value pairs from JSON content.
func (f *JSONFormat) Flatten(content []byte) ([]FlatValue, error) {
	if len(content) > MaxFileSize {
		return nil, fmt.Errorf("file size %d exceeds maximum %d bytes", len(content), MaxFileSize)
	}

	content = stripBOM(content)

	if len(bytes.TrimSpace(content)) == 0 {
		return nil, nil
	}

	dec := json.NewDecoder(bytes.NewReader(content))
	dec.UseNumber()

	var data interface{}
	if err := dec.Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	var values []FlatValue
	flattenJSON(data, "", &values)
	return values, nil
}

// Apply applies file operations to JSON content.
// Uses UseNumber for precision, re-encodes with indentation.
func (f *JSONFormat) Apply(content []byte, ops []FileOperation) ([]byte, []ValueChange, error) {
	if len(content) > MaxFileSize {
		return nil, nil, fmt.Errorf("file size %d exceeds maximum %d bytes", len(content), MaxFileSize)
	}

	content = stripBOM(content)

	var data map[string]interface{}
	if len(bytes.TrimSpace(content)) == 0 {
		data = make(map[string]interface{})
	} else {
		dec := json.NewDecoder(bytes.NewReader(content))
		dec.UseNumber()
		if err := dec.Decode(&data); err != nil {
			return nil, nil, fmt.Errorf("failed to parse JSON: %w", err)
		}
	}

	var changes []ValueChange
	for _, op := range ops {
		segments, err := ParseSetPath(op.Path)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid path %q: %w", op.Path, err)
		}

		switch op.Kind {
		case OpDelete:
			prev, delErr := deleteFromMap(data, segments)
			if delErr != nil {
				return nil, nil, fmt.Errorf("failed to delete %q: %w", op.Path, delErr)
			}
			changes = append(changes, ValueChange{Kind: OpDelete, Path: op.Path, Previous: prev})
		case OpAppend:
			return nil, nil, fmt.Errorf("append (+=) is not supported for JSON files (path %q); use YAML format instead", op.Path)
		case OpSet:
			prev, err := applyToMap(data, segments, op.Value, op.ForceType)
			if err != nil {
				return nil, nil, fmt.Errorf("failed to apply %q: %w", op.Path, err)
			}
			changes = append(changes, ValueChange{Kind: OpSet, Path: op.Path, Previous: prev, New: op.Value})
		}
	}

	updated, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("failed to encode JSON: %w", err)
	}
	updated = append(updated, '\n')

	return updated, changes, nil
}

// deleteFromMap navigates a map structure and removes the target key or array element.
func deleteFromMap(data map[string]interface{}, segments []PathSegment) (interface{}, error) {
	if len(segments) == 0 {
		return nil, errors.New("empty path: nothing to delete")
	}
	var current interface{} = data

	// Navigate to parent
	for i := range len(segments) - 1 {
		seg := segments[i]
		if seg.IsIndex {
			arr, ok := current.([]interface{})
			if !ok {
				return nil, fmt.Errorf("expected array at index [%d], got %T", seg.Index, current)
			}
			if seg.Index >= len(arr) {
				return nil, fmt.Errorf("array index %d out of range (len %d)", seg.Index, len(arr))
			}
			current = arr[seg.Index]
		} else {
			m, ok := current.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("expected object for key %q, got %T", seg.Key, current)
			}
			val, exists := m[seg.Key]
			if !exists {
				return nil, fmt.Errorf("key %q not found", seg.Key)
			}
			current = val
		}
	}

	last := segments[len(segments)-1]

	if last.IsIndex {
		arr, ok := current.([]interface{})
		if !ok {
			return nil, fmt.Errorf("expected array for index [%d], got %T", last.Index, current)
		}
		if last.Index >= len(arr) {
			return nil, fmt.Errorf("array index %d out of range (len %d)", last.Index, len(arr))
		}
		prev := arr[last.Index]
		arr = append(arr[:last.Index], arr[last.Index+1:]...)
		// Update parent reference
		updateArrayRefAfterDelete(data, segments, arr)
		return prev, nil
	}

	m, ok := current.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("expected object for key %q, got %T", last.Key, current)
	}
	prev, exists := m[last.Key]
	if !exists {
		return nil, fmt.Errorf("key %q not found", last.Key)
	}
	delete(m, last.Key)
	return prev, nil
}

// updateArrayRefAfterDelete walks segments to update the parent's array reference after deletion.
func updateArrayRefAfterDelete(root map[string]interface{}, segments []PathSegment, arr []interface{}) {
	var current interface{} = root
	for i := range len(segments) - 1 {
		seg := segments[i]
		if seg.IsIndex {
			a, ok := current.([]interface{})
			if !ok {
				return
			}
			current = a[seg.Index]
		} else {
			m, ok := current.(map[string]interface{})
			if !ok {
				return
			}
			if i+1 < len(segments) && segments[i+1].IsIndex && i+2 == len(segments) {
				m[seg.Key] = arr
				return
			}
			current = m[seg.Key]
		}
	}
}

// stripBOM removes a UTF-8 BOM prefix if present.
func stripBOM(content []byte) []byte {
	if len(content) >= 3 && content[0] == 0xEF && content[1] == 0xBB && content[2] == 0xBF {
		return content[3:]
	}
	return content
}

// flattenJSON recursively walks a decoded JSON value and emits FlatValue entries.
func flattenJSON(data interface{}, prefix string, values *[]FlatValue) {
	switch v := data.(type) {
	case map[string]interface{}:
		for key, val := range v {
			path := prefix + key
			flattenJSON(val, path+".", values)
		}
	case []interface{}:
		arrayPath := strings.TrimSuffix(prefix, ".")
		for i, item := range v {
			elemPrefix := fmt.Sprintf("%s[%d].", arrayPath, i)
			flattenJSON(item, elemPrefix, values)
		}
	default:
		path := strings.TrimSuffix(prefix, ".")
		*values = append(*values, FlatValue{Path: path, Value: v})
	}
}

// orderedMapToNative recursively converts *OrderedMap values back to
// map[string]interface{} for formats that use encoding/json or other
// serializers that don't understand OrderedMap.
func orderedMapToNative(v interface{}) interface{} {
	switch val := v.(type) {
	case *OrderedMap:
		m := make(map[string]interface{}, len(val.Pairs))
		for _, p := range val.Pairs {
			m[p.Key] = orderedMapToNative(p.Value)
		}
		return m
	case []interface{}:
		result := make([]interface{}, len(val))
		for i, item := range val {
			result[i] = orderedMapToNative(item)
		}
		return result
	default:
		return v
	}
}

// applyToMap navigates a map and sets a value at the target path.
// Supports type-aware coercion with ForceType override.
func applyToMap(data map[string]interface{}, segments []PathSegment, value interface{}, forceType string) (interface{}, error) {
	if len(segments) == 0 {
		return nil, errors.New("empty path: nothing to set")
	}
	var current interface{} = data

	// Navigate to parent
	for i := range len(segments) - 1 {
		seg := segments[i]
		next := segments[i+1]

		if seg.IsIndex {
			arr, ok := current.([]interface{})
			if !ok {
				return nil, fmt.Errorf("expected array at index [%d], got %T", seg.Index, current)
			}
			if seg.Index >= len(arr) {
				return nil, fmt.Errorf("array index %d out of range (len %d)", seg.Index, len(arr))
			}
			current = arr[seg.Index]
		} else {
			m, ok := current.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("expected object for key %q, got %T", seg.Key, current)
			}
			val, exists := m[seg.Key]
			if !exists {
				if next.IsIndex {
					m[seg.Key] = make([]interface{}, 0)
				} else {
					m[seg.Key] = make(map[string]interface{})
				}
				val = m[seg.Key]
			}
			current = val
		}
	}

	last := segments[len(segments)-1]

	if last.IsIndex {
		arr, ok := current.([]interface{})
		if !ok {
			return nil, fmt.Errorf("expected array for index [%d], got %T", last.Index, current)
		}
		for len(arr) <= last.Index {
			arr = append(arr, nil)
		}
		prev := arr[last.Index]
		// Type check
		if forceType == "" && prev != nil {
			if err := checkJSONTypeCompat(prev, value); err != nil {
				return nil, err
			}
		}
		arr[last.Index] = orderedMapToNative(value)
		// Update parent reference
		updateArrayRef(data, segments, arr)
		return prev, nil
	}

	m, ok := current.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("expected object for key %q, got %T", last.Key, current)
	}
	prev := m[last.Key]
	if forceType == "" && prev != nil {
		if err := checkJSONTypeCompat(prev, value); err != nil {
			return nil, err
		}
	}
	m[last.Key] = orderedMapToNative(value)
	return prev, nil
}

// checkJSONTypeCompat checks if the new value's type is compatible with the existing value.
func checkJSONTypeCompat(existing, incoming interface{}) error {
	existType := jsonTypeName(existing)
	incomType := jsonTypeName(incoming)
	if existType != "" && incomType != "" && existType != incomType {
		return fmt.Errorf("type mismatch: existing value is %s, but new value would be %s", existType, incomType)
	}
	return nil
}

func jsonTypeName(v interface{}) string {
	switch v.(type) {
	case string:
		return "string"
	case json.Number:
		return "number"
	case int, int64, float64:
		return "number"
	case bool:
		return "bool"
	case nil:
		return ""
	default:
		return ""
	}
}

// updateArrayRef walks back through segments to update the parent's array reference.
func updateArrayRef(root map[string]interface{}, segments []PathSegment, arr []interface{}) {
	var current interface{} = root
	for i := range len(segments) - 1 {
		seg := segments[i]
		if seg.IsIndex {
			a, ok := current.([]interface{})
			if !ok {
				return
			}
			current = a[seg.Index]
		} else {
			m, ok := current.(map[string]interface{})
			if !ok {
				return
			}
			if i+1 < len(segments) && segments[i+1].IsIndex && i+2 == len(segments) {
				m[seg.Key] = arr
				return
			}
			current = m[seg.Key]
		}
	}
}
