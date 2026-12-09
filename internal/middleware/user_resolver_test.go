package middleware

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// testPrivateKeyPEM is a PEM-encoded EC P-256 key generated once for all tests.
var testPrivateKeyPEM string

func init() {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic("failed to generate test EC key: " + err.Error())
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		panic("failed to marshal test EC key: " + err.Error())
	}
	testPrivateKeyPEM = string(pem.EncodeToMemory(&pem.Block{
		Type:  "EC PRIVATE KEY",
		Bytes: der,
	}))
}

// newTestUserResolver creates a UserResolver for testing with the shared test key.
func newTestUserResolver(t *testing.T, serverURL string, cacheTTL time.Duration) *UserResolver {
	t.Helper()
	resolver, err := NewUserResolver(serverURL, "test-client-id", testPrivateKeyPEM, "test-kid", cacheTTL)
	if err != nil {
		t.Fatalf("NewUserResolver() error: %v", err)
	}
	return resolver
}

// writeJSON is a test helper that encodes v as JSON into w.
func writeJSON(w http.ResponseWriter, v interface{}) {
	_ = json.NewEncoder(w).Encode(v)
}

// newMockOktaServer creates a mock Okta server that handles the token endpoint
// and returns a single user with the given groups.
func newMockOktaServer(userID, email, firstName, lastName string, groups []string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/oauth2/v1/token":
			writeJSON(w, map[string]interface{}{
				"access_token": "mock-token",
				"expires_in":   3600,
				"token_type":   "Bearer",
			})
		case r.URL.Path == "/api/v1/users":
			writeJSON(w, []map[string]interface{}{
				{"id": userID, "profile": map[string]interface{}{
					"email":     email,
					"firstName": firstName,
					"lastName":  lastName,
				}},
			})
		case r.URL.Path == "/api/v1/users/"+userID+"/groups":
			var groupList []map[string]interface{}
			for _, g := range groups {
				groupList = append(groupList, map[string]interface{}{
					"profile": map[string]interface{}{"name": g},
				})
			}
			writeJSON(w, groupList)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestUserResolver_ResolvesGroups(t *testing.T) {
	server := newMockOktaServer("okta-user-1", "user@test.com", "Test", "User",
		[]string{"role_alpha_developer", "Everyone", "role_ja_devops"})
	defer server.Close()

	resolver := newTestUserResolver(t, server.URL, 5*time.Minute)
	info, err := resolver.Resolve("user@test.com")
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	if info.Email != "user@test.com" {
		t.Errorf("Email = %q, want %q", info.Email, "user@test.com")
	}
	if info.Name != "Test User" {
		t.Errorf("Name = %q, want %q", info.Name, "Test User")
	}
	// Only role_* groups are returned (Everyone is filtered out)
	if len(info.Groups) != 2 {
		t.Fatalf("Groups count = %d, want 2", len(info.Groups))
	}
	if info.Groups[0] != "role_alpha_developer" {
		t.Errorf("Groups[0] = %q, want %q", info.Groups[0], "role_alpha_developer")
	}
	if info.Groups[1] != "role_ja_devops" {
		t.Errorf("Groups[1] = %q, want %q", info.Groups[1], "role_ja_devops")
	}
}

func TestUserResolver_UnknownUser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/oauth2/v1/token" {
			writeJSON(w, map[string]interface{}{
				"access_token": "mock-token",
				"expires_in":   3600,
				"token_type":   "Bearer",
			})
			return
		}
		writeJSON(w, []map[string]interface{}{})
	}))
	defer server.Close()

	resolver := newTestUserResolver(t, server.URL, 5*time.Minute)
	_, err := resolver.Resolve("unknown@test.com")
	if err == nil {
		t.Fatal("expected error for unknown user, got nil")
	}
}

func TestUserResolver_CachesResults(t *testing.T) {
	callCount := 0
	server := newMockOktaServer("okta-user-1", "cached@test.com", "Cached", "User",
		[]string{"role_alpha_developer"})
	originalHandler := server.Config.Handler
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		originalHandler.ServeHTTP(w, r)
	})
	defer server.Close()

	resolver := newTestUserResolver(t, server.URL, 5*time.Minute)

	_, err := resolver.Resolve("cached@test.com")
	if err != nil {
		t.Fatalf("first Resolve() error: %v", err)
	}
	firstCount := callCount

	_, err = resolver.Resolve("cached@test.com")
	if err != nil {
		t.Fatalf("second Resolve() error: %v", err)
	}

	if callCount != firstCount {
		t.Errorf("expected cache hit (no new API calls), but call count went from %d to %d", firstCount, callCount)
	}
}

