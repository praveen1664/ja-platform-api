// Package schema provides deep-copy helpers for the decoded JSON schema documents
// the service passes around.
package schema

// DeepCopyMap creates a deep copy of a map[string]interface{}
// This handles nested maps, slices, and primitive values.
func DeepCopyMap(src map[string]interface{}) map[string]interface{} {
	if src == nil {
		return nil
	}

	dst := make(map[string]interface{}, len(src))
	for key, value := range src {
		dst[key] = deepCopyValue(value)
	}
	return dst
}

// deepCopyValue recursively copies a value.
func deepCopyValue(src interface{}) interface{} {
	if src == nil {
		return nil
	}

	switch v := src.(type) {
	case map[string]interface{}:
		// Recursively copy nested map
		return DeepCopyMap(v)

	case []interface{}:
		// Copy slice
		dst := make([]interface{}, len(v))
		for i, item := range v {
			dst[i] = deepCopyValue(item)
		}
		return dst

	case []string:
		// Copy string slice
		dst := make([]string, len(v))
		copy(dst, v)
		return dst

	case []int:
		// Copy int slice
		dst := make([]int, len(v))
		copy(dst, v)
		return dst

	case []float64:
		// Copy float slice
		dst := make([]float64, len(v))
		copy(dst, v)
		return dst

	case []bool:
		// Copy bool slice
		dst := make([]bool, len(v))
		copy(dst, v)
		return dst

	default:
		// Primitive types (string, int, float64, bool, etc.) are copied by value
		return v
	}
}
