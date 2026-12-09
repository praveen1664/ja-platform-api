// Package fileformat provides format-aware reading and editing of structured files
// (YAML, JSON, TOML) and raw files. All structured formats support flattened dot-path
// viewing and --set/--delete editing with comment preservation.
package fileformat

import (
	"encoding/json"
	"fmt"
)

// MaxFileSize is the maximum file size for FileFormat operations (1MB).
const MaxFileSize = 1_048_576

// FlatValue is a single key-value pair from a flattened file.
type FlatValue struct {
	Path  string      `json:"path"`  // dot-separated path (e.g., "spec.replicas", "items[0].name")
	Value interface{} `json:"value"` // the value at that path
}

// OpKind represents the type of file operation.
//
// String and MarshalJSON are value methods so an OpKind field marshals without the caller
// holding a pointer; UnmarshalJSON is a pointer method because it has to assign. That
// split is the stdlib convention, not an accident, hence the suppression.
//
//nolint:recvcheck // value marshalers plus pointer unmarshaler, see doc comment above
type OpKind int

// The file operations a --set/--delete flag can express.
const (
	OpSet    OpKind = iota // set a value at path
	OpAppend               // append to array at path
	OpDelete               // remove key or array element at path
)

// String returns the human-readable name of the operation kind.
func (k OpKind) String() string {
	switch k {
	case OpSet:
		return "set"
	case OpAppend:
		return "append"
	case OpDelete:
		return "delete"
	default:
		return "unknown"
	}
}

// MarshalJSON serializes OpKind as a JSON string ("set", "append", "delete").
func (k OpKind) MarshalJSON() ([]byte, error) {
	return json.Marshal(k.String())
}

// UnmarshalJSON deserializes OpKind from a JSON string.
func (k *OpKind) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	switch s {
	case "set":
		*k = OpSet
	case "append":
		*k = OpAppend
	case "delete":
		*k = OpDelete
	default:
		return fmt.Errorf("unknown OpKind %q", s)
	}
	return nil
}

// FileOperation is a parsed file manipulation operation ready for application.
type FileOperation struct {
	Kind      OpKind      // operation type
	Path      string      // dot-separated target path
	Value     interface{} // coerced value (nil for OpDelete)
	ForceType string      // optional explicit type from ":type" suffix (empty = auto, only for OpSet)
}

// ValueChange records a single file operation result.
type ValueChange struct {
	Kind     OpKind      `json:"kind"`
	Path     string      `json:"path"`
	Previous interface{} `json:"previous"`
	New      interface{} `json:"new"` // nil for deletes
}

// FileFormat abstracts reading and writing structured files.
// Implementations handle format-specific parsing, flattening, and editing.
// Callers are responsible for validating values and paths before calling Apply
// (via ValidateSetValue and ValidateSetPath from the path package).
type FileFormat interface {
	// CanHandle returns true if this format handles the given lowercase extension.
	CanHandle(ext string) bool

	// Flatten returns dot-path key-value pairs from file content.
	// Arrays use [N] syntax, multi-document YAML uses doc(N) prefix.
	Flatten(content []byte) ([]FlatValue, error)

	// Apply applies file operations to content, returns updated bytes + changes.
	// Preserves comments and formatting where the format supports it.
	// Performs type-aware coercion: errors on type mismatch unless ForceType is set.
	Apply(content []byte, ops []FileOperation) ([]byte, []ValueChange, error)
}

// OrderedMap preserves key insertion order from JSON parsing.
// Go's map[string]interface{} loses order; this type retains it
// so YAML output matches the original JSON key order.
type OrderedMap struct {
	Pairs []OrderedMapPair
}

// OrderedMapPair is a single key-value entry in an OrderedMap.
type OrderedMapPair struct {
	Key   string
	Value interface{}
}
