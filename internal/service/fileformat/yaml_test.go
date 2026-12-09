package fileformat

import (
	"strings"
	"testing"
)

func findFlatPath(vals []FlatValue, path string) (interface{}, bool) {
	for _, v := range vals {
		if v.Path == path {
			return v.Value, true
		}
	}
	return nil, false
}

// --- Flatten single-document ---

func TestYAMLFormat_Flatten_Simple(t *testing.T) {
	content := []byte("name: hello\ncount: 3\nenabled: true\n")
	f := &YAMLFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "name"); !ok || v != "hello" {
		t.Errorf("name = %v, want hello", v)
	}
	if v, ok := findFlatPath(vals, "count"); !ok || v != 3 {
		t.Errorf("count = %v, want 3", v)
	}
	if v, ok := findFlatPath(vals, "enabled"); !ok || v != true {
		t.Errorf("enabled = %v, want true", v)
	}
}

func TestYAMLFormat_Flatten_Nested(t *testing.T) {
	content := []byte("image:\n  repository: nginx\n  tag: \"v1.0\"\n")
	f := &YAMLFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "image.repository"); !ok || v != "nginx" {
		t.Errorf("image.repository = %v, want nginx", v)
	}
	if v, ok := findFlatPath(vals, "image.tag"); !ok || v != "v1.0" {
		t.Errorf("image.tag = %v, want v1.0", v)
	}
}

func TestYAMLFormat_Flatten_Array(t *testing.T) {
	content := []byte("items:\n  - one\n  - two\n  - three\n")
	f := &YAMLFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "items[0]"); !ok || v != "one" {
		t.Errorf("items[0] = %v, want one", v)
	}
	if v, ok := findFlatPath(vals, "items[2]"); !ok || v != "three" {
		t.Errorf("items[2] = %v, want three", v)
	}
}

func TestYAMLFormat_Flatten_Empty(t *testing.T) {
	f := &YAMLFormat{}
	vals, err := f.Flatten([]byte{})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(vals) != 0 {
		t.Errorf("got %d values, want 0", len(vals))
	}
}

func TestYAMLFormat_Flatten_ExceedsMaxSize(t *testing.T) {
	f := &YAMLFormat{}
	_, err := f.Flatten(make([]byte, MaxFileSize+1))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestYAMLFormat_Flatten_EmptyMap(t *testing.T) {
	content := []byte("name: hello\nroles:\n  admin: {}\n  viewer: {}\n")
	f := &YAMLFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "name"); !ok || v != "hello" {
		t.Errorf("name = %v, want hello", v)
	}
	if v, ok := findFlatPath(vals, "roles.admin"); !ok || v != "{}" {
		t.Errorf("roles.admin = %v, want {}", v)
	}
	if v, ok := findFlatPath(vals, "roles.viewer"); !ok || v != "{}" {
		t.Errorf("roles.viewer = %v, want {}", v)
	}
}

func TestYAMLFormat_Flatten_EmptyArray(t *testing.T) {
	content := []byte("name: hello\nitems: []\n")
	f := &YAMLFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "items"); !ok || v != "[]" {
		t.Errorf("items = %v, want []", v)
	}
}

// --- Flatten multi-document ---

func TestYAMLFormat_Flatten_MultiDoc(t *testing.T) {
	content := []byte("name: doc1\n---\nname: doc2\n")
	f := &YAMLFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if v, ok := findFlatPath(vals, "doc(0).name"); !ok || v != "doc1" {
		t.Errorf("doc(0).name = %v, want doc1", v)
	}
	if v, ok := findFlatPath(vals, "doc(1).name"); !ok || v != "doc2" {
		t.Errorf("doc(1).name = %v, want doc2", v)
	}
}

func TestYAMLFormat_Flatten_SingleDoc_NoPrefix(t *testing.T) {
	content := []byte("name: hello\n")
	f := &YAMLFormat{}
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	// Single doc should NOT have doc(0) prefix
	if _, ok := findFlatPath(vals, "doc(0).name"); ok {
		t.Error("single-doc should not have doc(0) prefix")
	}
	if _, ok := findFlatPath(vals, "name"); !ok {
		t.Error("expected 'name' path without prefix")
	}
}