func TestUserResolver_CacheExpiry(t *testing.T) {
	callCount := 0
	server := newMockOktaServer("okta-user-1", "expiry@test.com", "Expiry", "Test",
		[]string{"role_alpha_developer"})
	originalHandler := server.Config.Handler
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		originalHandler.ServeHTTP(w, r)
	})
	defer server.Close()

	resolver := newTestUserResolver(t, server.URL, 1*time.Millisecond)

	_, _ = resolver.Resolve("expiry@test.com")
	firstCount := callCount

	time.Sleep(5 * time.Millisecond)

	_, _ = resolver.Resolve("expiry@test.com")
	if callCount == firstCount {
		t.Error("expected cache miss after TTL, but no new API calls were made")
	}
}

func TestUserResolver_SendsBearerToken(t *testing.T) {
	var receivedAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/oauth2/v1/token" {
			writeJSON(w, map[string]interface{}{
				"access_token": "test-bearer-token",
				"expires_in":   3600,
				"token_type":   "Bearer",
			})
			return
		}
		receivedAuth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/api/v1/users":
			writeJSON(w, []map[string]interface{}{
				{"id": "u1", "profile": map[string]interface{}{
					"email":     "auth@test.com",
					"firstName": "Auth",
					"lastName":  "Test",
				}},
			})
		case "/api/v1/users/u1/groups":
			writeJSON(w, []map[string]interface{}{})
		}
	}))
	defer server.Close()

	resolver := newTestUserResolver(t, server.URL, 5*time.Minute)
	_, _ = resolver.Resolve("auth@test.com")

	if receivedAuth != "Bearer test-bearer-token" {
		t.Errorf("Authorization header = %q, want %q", receivedAuth, "Bearer test-bearer-token")
	}
}

func TestUserResolver_TokenRefresh(t *testing.T) {
	tokenCallCount := 0
	server := newMockOktaServer("okta-user-1", "refresh@test.com", "Refresh", "User",
		[]string{"role_alpha_developer"})
	originalHandler := server.Config.Handler
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/oauth2/v1/token" {
			tokenCallCount++
		}
		originalHandler.ServeHTTP(w, r)
	})
	defer server.Close()

	resolver := newTestUserResolver(t, server.URL, 5*time.Minute)

	// Simulate an already-expired token
	resolver.tokenMu.Lock()
	resolver.accessToken = "expired-token"
	resolver.tokenExpiry = time.Now().Add(-1 * time.Minute)
	resolver.tokenMu.Unlock()

	_, err := resolver.Resolve("refresh@test.com")
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	if tokenCallCount != 1 {
		t.Errorf("expected 1 token refresh call, got %d", tokenCallCount)
	}

	resolver.tokenMu.RLock()
	newToken := resolver.accessToken
	resolver.tokenMu.RUnlock()

	if newToken != "mock-token" {
		t.Errorf("access token = %q, want %q", newToken, "mock-token")
	}
}

func TestUserResolver_InvalidPEM(t *testing.T) {
	_, err := NewUserResolver("https://example.com", "client-id", "not-a-pem", "kid", 5*time.Minute)
	if err == nil {
		t.Fatal("expected error for invalid PEM, got nil")
	}
}

func TestUserResolver_JWTAssertionSent(t *testing.T) {
	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/oauth2/v1/token" {
			body := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(body)
			receivedBody = string(body)
			writeJSON(w, map[string]interface{}{
				"access_token": "mock-token",
				"expires_in":   3600,
				"token_type":   "Bearer",
			})
			return
		}
		writeJSON(w, []map[string]interface{}{
			{"id": "u1", "profile": map[string]interface{}{
				"email": "jwt@test.com", "firstName": "JWT", "lastName": "Test",
			}},
		})
	}))
	defer server.Close()

	resolver := newTestUserResolver(t, server.URL, 5*time.Minute)
	_, _ = resolver.Resolve("jwt@test.com")

	if receivedBody == "" {
		t.Fatal("no token request body received")
	}
	if !contains(receivedBody, "client_assertion_type=urn") {
		t.Error("token request missing client_assertion_type")
	}
	if !contains(receivedBody, "client_assertion=eyJ") {
		t.Error("token request missing client_assertion (JWT)")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
