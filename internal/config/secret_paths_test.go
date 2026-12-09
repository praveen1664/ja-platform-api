package config

import "testing"

// TestSecretPaths pins the fixed secret-store paths to their deployment-contract
// values. These constants are the single source of truth consumed by the config
// loader, the Linear token service, and the agent-config handler; an accidental
// change here would silently redirect secret reads in production, so the exact
// strings are asserted rather than left to drift.
func TestSecretPaths(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"api", SecretPathAPI, "/apps/just-advance-hosting-services/api"},
		{"agent", SecretPathAgent, "/apps/just-advance-hosting-services/agent"},
		{"slack-bot", SecretPathSlackBot, "/apps/just-advance-hosting-services/slack-bot"},
		{"okta", SecretPathOkta, "/apps/okta/just-advance-hosting-services"},
		{"authentik", SecretPathAuthentik, "/apps/authentik/just-advance-hosting-services"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("%s path = %q, want %q", tt.name, tt.got, tt.want)
			}
		})
	}
}