// --- Apply with comment preservation ---

func TestYAMLFormat_Apply_PreservesComments(t *testing.T) {
	content := []byte("# Server config\nreplicas: 1  # default\nimage:\n  tag: v1\n")
	f := &YAMLFormat{}
	updated, changes, err := f.Apply(content, []FileOperation{
		{Path: "replicas", Value: 3},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("got %d changes, want 1", len(changes))
	}
	if changes[0].Previous != 1 {
		t.Errorf("previous = %v, want 1", changes[0].Previous)
	}
	if len(changes) == 0 {
		t.Fatal("expected one change, got none")
	}
	if changes[0].New != 3 {
		t.Errorf("new = %v, want 3", changes[0].New)
	}
	result := string(updated)
	if !strings.Contains(result, "# Server config") {
		t.Error("head comment not preserved")
	}
	if !strings.Contains(result, "# default") {
		t.Error("inline comment not preserved")
	}
}

func TestYAMLFormat_Apply_NewKey(t *testing.T) {
	content := []byte("existing: val\n")
	f := &YAMLFormat{}
	updated, changes, err := f.Apply(content, []FileOperation{
		{Path: "new.nested.key", Value: "hello"},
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
	if !strings.Contains(string(updated), "hello") {
		t.Error("new value not in output")
	}
}

func TestYAMLFormat_Apply_ArrayIndex(t *testing.T) {
	content := []byte("flags:\n  - one\n  - two\n")
	f := &YAMLFormat{}
	updated, changes, err := f.Apply(content, []FileOperation{
		{Path: "flags[1]", Value: "updated"},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) == 0 {
		t.Fatal("expected one change, got none")
	}
	if changes[0].Previous != "two" {
		t.Errorf("previous = %v, want two", changes[0].Previous)
	}
	if !strings.Contains(string(updated), "updated") {
		t.Error("updated value not in output")
	}
}

func TestYAMLFormat_Apply_MultiDoc(t *testing.T) {
	content := []byte("name: doc1\n---\nname: doc2\n")
	f := &YAMLFormat{}
	updated, changes, err := f.Apply(content, []FileOperation{
		{Path: "doc(1).name", Value: "modified"},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) == 0 {
		t.Fatal("expected one change, got none")
	}
	if changes[0].Previous != "doc2" {
		t.Errorf("previous = %v, want doc2", changes[0].Previous)
	}
	if !strings.Contains(string(updated), "modified") {
		t.Error("modified value not in output")
	}
	// First doc should be unchanged
	if !strings.Contains(string(updated), "doc1") {
		t.Error("first doc should be unchanged")
	}
}

func TestYAMLFormat_Apply_MultipleOps(t *testing.T) {
	content := []byte("a: 1\nb: 2\n")
	f := &YAMLFormat{}
	_, changes, err := f.Apply(content, []FileOperation{
		{Path: "a", Value: 10},
		{Path: "b", Value: 20},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 2 {
		t.Errorf("got %d changes, want 2", len(changes))
	}
}

func TestYAMLFormat_Apply_EmptyContent(t *testing.T) {
	f := &YAMLFormat{}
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

// --- Type-aware coercion ---

func TestYAMLFormat_Apply_TypeMismatch(t *testing.T) {
	content := []byte("image:\n  tag: \"v1.0.0\"\n")
	f := &YAMLFormat{}
	_, _, err := f.Apply(content, []FileOperation{
		{Path: "image.tag", Value: 3}, // int vs existing string
	})
	if err == nil {
		t.Fatal("expected type mismatch error")
	}
	if !strings.Contains(err.Error(), "type mismatch") {
		t.Errorf("error = %v, want containing 'type mismatch'", err)
	}
}

func TestYAMLFormat_Apply_TypeHintOverride(t *testing.T) {
	content := []byte("image:\n  tag: \"v1.0.0\"\n")
	f := &YAMLFormat{}
	_, _, err := f.Apply(content, []FileOperation{
		{Path: "image.tag", Value: "3", ForceType: "string"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestYAMLFormat_Apply_NewKeyNoTypeCheck(t *testing.T) {
	content := []byte("existing: val\n")
	f := &YAMLFormat{}
	_, changes, err := f.Apply(content, []FileOperation{
		{Path: "count", Value: 3}, // new key, no type check
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(changes) == 0 {
		t.Fatal("expected one change, got none")
	}
	if changes[0].New != 3 {
		t.Errorf("new = %v, want 3", changes[0].New)
	}
}

func TestYAMLFormat_Apply_SameTypeOK(t *testing.T) {
	content := []byte("replicas: 1\n")
	f := &YAMLFormat{}
	_, _, err := f.Apply(content, []FileOperation{
		{Path: "replicas", Value: 3}, // int to int
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Round-trip ---

func TestYAMLFormat_RoundTrip(t *testing.T) {
	content := []byte("name: test\ncount: 5\nitems:\n  - a\n  - b\n")
	f := &YAMLFormat{}

	// Flatten to get paths
	vals, err := f.Flatten(content)
	if err != nil {
		t.Fatalf("Flatten error: %v", err)
	}

	// Use a path from Flatten in ApplySet
	var countPath string
	for _, v := range vals {
		if v.Path == "count" {
			countPath = v.Path
			break
		}
	}
	if countPath == "" {
		t.Fatal("count path not found in Flatten output")
	}

	_, _, err = f.Apply(content, []FileOperation{
		{Path: countPath, Value: 10},
	})
	if err != nil {
		t.Fatalf("Apply error with Flatten path: %v", err)
	}
}

// --- Delete ---

func TestYAMLFormat_Apply_DeleteMapKey(t *testing.T) {
	content := []byte("name: hello\ncount: 3\nenabled: true\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpDelete, Path: "count"},
	}
	updated, changes, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != OpDelete {
		t.Fatalf("expected 1 delete change, got %v", changes)
	}
	if changes[0].Previous != 3 {
		t.Errorf("previous = %v, want 3", changes[0].Previous)
	}
	if strings.Contains(string(updated), "count") {
		t.Errorf("output still contains 'count': %s", updated)
	}
	if !strings.Contains(string(updated), "name") || !strings.Contains(string(updated), "enabled") {
		t.Errorf("output missing expected keys: %s", updated)
	}
}

func TestYAMLFormat_Apply_DeleteNestedKey(t *testing.T) {
	content := []byte("image:\n  repository: nginx\n  tag: v1.0\n  pullPolicy: Always\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpDelete, Path: "image.tag"},
	}
	updated, changes, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Previous != "v1.0" {
		t.Errorf("previous = %v, want v1.0", changes[0].Previous)
	}
	if strings.Contains(string(updated), "tag") {
		t.Errorf("output still contains 'tag': %s", updated)
	}
}

func TestYAMLFormat_Apply_DeleteArrayElement(t *testing.T) {
	content := []byte("items:\n  - alpha\n  - beta\n  - gamma\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpDelete, Path: "items[1]"},
	}
	updated, changes, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Previous != "beta" {
		t.Errorf("previous = %v, want beta", changes[0].Previous)
	}
	if strings.Contains(string(updated), "beta") {
		t.Errorf("output still contains 'beta': %s", updated)
	}
	if !strings.Contains(string(updated), "alpha") || !strings.Contains(string(updated), "gamma") {
		t.Errorf("output missing expected items: %s", updated)
	}
}

func TestYAMLFormat_Apply_DeleteEntireArray(t *testing.T) {
	content := []byte("name: test\nitems:\n  - one\n  - two\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpDelete, Path: "items"},
	}
	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if strings.Contains(string(updated), "items") {
		t.Errorf("output still contains 'items': %s", updated)
	}
}

func TestYAMLFormat_Apply_DeleteNonexistentKey(t *testing.T) {
	content := []byte("name: hello\n")
	f := &YAMLFormat{}
	_, _, err := f.Apply(content, []FileOperation{
		{Kind: OpDelete, Path: "nonexistent"},
	})
	if err == nil {
		t.Fatal("expected error for deleting nonexistent key")
	}
}

func TestYAMLFormat_Apply_MixedSetAndDelete(t *testing.T) {
	content := []byte("name: hello\nold_key: stale\ncount: 1\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpDelete, Path: "old_key"},
		{Kind: OpSet, Path: "count", Value: 5},
	}
	updated, changes, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d", len(changes))
	}
	if strings.Contains(string(updated), "old_key") {
		t.Errorf("output still contains 'old_key': %s", updated)
	}
	if !strings.Contains(string(updated), "5") {
		t.Errorf("output missing updated count: %s", updated)
	}
}

// --- Append ---

func TestYAMLFormat_Apply_AppendToArray(t *testing.T) {
	content := []byte("items:\n  - one\n  - two\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpAppend, Path: "items", Value: "three"},
	}
	updated, changes, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != OpAppend {
		t.Fatalf("expected 1 append change, got %v", changes)
	}
	if !strings.Contains(string(updated), "three") {
		t.Errorf("output missing appended value: %s", updated)
	}
}

func TestYAMLFormat_Apply_AppendCreatesArray(t *testing.T) {
	content := []byte("name: test\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpAppend, Path: "tags", Value: "new-tag"},
	}
	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(string(updated), "new-tag") {
		t.Errorf("output missing appended value: %s", updated)
	}
	if !strings.Contains(string(updated), "tags") {
		t.Errorf("output missing created array: %s", updated)
	}
}

func TestYAMLFormat_Apply_AppendCreatesIntermediateMappings(t *testing.T) {
	content := []byte("name: test\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpAppend, Path: "github.repositories", Value: map[string]interface{}{"name": "new-repo"}},
	}
	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(string(updated), "github") {
		t.Errorf("output missing 'github' mapping: %s", updated)
	}
	if !strings.Contains(string(updated), "repositories") {
		t.Errorf("output missing 'repositories' array: %s", updated)
	}
	if !strings.Contains(string(updated), "new-repo") {
		t.Errorf("output missing appended value: %s", updated)
	}
}

func TestYAMLFormat_Apply_SetEmptyMap(t *testing.T) {
	content := []byte("roles:\n  admin:\n    aws:\n      org: root\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpSet, Path: "roles.viewer", Value: map[string]interface{}{}},
	}
	updated, changes, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if !strings.Contains(string(updated), "viewer") {
		t.Errorf("output missing 'viewer' key: %s", updated)
	}
	// Verify it round-trips through Flatten
	vals, err := f.Flatten(updated)
	if err != nil {
		t.Fatalf("Flatten error: %v", err)
	}
	if _, ok := findFlatPath(vals, "roles.viewer"); !ok {
		t.Error("roles.viewer not found in flattened output")
	}
}

func TestYAMLFormat_Apply_SetObjectValue(t *testing.T) {
	content := []byte("name: test\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpSet, Path: "config", Value: map[string]interface{}{"key": "value", "count": float64(3)}},
	}
	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(string(updated), "key") || !strings.Contains(string(updated), "value") {
		t.Errorf("output missing object fields: %s", updated)
	}
}

// --- Blank line preservation ---

func TestYAMLFormat_Apply_PreservesBlankLinesBetweenSections(t *testing.T) {
	content := []byte(`name: hello
image:
  tag: v1

config:
  key: val

replicaCount: 1
`)
	f := &YAMLFormat{}
	updated, _, err := f.Apply(content, []FileOperation{
		{Path: "replicaCount", Value: 3},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	result := string(updated)

	// The blank line before "config:" must be preserved
	if !strings.Contains(result, "v1\n\nconfig:") {
		t.Errorf("blank line before config: was lost:\n%s", result)
	}
	// The blank line before "replicaCount:" must be preserved
	if !strings.Contains(result, "val\n\nreplicaCount:") {
		t.Errorf("blank line before replicaCount: was lost:\n%s", result)
	}
	// Value must have changed
	if !strings.Contains(result, "replicaCount: 3") {
		t.Errorf("value not updated:\n%s", result)
	}
}

func TestYAMLFormat_Apply_PreservesBlankLinesWithComments(t *testing.T) {
	content := []byte(`image:
  tag: "release-1.2"

# Config section
config:
  DATABASE_URL: postgresql://localhost/db
`)
	f := &YAMLFormat{}
	updated, _, err := f.Apply(content, []FileOperation{
		{Path: "image.tag", Value: "release-2.0", ForceType: "string"},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	result := string(updated)

	// Blank line before the comment must be preserved
	// Style is now preserved — the original value was double-quoted, so the output keeps quotes
	if !strings.Contains(result, "\"release-2.0\"\n\n# Config section") {
		t.Errorf("blank line before comment was lost:\n%s", result)
	}
	// Comment itself must be preserved
	if !strings.Contains(result, "# Config section") {
		t.Errorf("comment was lost:\n%s", result)
	}
}

func TestYAMLFormat_Apply_PreservesMultipleConsecutiveBlankLines(t *testing.T) {
	content := []byte("section1: val1\n\n\nsection2: val2\n")
	f := &YAMLFormat{}
	updated, _, err := f.Apply(content, []FileOperation{
		{Path: "section1", Value: "changed"},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	result := string(updated)

	// Both blank lines should be preserved
	if !strings.Contains(result, "changed\n\n\nsection2:") {
		t.Errorf("consecutive blank lines not preserved:\n%s", result)
	}
}

func TestYAMLFormat_Apply_NoBlankLines_Unaffected(t *testing.T) {
	content := []byte("name: hello\ncount: 1\nenabled: true\n")
	f := &YAMLFormat{}
	updated, _, err := f.Apply(content, []FileOperation{
		{Path: "count", Value: 5},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	expected := "name: hello\ncount: 5\nenabled: true\n"
	if string(updated) != expected {
		t.Errorf("got:\n%s\nwant:\n%s", updated, expected)
	}
}

func TestYAMLFormat_Apply_RealWorldValuesFile(t *testing.T) {
	// Regression test using a realistic JAS-generated values file
	content := []byte(`nameOverride: "exec-agent"
image:
  repository: justadvancetechnology.jfrog.io/ja-oci-local-dev/boundless-agent
  # need to specify tag
  pullPolicy: IfNotPresent
  tag: "release-1.2"
imagePullSecrets:
  - name: artifactory-secret

config:
  DATABASE_URL: postgresql://worker:password@postgresql:5432/taskdb
  REDIS_URL: redis://redis-master:6379

replicaCount: 1
deployment:
  enabled: true

resources:
  limits:
    cpu: 2
    memory: 24Gi
  requests:
    cpu: 1
    memory: 2Gi
`)
	f := &YAMLFormat{}
	updated, _, err := f.Apply(content, []FileOperation{
		{Path: "replicaCount", Value: 3},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	result := string(updated)

	// Blank line before "config:" preserved
	if !strings.Contains(result, "artifactory-secret\n\nconfig:") {
		t.Errorf("blank line before config: lost:\n%s", result)
	}
	// Blank line before "replicaCount:" preserved
	if !strings.Contains(result, "redis-master:6379\n\nreplicaCount:") {
		t.Errorf("blank line before replicaCount: lost:\n%s", result)
	}
	// Blank line before "resources:" preserved
	if !strings.Contains(result, "enabled: true\n\nresources:") {
		t.Errorf("blank line before resources: lost:\n%s", result)
	}
	// Value updated
	if !strings.Contains(result, "replicaCount: 3") {
		t.Errorf("value not updated:\n%s", result)
	}
	// Comment preserved
	if !strings.Contains(result, "# need to specify tag") {
		t.Errorf("comment lost:\n%s", result)
	}
}

func TestYAMLFormat_Apply_BlankLinesWithNestedKeys(t *testing.T) {
	content := []byte(`parent:
  child1: val1

  child2: val2
`)
	f := &YAMLFormat{}
	updated, _, err := f.Apply(content, []FileOperation{
		{Path: "parent.child1", Value: "changed"},
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	result := string(updated)

	// Blank line between nested keys must be preserved
	if !strings.Contains(result, "changed\n\n  child2:") {
		t.Errorf("blank line between nested keys lost:\n%s", result)
	}
}

func TestYAMLFormat_Apply_AppendPreservesKeyOrder(t *testing.T) {
	content := []byte("github:\n  repositories:\n    - name: existing-repo\n")
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpAppend, Path: "github.repositories", Value: &OrderedMap{
			Pairs: []OrderedMapPair{
				{Key: "name", Value: "new-repo"},
				{Key: "custom_teams", Value: []interface{}{
					&OrderedMap{
						Pairs: []OrderedMapPair{
							{Key: "name", Value: "team1"},
							{Key: "access", Value: "admin"},
						},
					},
				}},
			},
		}},
	}
	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	output := string(updated)
	nameIdx := strings.Index(output, "- name: new-repo")
	customIdx := strings.Index(output, "custom_teams:")
	if nameIdx == -1 || customIdx == -1 {
		t.Fatalf("expected both 'name: new-repo' and 'custom_teams:' in output:\n%s", output)
	}
	if nameIdx > customIdx {
		t.Errorf("'name' (pos %d) should appear before 'custom_teams' (pos %d) in output:\n%s", nameIdx, customIdx, output)
	}
}

func TestYAMLFormat_Apply_AppendFromSetFlag_PreservesKeyOrder(t *testing.T) {
	content := []byte("github:\n  repositories:\n    - name: existing\n")
	f := &YAMLFormat{}

	// Simulate what the real code path does: parse set flag → build ops → apply
	setFlags := []string{`github.repositories += {"name": "terraform-saas-github-infisical-secrets", "custom_teams": [{"name": "role_devops", "access": "admin"}]}`}
	ops, err := BuildSetOperations(setFlags)
	if err != nil {
		t.Fatalf("BuildSetOperations error: %v", err)
	}

	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}

	output := string(updated)
	// Find the appended entry's keys by line position
	lines := strings.Split(output, "\n")
	var nameLineIdx, customTeamsLineIdx int
	nameCount := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- name: terraform-saas") {
			nameLineIdx = i
			nameCount++
		}
		if strings.HasPrefix(trimmed, "custom_teams:") {
			customTeamsLineIdx = i
		}
	}
	if nameCount != 1 {
		t.Fatalf("expected 1 'name: terraform-saas...' line, found %d in:\n%s", nameCount, output)
	}
	if nameLineIdx > customTeamsLineIdx {
		t.Errorf("name (line %d) should appear before custom_teams (line %d) in:\n%s",
			nameLineIdx, customTeamsLineIdx, output)
	}
}

// --- Whitespace preservation (surgical editing) ---

// TestYAMLFormat_Apply_AppendPreservesFlowStyleEmptyMap checks that { } style
// on unrelated lines is not collapsed to {} when an append operation is applied.
// Regression test for: https://github.com/justadvancetechnology/ja-platform-api/issues/XXX
func TestYAMLFormat_Apply_AppendPreservesFlowStyleEmptyMap(t *testing.T) {
	// Real bravo project structure: custom_roles use { } style for empty maps.
	// When we append a new repository the { } must not be collapsed to {}.
	content := []byte(`group_slug: bravo
custom_roles:
  role_bravo_admin: { }
  role_bravo_dev: { }
github:
  repositories:
    - name: existing-repo
      custom_teams:
        - name: role_ja_admin
          access: admin
        - name: role_ja_devops
          access: maintain
`)
	f := &YAMLFormat{}
	ops, err := BuildSetOperations([]string{
		`github.repositories += {"name": "new-repo", "custom_teams": [{"name": "role_bravo_dev", "access": "push"}]}`,
	})
	if err != nil {
		t.Fatalf("BuildSetOperations error: %v", err)
	}

	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}

	output := string(updated)

	// The { } style on unrelated lines must be preserved.
	if !strings.Contains(output, "role_bravo_admin: { }") {
		t.Errorf("{ } was collapsed to {} on an unrelated line (diff noise):\n%s", output)
	}
	if !strings.Contains(output, "role_bravo_dev: { }") {
		t.Errorf("{ } was collapsed to {} on an unrelated line (diff noise):\n%s", output)
	}

	// The actual new repo must be present.
	if !strings.Contains(output, "- name: new-repo") {
		t.Errorf("new repo entry missing from output:\n%s", output)
	}
	if !strings.Contains(output, "role_bravo_dev") {
		t.Errorf("role_bravo_dev missing from new repo custom_teams:\n%s", output)
	}
}

// TestYAMLFormat_Apply_AppendPreservesExistingListIndent checks that existing
// list items are not re-indented when a new item is appended.
// Regression test: existing 8-space-indented custom_teams items must not shift.
func TestYAMLFormat_Apply_AppendPreservesExistingListIndent(t *testing.T) {
	content := []byte(`github:
  repositories:
    - name: existing-repo
      custom_teams:
        - name: role_ja_admin
          access: admin
        - name: role_ja_devops
          access: maintain
`)
	f := &YAMLFormat{}
	ops, err := BuildSetOperations([]string{
		`github.repositories += {"name": "new-repo"}`,
	})
	if err != nil {
		t.Fatalf("BuildSetOperations error: %v", err)
	}

	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}

	output := string(updated)

	// Existing custom_teams items must keep their original 8-space indentation.
	if !strings.Contains(output, "        - name: role_ja_admin") {
		t.Errorf("existing custom_teams items were re-indented (diff noise):\n%s", output)
	}
	if !strings.Contains(output, "        - name: role_ja_devops") {
		t.Errorf("existing custom_teams items were re-indented (diff noise):\n%s", output)
	}

	// New repo must appear.
	if !strings.Contains(output, "- name: new-repo") {
		t.Errorf("new repo entry missing:\n%s", output)
	}
}

// TestYAMLFormat_Apply_DeletePreservesFlowStyleEmptyMap checks that { } style
// on unrelated lines is not collapsed when a delete operation is applied.
func TestYAMLFormat_Apply_DeletePreservesFlowStyleEmptyMap(t *testing.T) {
	content := []byte(`group_slug: bravo
custom_roles:
  role_bravo_admin: { }
  role_bravo_dev: { }
github:
  enabled: true
  token: abc123
`)
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpDelete, Path: "github.token"},
	}

	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}

	output := string(updated)

	// { } style on unrelated lines must be preserved.
	if !strings.Contains(output, "role_bravo_admin: { }") {
		t.Errorf("{ } was collapsed to {} on unrelated line:\n%s", output)
	}

	// Deleted key must be gone.
	if strings.Contains(output, "token:") {
		t.Errorf("deleted key 'token' still present:\n%s", output)
	}
	// Other keys must be intact.
	if !strings.Contains(output, "enabled: true") {
		t.Errorf("sibling key 'enabled' was removed:\n%s", output)
	}
}

// TestYAMLFormat_Apply_DeletePreservesExistingListIndent verifies that existing
// list item indentation is unchanged when a sibling key is deleted.
func TestYAMLFormat_Apply_DeletePreservesExistingListIndent(t *testing.T) {
	content := []byte(`github:
  repositories:
    - name: existing-repo
      custom_teams:
        - name: role_ja_admin
          access: admin
  enabled: true
  token: abc123
`)
	f := &YAMLFormat{}
	ops := []FileOperation{
		{Kind: OpDelete, Path: "github.token"},
	}

	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}

	output := string(updated)

	// Existing list items must keep their indentation.
	if !strings.Contains(output, "        - name: role_ja_admin") {
		t.Errorf("existing list item indentation changed after delete:\n%s", output)
	}

	// Deleted key must be gone.
	if strings.Contains(output, "token:") {
		t.Errorf("deleted key 'token' still present:\n%s", output)
	}
}

// TestYAMLFormat_Apply_AppendToNewlyCreatedList checks that append still works
// when the target list doesn't exist yet (fallback to re-encode).
func TestYAMLFormat_Apply_AppendToNewlyCreatedList(t *testing.T) {
	content := []byte("name: test\n")
	f := &YAMLFormat{}
	ops, err := BuildSetOperations([]string{
		`github.repositories += {"name": "new-repo"}`,
	})
	if err != nil {
		t.Fatalf("BuildSetOperations error: %v", err)
	}

	updated, _, err := f.Apply(content, ops)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}

	output := string(updated)
	if !strings.Contains(output, "new-repo") {
		t.Errorf("new-repo not in output:\n%s", output)
	}
	if !strings.Contains(output, "github") {
		t.Errorf("github key not created:\n%s", output)
	}
	if !strings.Contains(output, "repositories") {
		t.Errorf("repositories key not created:\n%s", output)
	}
}
