// Package util holds small shared helpers: ArgoCD path parsing, Helm chart
// parsing, schema validation and ID generation.
package util

import "strings"

// A valid ArgoCD path has at least provider/clusters/<cluster>.
const minArgoPathSegments = 3

// GithubArgocdUtils provides utilities for parsing justadvancetechnology/argocd repository paths.
// The ArgoCD repository follows the structure: {provider}/clusters/{cluster}/{group}-{project}/{app}/
// Example: aws/clusters/apps-dev-1/ja-testing/echo/values.yaml.
type GithubArgocdUtils struct{}

// ArgoCD is a package-level instance for convenient access to ArgoCD path utilities.
var ArgoCD = GithubArgocdUtils{}

// ExtractGroup extracts the group from a namespace or project directory name.
// The group is the first part before the first dash.
//
// Examples:
//   - "ja-testing" -> "ja"
//   - "platform-prod-v2" -> "platform"
//   - "alpha-lima" -> "alpha"
//   - "standalone" -> "standalone"
func (GithubArgocdUtils) ExtractGroup(namespace string) string {
	idx := strings.Index(namespace, "-")
	if idx == -1 {
		// No dash found, the whole name is the group
		return namespace
	}
	return namespace[:idx]
}

// ExtractProject extracts the project name from a namespace.
// The project name is everything after the first dash.
//
// Examples:
//   - "ja-testing" -> "testing"
//   - "platform-prod-v2" -> "prod-v2"
//   - "alpha-lima" -> "lima"
//   - "standalone" -> ""
func (GithubArgocdUtils) ExtractProject(namespace string) string {
	idx := strings.Index(namespace, "-")
	if idx == -1 {
		// No dash found, return empty (namespace is just the group)
		return ""
	}
	return namespace[idx+1:]
}

// ExtractProvider extracts the cloud provider from an ArgoCD directory path.
// The provider is the first segment of the path.
//
// Examples:
//   - "aws/clusters/apps-dev-1/..." -> "aws"
//   - "gcp/clusters/prod-1/..." -> "gcp"
//   - "azure/clusters/test-1/..." -> "azure"
//   - "" -> "aws" (default)
func (GithubArgocdUtils) ExtractProvider(dirPath string) string {
	parts := strings.Split(dirPath, "/")
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return "aws" // default
}

// ExtractEnvironment extracts the environment from a cluster name.
// Cluster names follow the pattern: {type}-{env}-{number}
//
// Examples:
//   - "apps-dev-1" -> "dev"
//   - "apps-staging-1" -> "staging"
//   - "apps-prod-1" -> "prod"
//   - "tools-prod-1" -> "prod"
//   - "invalid" -> ""
//   - "" -> ""
func (GithubArgocdUtils) ExtractEnvironment(cluster string) string {
	parts := strings.Split(cluster, "-")
	if len(parts) < minArgoPathSegments {
		return ""
	}
	return parts[1]
}

// TrimGroupPrefix removes the group prefix from a project directory name.
// The project name is everything after "{group}-".
//
// Examples:
//   - ("ja-testing", "ja") -> "testing"
//   - ("platform-prod-v2", "platform") -> "prod-v2"
//   - ("alpha-lima", "alpha") -> "lima"
//   - ("standalone", "standalone") -> "standalone"
func (GithubArgocdUtils) TrimGroupPrefix(projectDir, group string) string {
	// If group is the entire name (no dash), return it as-is
	if group == projectDir {
		return projectDir
	}
	// Remove "group-" prefix
	prefix := group + "-"
	if strings.HasPrefix(projectDir, prefix) {
		return strings.TrimPrefix(projectDir, prefix)
	}
	// Fallback to full name if pattern doesn't match
	return projectDir
}
