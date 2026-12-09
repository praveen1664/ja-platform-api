package fileformat

import "testing"

func TestIsSecretPath(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		// Exact key matches
		{"database.password", true},
		{"oauth.token", true},
		{"image.secret", true},
		{"db.apikey", true},
		{"auth.credentials", true},
		// Suffix matches
		{"auth.postgresPassword", false}, // camelCase — not a suffix match (no _ boundary)
		{"auth.postgres_password", true}, // underscore suffix
		{"auth.auth_token", true},
		{"db.access_token", true},
		{"tls.private_key", true},
		{"app.client_secret", true},
		{"tls.secret_key", true}, // "_key" suffix
		// Substring matches
		{"service.api_key", true},
		{"config.api_key_id", true}, // contains "api_key"
		// False positives that should NOT be redacted
		{"market.min_mcycle_price_collateral_token", false},
		{"market.max_collateral", false},
		{"config.token_refresh_interval", false}, // "token" is NOT a suffix — it's a prefix
		{"replicaCount", false},
		{"image.tag", false},
		{"service.type", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := IsSecretPath(tt.path); got != tt.want {
				t.Errorf("IsSecretPath(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestRedactFlatValues(t *testing.T) {
	values := []FlatValue{
		{Path: "auth.password", Value: "secret123"},
		{Path: "replicaCount", Value: 3},
		{Path: "db.token", Value: "tok-abc"},
	}

	redacted := RedactFlatValues(values)

	if redacted[0].Value != RedactedValue {
		t.Errorf("password not redacted: %v", redacted[0].Value)
	}
	if redacted[1].Value != 3 {
		t.Errorf("replicaCount should not be redacted: %v", redacted[1].Value)
	}
	if redacted[2].Value != RedactedValue {
		t.Errorf("token not redacted: %v", redacted[2].Value)
	}

	// Original should be unmodified
	if values[0].Value != "secret123" {
		t.Error("original slice was modified")
	}
}

func TestRedactValueChanges(t *testing.T) {
	changes := []ValueChange{
		{Path: "auth.password", Previous: "old", New: "new"},
		{Path: "replicaCount", Previous: 1, New: 3},
	}

	redacted := RedactValueChanges(changes)

	if redacted[0].Previous != RedactedValue || redacted[0].New != RedactedValue {
		t.Errorf("password change not redacted: %+v", redacted[0])
	}
	if redacted[1].Previous != 1 || redacted[1].New != 3 {
		t.Errorf("replicaCount should not be redacted: %+v", redacted[1])
	}
}
