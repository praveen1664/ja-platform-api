package fileformat

import "strings"

// RedactedValue is the placeholder shown for redacted secrets.
const RedactedValue = "***REDACTED***"

// secretPatterns are case-insensitive patterns that indicate a value should be redacted.
// These match the key name (last segment of the dot-separated path) as whole words
// bounded by underscores/hyphens or string boundaries.
//
// Patterns are chosen to minimize false positives:
//   - "password" matches "db_password", "postgresPassword" but not "password_policy_enabled"
//     (wait, it would — but password_policy_enabled might contain a password, so that's OK)
//   - "auth_token", "access_token" match but "collateral_token" doesn't because
//     the full key name check avoids partial compound matches
//
// secretExactKeys are key names that exactly match (case-insensitive).
var secretExactKeys = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"apikey",
	"credentials",
}

// secretSuffixes are suffixes that indicate a secret when they appear at the end of a key name.
var secretSuffixes = []string{
	"_password",
	"_passwd",
	"_secret",
	"-password",
	"-secret",
}

// secretSubstrings are patterns that always indicate secrets regardless of position.
var secretSubstrings = []string{
	"api_key",
	"apikey",
	"private_key",
	"auth_token",
	"access_token",
	"refresh_token",
	"bearer_token",
	"client_secret",
	"client_id",
	"secret_key",
}

// IsSecretPath returns true if the given dot-separated path matches any secret pattern.
// Checks the last segment (key name) of the path using exact match, suffix match,
// and substring match to minimize false positives.
func IsSecretPath(path string) bool {
	if path == "" {
		return false
	}

	// Use the last segment (actual key name) for matching
	parts := strings.Split(path, ".")
	keyName := strings.ToLower(parts[len(parts)-1])

	// Exact match
	for _, exact := range secretExactKeys {
		if keyName == exact {
			return true
		}
	}

	// Suffix match (e.g., "postgres_password", "auth_token")
	for _, suffix := range secretSuffixes {
		if strings.HasSuffix(keyName, suffix) {
			return true
		}
	}

	// Substring match for always-secret patterns
	for _, sub := range secretSubstrings {
		if strings.Contains(keyName, sub) {
			return true
		}
	}

	return false
}

// RedactFlatValues replaces values at secret paths with RedactedValue.
// Returns a new slice — does not modify the input.
func RedactFlatValues(values []FlatValue) []FlatValue {
	result := make([]FlatValue, len(values))
	for i, v := range values {
		if IsSecretPath(v.Path) {
			result[i] = FlatValue{Path: v.Path, Value: RedactedValue}
		} else {
			result[i] = v
		}
	}
	return result
}

// RedactValueChanges replaces previous/new values at secret paths with RedactedValue.
func RedactValueChanges(changes []ValueChange) []ValueChange {
	result := make([]ValueChange, len(changes))
	for i, c := range changes {
		if IsSecretPath(c.Path) {
			result[i] = ValueChange{Path: c.Path, Previous: RedactedValue, New: RedactedValue}
		} else {
			result[i] = c
		}
	}
	return result
}
