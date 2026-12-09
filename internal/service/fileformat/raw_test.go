package fileformat

import (
	"strings"
	"testing"
)

func TestRawFormat_CanHandle(t *testing.T) {
	r := &RawFormat{}
	tests := []struct {
		ext  string
		want bool
	}{
		{".py", true},
		{".sh", true},
		{".conf", true},
		{".txt", true},
		{"", true},
		{".yaml", false},
		{".yml", false},
		{".json", false},
		{".toml", false},
	}
	for _, tt := range tests {
		t.Run(tt.ext, func(t *testing.T) {
			if got := r.CanHandle(tt.ext); got != tt.want {
				t.Errorf("CanHandle(%q) = %v, want %v", tt.ext, got, tt.want)
			}
		})
	}
}

func TestRawFormat_Flatten(t *testing.T) {
	r := &RawFormat{}
	content := []byte("#!/usr/bin/env python3\nprint('hello')")
	vals, err := r.Flatten(content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(vals) != 1 {
		t.Fatalf("got %d values, want 1", len(vals))
	}
	if vals[0].Path != "" {
		t.Errorf("path = %q, want empty", vals[0].Path)
	}
	if vals[0].Value != "#!/usr/bin/env python3\nprint('hello')" {
		t.Errorf("value mismatch")
	}
}

func TestRawFormat_Flatten_Empty(t *testing.T) {
	r := &RawFormat{}
	vals, err := r.Flatten([]byte{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(vals) != 1 || vals[0].Value != "" {
		t.Errorf("expected single empty value")
	}
}

func TestRawFormat_Flatten_ExceedsMaxSize(t *testing.T) {
	r := &RawFormat{}
	_, err := r.Flatten(make([]byte, MaxFileSize+1))
	if err == nil {
		t.Fatal("expected error for oversized file")
	}
	if !strings.Contains(err.Error(), "exceeds maximum") {
		t.Errorf("error = %v, want containing 'exceeds maximum'", err)
	}
}

func TestRawFormat_Apply_ReturnsError(t *testing.T) {
	r := &RawFormat{}
	_, _, err := r.Apply([]byte("content"), []FileOperation{{Path: "key", Value: "val"}})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "structured editing not supported") {
		t.Errorf("error = %v, want containing 'structured editing not supported'", err)
	}
}
