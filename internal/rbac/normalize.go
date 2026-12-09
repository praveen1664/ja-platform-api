package rbac

import "strings"

// NormalizeProjectID converts an ArgoCD project ID (dashes) to a terragrunt project ID (underscores).
// Idempotent: inputs already in underscore format pass through unchanged.
func NormalizeProjectID(projectID string) string {
	return strings.ReplaceAll(projectID, "-", "_")
}
