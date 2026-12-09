package service

import (
	"strings"
	"testing"
)

func TestProjectService_buildBranchName(t *testing.T) {
	// Create service with minimal dependencies for testing
	svc := &ProjectService{}

	branchName := svc.buildBranchName("ja-testing")

	// Verify format: platform/{project-id}/{random-id}
	if !strings.HasPrefix(branchName, "platform/ja-testing/") {
		t.Errorf("expected prefix 'platform/ja-testing/', got %s", branchName)
	}

	// Verify random ID suffix is 5 characters
	parts := strings.Split(branchName, "/")
	if len(parts) != 3 {
		t.Errorf("expected 3 parts, got %d", len(parts))
	}
	if len(parts[2]) != 5 {
		t.Errorf("expected random ID length 5, got %d", len(parts[2]))
	}
}

func TestProjectService_buildLabels(t *testing.T) {
	svc := &ProjectService{}

	labels := svc.buildLabels("ja-testing")

	expected := []string{
		"created_by:ja-platform-api",
		"type:infrastructure",
		"project:ja-testing",
	}

	if len(labels) != len(expected) {
		t.Errorf("expected %d labels, got %d", len(expected), len(labels))
	}

	for i, label := range expected {
		if labels[i] != label {
			t.Errorf("expected label %q, got %q", label, labels[i])
		}
	}
}
