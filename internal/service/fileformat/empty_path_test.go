package fileformat

import (
	"strings"
	"testing"
)

// An empty path has no key to address. Before these guards the code relied on a loop bound
// happening to be negative; now it says no, which is also what the caller needs to hear.
func TestJSONFormat_Apply_EmptyPathIsRejected(t *testing.T) {
	f := &JSONFormat{}
	content := []byte(`{"a":1}`)

	for _, op := range []FileOperation{
		{Kind: OpSet, Path: "", Value: "x"},
		{Kind: OpDelete, Path: ""},
	} {
		_, _, err := f.Apply(content, []FileOperation{op})
		if err == nil {
			t.Fatalf("Apply(%v) with an empty path returned no error, want one", op.Kind)
		}
		if !strings.Contains(err.Error(), "path") {
			t.Errorf("Apply(%v) error = %v, want it to mention the path", op.Kind, err)
		}
	}
}
