package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func TestGetUserFromContext_NoUser(t *testing.T) {
	ctx := context.Background()
	user := GetUserFromContext(ctx)

	if user != nil {
		t.Errorf("GetUserFromContext() with empty context = %v, want nil", user)
	}
}

func TestGetUserFromContext_WithUser(t *testing.T) {
	expectedUser := &User{
		Subject: "user123",
		Email:   "test@example.com",
		Name:    "Test User",
		Groups:  []string{"group1", "group2"},
	}

	ctx := SetUserInContext(context.Background(), expectedUser)
	user := GetUserFromContext(ctx)

	if user == nil {
		t.Fatal("GetUserFromContext() returned nil, want user")
	}

	if user.Subject != expectedUser.Subject {
		t.Errorf("GetUserFromContext().Subject = %v, want %v", user.Subject, expectedUser.Subject)
	}

	if user.Email != expectedUser.Email {
		t.Errorf("GetUserFromContext().Email = %v, want %v", user.Email, expectedUser.Email)
	}

	if user.Name != expectedUser.Name {
		t.Errorf("GetUserFromContext().Name = %v, want %v", user.Name, expectedUser.Name)
	}

	if len(user.Groups) != len(expectedUser.Groups) {
		t.Errorf("GetUserFromContext().Groups length = %v, want %v", len(user.Groups), len(expectedUser.Groups))
	}
}

