package rbac

import (
	"path/filepath"
	"strings"
)

// MatchSecretPath checks if a secret path matches a glob pattern.
// Supports ** for any depth (e.g., "/apps/**" matches "/apps/foo/bar").
func MatchSecretPath(pattern, path string) bool {
	// Handle ** wildcard: if pattern ends with /**, check prefix match
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "/**")
		return path == prefix || strings.HasPrefix(path, prefix+"/")
	}
	// Fall back to filepath.Match for single-level wildcards
	matched, _ := filepath.Match(pattern, path)
	return matched
}
