package fileformat

import (
	"strings"
	"testing"
)

func TestTOMLFormat_CanHandle(t *testing.T) {
	f := &TOMLFormat{}
	if !f.CanHandle(".toml") {
		t.Error("should handle .toml")
	}
	if f.CanHandle(".yaml") {
		t.Error("should not handle .yaml")
	}
}

func TestTOMLFormat_Flatten(t *testing.T) {
	content := []byte("[database]\nhost = \"localhost\"\nport = 5432\n")
	f := &TOMLFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "database.host"); !ok || v != "localhost" {
		t.Errorf("database.host = %v, want localhost", v)
	}
	if v, ok := findFlatPath(vals, "database.port"); !ok || v != int64(5432) {
		t.Errorf("database.port = %v (%T), want 5432", v, v)
	}
}

func TestTOMLFormat_Flatten_Simple(t *testing.T) {
	content := []byte("name = \"test\"\nenabled = true\ncount = 3\n")
	f := &TOMLFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "name"); !ok || v != "test" {
		t.Errorf("name = %v, want test", v)
	}
	if v, ok := findFlatPath(vals, "enabled"); !ok || v != true {
		t.Errorf("enabled = %v, want true", v)
	}
	if v, ok := findFlatPath(vals, "count"); !ok || v != int64(3) {
		t.Errorf("count = %v, want 3", v)
	}
}

func TestTOMLFormat_Flatten_Empty(t *testing.T) {
	f := &TOMLFormat{}
	vals, err := f.Flatten([]byte{})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(vals) != 0 {
		t.Errorf("got %d values, want 0", len(vals))
	}
}

func TestTOMLFormat_Apply_PreservesComments(t *testing.T) {
	content := []byte("# Main config\nport = 8080 # HTTP port\n# Database settings\n[database]\nhost = \"localhost\" # DB host\nport = 5432\n")
	f := &TOMLFormat{}
	updated, _, err := f.Apply(content, []FileOperation{
		{Path: "database.port", Value: int(5433)},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	result := string(updated)
	if !strings.Contains(result, "# Main config") {
		t.Error("head comment not preserved")
	}
	if !strings.Contains(result, "# HTTP port") {
		t.Error("inline comment not preserved")
	}
	if !strings.Contains(result, "# Database settings") {
		t.Error("section comment not preserved")
	}
	if !strings.Contains(result, "# DB host") {
		t.Error("inline comment on other key not preserved")
	}
	if !strings.Contains(result, "5433") {
		t.Error("value not updated")
	}
	// Original port should remain unchanged
	if !strings.Contains(result, "port = 8080") {
		t.Error("top-level port was modified")
	}
}

func TestTOMLFormat_ApplySet(t *testing.T) {
	content := []byte("port = 8080\nname = \"myapp\"\n")
	f := &TOMLFormat{}
	updated, changes, err := f.Apply(content, []FileOperation{
		{Path: "port", Value: int(9090)},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("got %d changes, want 1", len(changes))
	}
	if !strings.Contains(string(updated), "9090") {
		t.Error("updated value not in output")
	}
}

func TestTOMLFormat_Apply_NewKey(t *testing.T) {
	content := []byte("existing = \"val\"\n")
	f := &TOMLFormat{}
	_, changes, err := f.Apply(content, []FileOperation{
		{Path: "new_key", Value: "hello"},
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

func TestTOMLFormat_Apply_Datetime_Match(t *testing.T) {
	content := []byte("created_at = 2024-01-15T10:30:00Z\n")
	f := &TOMLFormat{}
	// Updating with valid RFC3339 and :datetime ForceType
	_, _, err := f.Apply(content, []FileOperation{
		{Path: "created_at", Value: "2025-06-01T00:00:00Z", ForceType: "datetime"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTOMLFormat_Apply_Datetime_AutoMatch(t *testing.T) {
	content := []byte("created_at = 2024-01-15T10:30:00Z\n")
	f := &TOMLFormat{}
	// Updating with valid RFC3339 string — should auto-detect datetime
	_, _, err := f.Apply(content, []FileOperation{
		{Path: "created_at", Value: "2025-06-01T00:00:00Z"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTOMLFormat_Apply_Datetime_Mismatch(t *testing.T) {
	content := []byte("created_at = 2024-01-15T10:30:00Z\n")
	f := &TOMLFormat{}
	// Updating with non-datetime value — should error
	_, _, err := f.Apply(content, []FileOperation{
		{Path: "created_at", Value: "not-a-date"},
	})
	if err == nil {
		t.Fatal("expected type mismatch error")
	}
	if !strings.Contains(err.Error(), "type mismatch") || !strings.Contains(err.Error(), "datetime") {
		t.Errorf("error = %v, want containing 'type mismatch' and 'datetime'", err)
	}
}

func TestTOMLFormat_Apply_Empty(t *testing.T) {
	f := &TOMLFormat{}
	updated, _, err := f.Apply([]byte{}, []FileOperation{
		{Path: "key", Value: "value"},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(string(updated), "value") {
		t.Error("value not in output")
	}
}

func TestTOMLFormat_Apply_TypeMismatch(t *testing.T) {
	content := []byte("name = \"hello\"\n")
	f := &TOMLFormat{}
	_, _, err := f.Apply(content, []FileOperation{
		{Path: "name", Value: 42}, // int vs existing string
	})
	if err == nil {
		t.Fatal("expected type mismatch error")
	}
	if !strings.Contains(err.Error(), "type mismatch") {
		t.Errorf("error = %v, want containing 'type mismatch'", err)
	}
}