func TestGetStringClaim(t *testing.T) {
	tests := []struct {
		name   string
		claims map[string]interface{}
		key    string
		want   string
	}{
		{
			name:   "existing string claim",
			claims: map[string]interface{}{"sub": "user123"},
			key:    "sub",
			want:   "user123",
		},
		{
			name:   "missing claim",
			claims: map[string]interface{}{"sub": "user123"},
			key:    "email",
			want:   "",
		},
		{
			name:   "non-string claim",
			claims: map[string]interface{}{"count": 42},
			key:    "count",
			want:   "",
		},
		{
			name:   "nil claims",
			claims: nil,
			key:    "sub",
			want:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := getStringClaim(tt.claims, tt.key)
			if got != tt.want {
				t.Errorf("getStringClaim() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetStringSliceClaim(t *testing.T) {
	tests := []struct {
		name   string
		claims map[string]interface{}
		key    string
		want   []string
	}{
		{
			name:   "existing string slice claim",
			claims: map[string]interface{}{"groups": []string{"admin", "users"}},
			key:    "groups",
			want:   []string{"admin", "users"},
		},
		{
			name:   "interface slice claim",
			claims: map[string]interface{}{"groups": []interface{}{"admin", "users"}},
			key:    "groups",
			want:   []string{"admin", "users"},
		},
		{
			name:   "missing claim",
			claims: map[string]interface{}{"sub": "user123"},
			key:    "groups",
			want:   nil,
		},
		{
			name:   "non-slice claim",
			claims: map[string]interface{}{"groups": "not-a-slice"},
			key:    "groups",
			want:   nil,
		},
		{
			name:   "nil claims",
			claims: nil,
			key:    "groups",
			want:   nil,
		},
		{
			name:   "mixed interface slice",
			claims: map[string]interface{}{"groups": []interface{}{"admin", 42, "users"}},
			key:    "groups",
			want:   []string{"admin", "users"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := getStringSliceClaim(tt.claims, tt.key)
			if !stringSliceEqual(got, tt.want) {
				t.Errorf("getStringSliceClaim() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWriteAuthError(t *testing.T) {
	w := httptest.NewRecorder()
	writeAuthError(w, "test error message")

	if w.Code != http.StatusUnauthorized {
		t.Errorf("writeAuthError() status = %v, want %v", w.Code, http.StatusUnauthorized)
	}

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("writeAuthError() Content-Type = %v, want application/json", contentType)
	}

	var response map[string]string
	err := json.NewDecoder(w.Body).Decode(&response)
	if err != nil {
		t.Fatalf("writeAuthError() response is not valid JSON: %v", err)
	}

	if response["error"] != "unauthorized" {
		t.Errorf("writeAuthError() error = %v, want unauthorized", response["error"])
	}

	if response["message"] != "test error message" {
		t.Errorf("writeAuthError() message = %v, want test error message", response["message"])
	}
}

func TestNameFromEmail(t *testing.T) {
	tests := []struct {
		email string
		want  string
	}{
		{"advancetechie@justadvancetechnology.io", "Advancetechie"},
		{"jdoe@justadvancetechnology.io", "Jdoe"},
		{"advancetechie+test@justadvancetechnology.io", "Advancetechie"},
		{"john_doe@justadvancetechnology.io", "John Doe"},
		{"", ""},
		{"noatsign", "noatsign"},
	}

	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			got := nameFromEmail(tt.email)
			if got != tt.want {
				t.Errorf("nameFromEmail(%q) = %q, want %q", tt.email, got, tt.want)
			}
		})
	}
}

// TestApplyAdminHeaders_NonAdminWithAdminMode tests that non-admin users get rejected
// when sending X-Admin-Mode: true header.
//
// Design choice: The admin header validation is extracted into applyAdminHeaders()
// to enable unit testing without mocking Okta JWT verification. The full Auth middleware
// requires valid JWTs, which is impractical to mock in unit tests.
func TestApplyAdminHeaders_NonAdminWithAdminMode(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	req.Header.Set("X-Admin-Mode", "true")

	user := &User{
		Subject: "user1",
		Email:   "dev@test.com",
		Groups:  []string{"role_alpha_developer"}, // not admin
	}

	err := applyAdminHeaders(req, user)
	if err == nil {
		t.Fatal("expected error for non-admin user with X-Admin-Mode header, got nil")
	}
}

// TestApplyAdminHeaders_NonAdminWithAssumeRole tests that non-admin users get rejected
// when sending X-Assume-Role header.
func TestApplyAdminHeaders_NonAdminWithAssumeRole(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	req.Header.Set("X-Assume-Role", "role_alpha_devops")

	user := &User{
		Subject: "user1",
		Email:   "dev@test.com",
		Groups:  []string{"role_alpha_developer"}, // not admin
	}

	err := applyAdminHeaders(req, user)
	if err == nil {
		t.Fatal("expected error for non-admin user with X-Assume-Role header, got nil")
	}
}

// TestApplyAdminHeaders_AdminWithAdminHeaders tests that admin users can use admin headers.
//
// The assumed role here is one the caller actually holds. A read-tier admin may
// NOT assume an arbitrary unheld role: since the authorization layer swaps the
// assumed role in wholesale, that would grant the unheld role's write/secrets
// access, which is a widening. See
// TestApplyAdminHeaders_AssumeRoleRequiresMembership.
func TestApplyAdminHeaders_AdminWithAdminHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	req.Header.Set("X-Admin-Mode", "true")
	req.Header.Set("X-Assume-Role", "role_alpha_devops")

	user := &User{
		Subject: "user1",
		Email:   "admin@test.com",
		Groups:  []string{"role_ja_platform_devops", "role_alpha_devops"}, // admin role + the assumed role
	}

	err := applyAdminHeaders(req, user)
	if err != nil {
		t.Fatalf("expected no error for admin user with admin headers, got: %v", err)
	}
	if !user.AdminMode {
		t.Error("expected AdminMode to be true after applying headers")
	}
	if user.AssumeRole != "role_alpha_devops" {
		t.Errorf("expected AssumeRole to be 'role_alpha_devops', got %q", user.AssumeRole)
	}
}

// A full-tier admin keeps the ability to inspect as an arbitrary role: in admin
// mode they already hold every cross-project permission, so assuming any role
// can only narrow what they can reach.
func TestApplyAdminHeaders_FullAdminMayAssumeUnheldRole(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	req.Header.Set("X-Admin-Mode", "true")
	req.Header.Set("X-Assume-Role", "role_alpha_devops")

	user := &User{
		Subject: "user1",
		Email:   "admin@test.com",
		Groups:  []string{"role_ja_admin"}, // full tier, does NOT hold role_alpha_devops
	}

	if err := applyAdminHeaders(req, user); err != nil {
		t.Fatalf("full admin must be able to assume an unheld role, got: %v", err)
	}
	if user.AssumeRole != "role_alpha_devops" {
		t.Errorf("expected AssumeRole to be 'role_alpha_devops', got %q", user.AssumeRole)
	}
}

// TestApplyAdminHeaders_NoHeaders tests that requests without admin headers pass through.
func TestApplyAdminHeaders_NoHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)

	user := &User{
		Subject: "user1",
		Email:   "dev@test.com",
		Groups:  []string{"role_alpha_developer"},
	}

	err := applyAdminHeaders(req, user)
	if err != nil {
		t.Fatalf("expected no error for request without admin headers, got: %v", err)
	}
	if user.AdminMode {
		t.Error("expected AdminMode to remain false")
	}
	if user.AssumeRole != "" {
		t.Error("expected AssumeRole to remain empty")
	}
}

// TestApplyAdminHeaders_DeniedAttemptAudited tests that a denied admin-mode
// elevation attempt emits a WARN audit log before the 403 error is returned.
func TestApplyAdminHeaders_DeniedAttemptAudited(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets", http.NoBody)
	req.Header.Set("X-Admin-Mode", "true")
	user := &User{Email: "dev@justadvancetechnology.io", Groups: []string{"role_alpha_developer"}}

	if err := applyAdminHeaders(req, user); err == nil {
		t.Fatal("expected error for non-admin with X-Admin-Mode, got nil")
	}

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v (raw: %s)", err, buf.String())
	}
	if entry["audit"] != true {
		t.Errorf("audit = %v, want true", entry["audit"])
	}
	if entry["admin_mode_denied"] != true {
		t.Errorf("admin_mode_denied = %v, want true", entry["admin_mode_denied"])
	}
	if entry["user"] != "dev@justadvancetechnology.io" {
		t.Errorf("user = %v, want dev@justadvancetechnology.io", entry["user"])
	}
	if entry["path"] != "/api/v1/secrets" {
		t.Errorf("path = %v, want /api/v1/secrets", entry["path"])
	}
}

// A read-tier admin must NOT be able to assume a full-admin role (escalation).
func TestApplyAdminHeaders_AssumeRoleTierEscalationDenied(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets", http.NoBody)
	req.Header.Set("X-Admin-Mode", "true")
	req.Header.Set("X-Assume-Role", "role_ja_admin") // Full tier
	user := &User{
		Email:  "devops@justadvancetechnology.io",
		Groups: []string{"role_ja_platform_devops"}, // Read tier only
	}

	if err := applyAdminHeaders(req, user); err == nil {
		t.Fatal("expected error: read-tier admin must not assume a full-admin role")
	}

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v (raw: %s)", err, buf.String())
	}
	if entry["audit"] != true || entry["admin_mode_denied"] != true {
		t.Errorf("expected audited denial, got: %v", entry)
	}
	if entry["assume_role"] != "role_ja_admin" {
		t.Errorf("assume_role = %v, want role_ja_admin", entry["assume_role"])
	}
}

