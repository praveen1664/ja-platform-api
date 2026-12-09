package fileformat

import (
	"strings"
	"testing"
)

func TestYAMLFormat_Apply_PreservesLiteralBlockScalar(t *testing.T) {
	content := []byte(`replicaCount: 1
command: |
    /usr/local/bin/lima
    --db-path=/var/lib/lima
    --network=sepolia
`)
	f := &YAMLFormat{}
	updated, _, err := f.Apply(content, []FileOperation{
		{Path: "replicaCount", Value: 0},
	})
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}
	result := string(updated)

	if !strings.Contains(result, "replicaCount: 0") {
		t.Errorf("replicaCount not updated:\n%s", result)
	}
	if strings.Contains(result, "--db-path=/var/lib/lima --network") {
		t.Errorf("literal block scalar collapsed:\n%s", result)
	}
}

func TestYAMLFormat_Apply_PreservesFoldedBlockScalar(t *testing.T) {
	// This matches the actual sepolia/values.yaml structure
	content := []byte(`replicaCount: 1
command: ["sh", "-c"]
args:
  - >
    /usr/local/bin/lima
    --db-path=/var/lib/lima
    --network=sepolia
    --http=true
envFrom:
  - secretRef:
      name: lima-secrets
`)
	f := &YAMLFormat{}
	updated, _, err := f.Apply(content, []FileOperation{
		{Path: "replicaCount", Value: 0},
	})
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}
	result := string(updated)
	t.Logf("Output (%d bytes):\n---\n%s---", len(result), result)

	if !strings.Contains(result, "replicaCount: 0") {
		t.Errorf("replicaCount not updated:\n%s", result)
	}

	// Folded block scalar must remain multiline in the output
	if strings.Contains(result, "--db-path=/var/lib/lima --network") {
		t.Errorf("folded block scalar collapsed to single line:\n%s", result)
	}

	// Each flag should still be on its own line
	lines := strings.Split(result, "\n")
	foundMultiline := false
	for _, l := range lines {
		if strings.Contains(l, "--db-path") && !strings.Contains(l, "--network") {
			foundMultiline = true
		}
	}
	if !foundMultiline {
		t.Errorf("expected args flags on separate lines:\n%s", result)
	}
}
