package middleware

import (
	"net/http/httptest"
	"testing"
	"time"
)

// newTestResolver creates a UserResolver backed by a mock Okta server
// that returns the given groups for any user lookup.
func newTestResolver(t *testing.T, groups []string) (*UserResolver, *httptest.Server) {
	t.Helper()
	server := newMockOktaServer("u1", "user@test.com", "Test", "User", groups)
	resolver := newTestUserResolver(t, server.URL, 5*time.Minute)
	return resolver, server
}

func TestServiceAuth_ValidKeyAndImpersonation(t *testing.T) {
	keys := map[string]string{"agent-slack": "secret-key-1"}
	resolver, server := newTestResolver(t, []string{"role_alpha_developer"})
	defer server.Close()
	sa := NewServiceAuth(keys, resolver)

	user, serviceName, err := sa.Authenticate("secret-key-1", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if serviceName != "agent-slack" {
		t.Errorf("serviceName = %q, want %q", serviceName, "agent-slack")
	}
	if user.Email != "user@test.com" {
		t.Errorf("user.Email = %q, want %q", user.Email, "user@test.com")
	}
	if user.ImpersonatedBy != "agent-slack" {
		t.Errorf("user.ImpersonatedBy = %q, want %q", user.ImpersonatedBy, "agent-slack")
	}
	if len(user.Groups) != 1 || user.Groups[0] != "role_alpha_developer" {
		t.Errorf("user.Groups = %v, want [role_alpha_developer]", user.Groups)
	}
	if user.Subject != "service:agent-slack:user@test.com" {
		t.Errorf("user.Subject = %q, want %q", user.Subject, "service:agent-slack:user@test.com")
	}
}

func TestServiceAuth_InvalidKey(t *testing.T) {
	keys := map[string]string{"agent-slack": "secret-key-1"}
	sa := NewServiceAuth(keys, nil)

	_, _, err := sa.Authenticate("wrong-key", "user@test.com")
	if err == nil {
		t.Fatal("expected error for invalid key, got nil")
	}
}

func TestServiceAuth_ServiceOnlyAuth(t *testing.T) {
	keys := map[string]string{"agent-slack": "secret-key-1"}
	sa := NewServiceAuth(keys, nil)

	user, serviceName, err := sa.Authenticate("secret-key-1", "")
	if err != nil {
		t.Fatalf("expected service-only auth to succeed, got: %v", err)
	}
	if serviceName != "agent-slack" {
		t.Errorf("serviceName = %q, want %q", serviceName, "agent-slack")
	}
	if user.ImpersonatedBy != "agent-slack" {
		t.Errorf("ImpersonatedBy = %q, want %q", user.ImpersonatedBy, "agent-slack")
	}
	if user.Email != "" {
		t.Errorf("Email = %q, want empty for service-only auth", user.Email)
	}
}

func TestServiceAuth_IsServiceToken(t *testing.T) {
	keys := map[string]string{"agent-slack": "secret-key-1"}
	sa := NewServiceAuth(keys, nil)

	if !sa.IsServiceToken("secret-key-1") {
		t.Error("IsServiceToken() = false for valid key, want true")
	}
	if sa.IsServiceToken("not-a-key") {
		t.Error("IsServiceToken() = true for invalid key, want false")
	}
}

func TestServiceAuth_Refresh(t *testing.T) {
	sa := NewServiceAuth(map[string]string{"old-svc": "old-key"}, nil)

	if !sa.IsServiceToken("old-key") {
		t.Fatal("old key should be valid before refresh")
	}

	// Refresh with new keys
	sa.Refresh(map[string]string{"new-svc": "new-key"})

	if sa.IsServiceToken("old-key") {
		t.Error("old key should be invalid after refresh")
	}
	if !sa.IsServiceToken("new-key") {
		t.Error("new key should be valid after refresh")
	}
}

func TestServiceAuth_NoKeysConfigured(t *testing.T) {
	sa := NewServiceAuth(nil, nil)

	if sa.IsServiceToken("anything") {
		t.Error("IsServiceToken() should return false when no keys configured")
	}
}