// A full admin may still assume a lesser/equal role (downscoping preserved).
func TestApplyAdminHeaders_AssumeRoleDownscopeAllowed(t *testing.T) {
	cases := []struct {
		name   string
		assume string
	}{
		{"full assumes read", "role_ja_platform_devops"},
		{"full assumes equal", "role_ja_admin"},
		{"full assumes non-admin", "role_alpha_devops"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/apps", http.NoBody)
			req.Header.Set("X-Admin-Mode", "true")
			req.Header.Set("X-Assume-Role", tc.assume)
			user := &User{
				Email:  "admin@justadvancetechnology.io",
				Groups: []string{"role_ja_admin"}, // Full tier
			}
			if err := applyAdminHeaders(req, user); err != nil {
				t.Fatalf("full admin assuming %q should be allowed, got: %v", tc.assume, err)
			}
			if user.AssumeRole != tc.assume {
				t.Errorf("AssumeRole = %q, want %q", user.AssumeRole, tc.assume)
			}
		})
	}
}

// TestWriteForbiddenError validates the 403 response format used for admin header violations.
func TestWriteForbiddenError(t *testing.T) {
	w := httptest.NewRecorder()
	writeForbiddenError(w, "admin mode and assume-role require admin privileges")

	if w.Code != http.StatusForbidden {
		t.Errorf("writeForbiddenError() status = %v, want %v", w.Code, http.StatusForbidden)
	}

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("writeForbiddenError() Content-Type = %v, want application/json", contentType)
	}

	var response map[string]string
	err := json.NewDecoder(w.Body).Decode(&response)
	if err != nil {
		t.Fatalf("writeForbiddenError() response is not valid JSON: %v", err)
	}

	if response["error"] != "forbidden" {
		t.Errorf("writeForbiddenError() error = %v, want forbidden", response["error"])
	}
}

// TestServiceAuthPath_ValidImpersonation tests the full middleware service auth path
// using the extracted handleServiceAuth method via ServiceAuth.Authenticate.
func TestServiceAuthPath_ValidImpersonation(t *testing.T) {
	groups := []string{"role_alpha_developer"}
	resolver, server := newTestResolver(t, groups)
	defer server.Close()
	keys := map[string]string{"agent-slack": "svc-key-123"}
	sa := NewServiceAuth(keys, resolver)

	user, serviceName, err := sa.Authenticate("svc-key-123", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if serviceName != "agent-slack" {
		t.Errorf("serviceName = %q, want %q", serviceName, "agent-slack")
	}
	if user.ImpersonatedBy != "agent-slack" {
		t.Errorf("ImpersonatedBy = %q, want %q", user.ImpersonatedBy, "agent-slack")
	}
	if user.Email != "user@test.com" {
		t.Errorf("Email = %q, want %q", user.Email, "user@test.com")
	}
}

// TestServiceAuthPath_RegularUserCannotImpersonate tests that JWT tokens are not
// recognized as service tokens (X-On-Behalf-Of is never read for JWT users).
func TestServiceAuthPath_RegularUserCannotImpersonate(t *testing.T) {
	sa := NewServiceAuth(nil, nil)

	if sa.IsServiceToken("any-jwt-token") {
		t.Error("regular JWT should not be recognized as service token")
	}
}

// stringSliceEqual compares two string slices for equality.
func stringSliceEqual(a, b []string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
