package fileformat

import (
	"path/filepath"
	"strings"
)

// DetectFormat returns the appropriate FileFormat for a filename based on its extension.
// Extension matching is case-insensitive.
func DetectFormat(filename string) FileFormat {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".yaml", ".yml":
		return &YAMLFormat{}
	case ".json":
		return &JSONFormat{}
	case ".toml":
		return &TOMLFormat{}
	default:
		return &RawFormat{}
	}
}
