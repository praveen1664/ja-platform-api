//go:build integration

package middleware

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// TestUserResolver_RealOkta tests the UserResolver against the real Okta Management API.
// Run with: go test ./internal/middleware/ -tags integration -run TestUserResolver_RealOkta -v
//
// Required env vars:
//   - OKTA_ORG_NAME, OKTA_BASE_URL: Okta org coordinates
//   - OKTA_SERVICE_CLIENT_ID: service app client ID
//   - OKTA_SERVICE_PRIVATE_KEY: PEM-encoded EC P-256 private key
//   - OKTA_SERVICE_KEY_ID: JWK key ID registered with the app
func TestUserResolver_RealOkta(t *testing.T) {
	orgName := os.Getenv("OKTA_ORG_NAME")
	baseDomain := os.Getenv("OKTA_BASE_URL")
	clientID := os.Getenv("OKTA_SERVICE_CLIENT_ID")
	privateKey := os.Getenv("OKTA_SERVICE_PRIVATE_KEY")
	keyID := os.Getenv("OKTA_SERVICE_KEY_ID")

	if orgName == "" || baseDomain == "" || clientID == "" || privateKey == "" || keyID == "" {
		t.Skip("OKTA_ORG_NAME, OKTA_BASE_URL, OKTA_SERVICE_CLIENT_ID, OKTA_SERVICE_PRIVATE_KEY, and OKTA_SERVICE_KEY_ID must be set")
	}

	oktaOrgURL := fmt.Sprintf("https://%s.%s", orgName, baseDomain)
	resolver, err := NewUserResolver(oktaOrgURL, clientID, privateKey, keyID, 5*time.Minute)
	if err != nil {
		t.Fatalf("NewUserResolver() error: %v", err)
	}

	t.Run("known_user", func(t *testing.T) {
		info, err := resolver.Resolve("advancetechie@justadvancetechnology.io")
		if err != nil {
			t.Fatalf("Resolve() error: %v", err)
		}
		t.Logf("Email: %s", info.Email)
		t.Logf("Name: %s", info.Name)
		t.Logf("Groups (%d):", len(info.Groups))
		for _, g := range info.Groups {
			t.Logf("  - %s", g)
		}
		if len(info.Groups) == 0 {
			t.Error("expected at least one group")
		}
	})

	t.Run("cache_hit", func(t *testing.T) {
		start := time.Now()
		info, err := resolver.Resolve("advancetechie@justadvancetechnology.io")
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("Resolve() error: %v", err)
		}
		t.Logf("Cache hit in %v (groups: %d)", elapsed, len(info.Groups))
		if elapsed > 10*time.Millisecond {
			t.Errorf("cache hit took %v, expected < 10ms", elapsed)
		}
	})

	t.Run("unknown_user", func(t *testing.T) {
		_, err := resolver.Resolve("nonexistent-user-12345@justadvancetechnology.io")
		if err == nil {
			t.Fatal("expected error for unknown user, got nil")
		}
		t.Logf("Unknown user correctly rejected: %v", err)
	})
}
