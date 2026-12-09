package fileformat

import (
	"errors"
	"fmt"
)

// RawFormat handles unstructured files (scripts, configs without known format).
// Flatten returns the entire content as a single entry. Apply is not supported.
type RawFormat struct{}

// CanHandle claims every extension the structured formats do not.
func (f *RawFormat) CanHandle(ext string) bool {
	switch ext {
	case ".yaml", ".yml", ".json", ".toml":
		return false
	default:
		return true
	}
}

// Flatten returns the whole file as a single entry at the empty path.
func (f *RawFormat) Flatten(content []byte) ([]FlatValue, error) {
	if len(content) > MaxFileSize {
		return nil, fmt.Errorf("file size %d exceeds maximum %d bytes", len(content), MaxFileSize)
	}
	return []FlatValue{{Path: "", Value: string(content)}}, nil
}

// Apply always fails: an unstructured file has no paths to edit, so callers must
// replace the whole content instead.
func (f *RawFormat) Apply(_ []byte, _ []FileOperation) ([]byte, []ValueChange, error) {
	return nil, nil, errors.New("structured editing not supported; use --content instead")
}
