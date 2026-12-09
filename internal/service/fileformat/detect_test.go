package fileformat

import (
	"reflect"
	"testing"
)

func TestDetectFormat(t *testing.T) {
	tests := []struct {
		filename string
		wantType string
	}{
		{"values.yaml", "*fileformat.YAMLFormat"},
		{"config.yml", "*fileformat.YAMLFormat"},
		{"config.YAML", "*fileformat.YAMLFormat"},
		{"config.Yml", "*fileformat.YAMLFormat"},
		{"data.json", "*fileformat.JSONFormat"},
		{"data.JSON", "*fileformat.JSONFormat"},
		{"config.toml", "*fileformat.TOMLFormat"},
		{"config.TOML", "*fileformat.TOMLFormat"},
		{"script.py", "*fileformat.RawFormat"},
		{"script.sh", "*fileformat.RawFormat"},
		{"Makefile", "*fileformat.RawFormat"},
		{".gitkeep", "*fileformat.RawFormat"},
		{"config.yaml.bak", "*fileformat.RawFormat"},
		{"no-extension", "*fileformat.RawFormat"},
		{".env", "*fileformat.RawFormat"},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			f := DetectFormat(tt.filename)
			got := reflect.TypeOf(f).String()
			if got != tt.wantType {
				t.Errorf("DetectFormat(%q) = %s, want %s", tt.filename, got, tt.wantType)
			}
		})
	}
}
