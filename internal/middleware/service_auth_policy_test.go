package middleware

import (
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

// A bare string secret value is the legacy form. It must keep working as a valid
// token, but must NOT carry any admin capability: a key that never declared a
// tier does not get one.
func TestServiceAuth_LegacyPlainKeyIsCappedAtNone(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()
	sa := NewServiceAuth(map[string]string{"agent-slack": "raw-token"}, resolver)

	if !sa.IsServiceToken("raw-token") {
		t.Fatal("legacy plain key must remain a valid service token")
	}

	user, _, err := sa.Authenticate("raw-token", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	// The impersonated identity is a real full admin, but the credential caps it.
	if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierNone {
		t.Errorf("legacy key MaxEffectiveAdminTier() = %v, want none", got)
	}
}

// A JSON policy value declares the token plus its ceiling and allowed subjects.
func TestServiceAuth_PolicyKeyCapsAdminTier(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()
	policy := `{"key":"tok-read","maxAdminTier":"read"}`
	sa := NewServiceAuth(map[string]string{"agent-slack": policy}, resolver)

	if !sa.IsServiceToken("tok-read") {
		t.Fatal("token declared inside the JSON policy must be a valid service token")
	}
	// The raw JSON must never itself be accepted as a token.
	if sa.IsServiceToken(policy) {
		t.Error("raw policy JSON must not be accepted as a token")
	}

	user, serviceName, err := sa.Authenticate("tok-read", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if serviceName != "agent-slack" {
		t.Errorf("serviceName = %q, want agent-slack", serviceName)
	}
	// Impersonating a full admin, but clamped to read by the credential.
	if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierRead {
		t.Errorf("MaxEffectiveAdminTier() = %v, want read", got)
	}
}

func TestServiceAuth_PolicyKeyFullTierAllowed(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()
	sa := NewServiceAuth(map[string]string{
		"agent-admin": `{"key":"tok-full","maxAdminTier":"full"}`,
	}, resolver)

	user, _, err := sa.Authenticate("tok-full", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierFull {
		t.Errorf("MaxEffectiveAdminTier() = %v, want full", got)
	}
}

// allowedSubjects restricts WHICH identities a key may impersonate. This is the
// second half of the protection: even an admin-capable key can be pinned to a
// known set of subjects.
func TestServiceAuth_AllowedSubjects(t *testing.T) {
	tests := []struct {
		name       string
		policy     string
		onBehalfOf string
		wantErr    bool
	}{
		{
			name:       "subject in allowlist is accepted",
			policy:     `{"key":"tok","allowedSubjects":["user@test.com","other@test.com"]}`,
			onBehalfOf: "user@test.com",
			wantErr:    false,
		},
		{
			name:       "subject outside allowlist is rejected",
			policy:     `{"key":"tok","allowedSubjects":["other@test.com"]}`,
			onBehalfOf: "user@test.com",
			wantErr:    true,
		},
		{
			name:       "empty allowlist permits any subject",
			policy:     `{"key":"tok","allowedSubjects":[]}`,
			onBehalfOf: "user@test.com",
			wantErr:    false,
		},
		{
			name:       "absent allowlist permits any subject",
			policy:     `{"key":"tok"}`,
			onBehalfOf: "user@test.com",
			wantErr:    false,
		},
		{
			// Email casing varies between IdP and caller; matching must not be
			// defeated by case alone.
			name:       "allowlist match is case-insensitive",
			policy:     `{"key":"tok","allowedSubjects":["User@Test.com"]}`,
			onBehalfOf: "user@test.com",
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver, server := newTestResolver(t, []string{"role_alpha_developer"})
			defer server.Close()
			sa := NewServiceAuth(map[string]string{"agent-slack": tt.policy}, resolver)

			_, _, err := sa.Authenticate("tok", tt.onBehalfOf)
			if tt.wantErr {
				if err == nil {
					t.Fatal("Authenticate() = nil error, want rejection")
				}
				return
			}
			if err != nil {
				t.Fatalf("Authenticate() unexpected error: %v", err)
			}
		})
	}
}

// A policy that cannot be parsed must cause the key to be DROPPED, never loaded
// as an unrestricted key. Fail closed.
func TestServiceAuth_MalformedPolicyDropsKey(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{"truncated json", `{"key":"tok","maxAdminTier":`},
		{"json without key field", `{"maxAdminTier":"full"}`},
		{"json with empty key", `{"key":"","maxAdminTier":"read"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sa := NewServiceAuth(map[string]string{"agent-bad": tt.value}, nil)
			if sa.IsServiceToken("tok") {
				t.Error("malformed policy must not yield a usable token")
			}
			if sa.IsServiceToken(tt.value) {
				t.Error("malformed policy value must not be accepted as a raw token")
			}
		})
	}
}

// An unrecognised tier keeps the key alive (a typo should not take a bot fully
// offline) but grants no admin capability. Fail closed on privilege.
func TestServiceAuth_UnknownTierCapsAtNone(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()
	sa := NewServiceAuth(map[string]string{
		"agent-slack": `{"key":"tok","maxAdminTier":"superadmin"}`,
	}, resolver)

	user, _, err := sa.Authenticate("tok", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierNone {
		t.Errorf("unknown tier MaxEffectiveAdminTier() = %v, want none", got)
	}
}

// Service-only auth (no impersonation) must also carry the cap.
func TestServiceAuth_ServiceOnlyCarriesCap(t *testing.T) {
	sa := NewServiceAuth(map[string]string{
		"agent-slack": `{"key":"tok","maxAdminTier":"read"}`,
	}, nil)

	user, _, err := sa.Authenticate("tok", "")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if _, capped := user.AdminCap.Ceiling(); !capped {
		t.Error("service-only identity must carry the credential cap")
	}
}

// Two secrets resolving to the same token must not produce a cap that depends on
// map iteration order. Go randomizes map range order and the key store re-runs
// this on every poll, so "last writer wins" would make the effective ceiling
// flip between refreshes. Resolve deterministically to the most restrictive cap.
func TestServiceAuth_DuplicateTokenTakesMostRestrictiveCap(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()

	// Same token declared twice: once permissive, once as a bare legacy token
	// (which carries no admin capability at all).
	values := map[string]string{
		"jas-agent-v2": `{"key":"dup-tok","maxAdminTier":"full"}`,
		"jas-agent":    "dup-tok",
	}

	// Repeat enough times that a map-order-dependent result would show up.
	for i := range 50 {
		sa := NewServiceAuth(values, resolver)
		user, _, err := sa.Authenticate("dup-tok", "user@test.com")
		if err != nil {
			t.Fatalf("iteration %d: Authenticate() error: %v", i, err)
		}
		if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierNone {
			t.Fatalf("iteration %d: MaxEffectiveAdminTier() = %v, want none (most restrictive)", i, got)
		}
	}
}

// Duplicate tokens must also intersect the subject allowlists rather than
// letting one policy's wider list win.
func TestServiceAuth_DuplicateTokenIntersectsAllowedSubjects(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_alpha_developer"})
	defer server.Close()

	values := map[string]string{
		"a": `{"key":"dup","maxAdminTier":"none","allowedSubjects":["user@test.com"]}`,
		"b": `{"key":"dup","maxAdminTier":"none","allowedSubjects":["other@test.com"]}`,
	}

	for i := range 50 {
		sa := NewServiceAuth(values, resolver)
		// Neither subject may be permitted: an intersection of disjoint lists is
		// empty, and an empty result here must deny rather than allow-all.
		if _, _, err := sa.Authenticate("dup", "user@test.com"); err == nil {
			t.Fatalf("iteration %d: expected denial for subject outside the intersection", i)
		}
	}
}

// strings.TrimSpace does not strip a UTF-8 BOM, so a BOM-prefixed policy would
// fail the "{" check and be taken as a bare token equal to the whole document.
func TestServiceAuth_PolicyWithBOMIsStillParsed(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()
	policy := "\uFEFF" + `{"key":"bom-tok","maxAdminTier":"read"}`
	sa := NewServiceAuth(map[string]string{"agent-slack": policy}, resolver)

	if !sa.IsServiceToken("bom-tok") {
		t.Error("token inside a BOM-prefixed policy must be registered")
	}
	if sa.IsServiceToken(policy) {
		t.Error("BOM-prefixed policy document must not be accepted as a raw token")
	}
}

// The client-facing secret value is consumed verbatim as the bearer token by the
// bots, MCP and frontend (secretKeyRef -> env var -> `Bearer <value>`), so it
// MUST stay a bare token in any environment that feeds those consumers. A policy
// therefore has to be attachable out-of-band, keyed by service name, without
// touching the value the clients read.
func TestServiceAuth_SidecarPolicyCapsBareToken(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()

	sa := NewServiceAuth(map[string]string{"jas-agent": "bare-tok"}, resolver)
	sa.RefreshWithPolicies(
		map[string]string{"jas-agent": "bare-tok"},
		map[string]string{"jas-agent": `{"maxAdminTier":"read"}`},
	)

	// The token the clients send is unchanged.
	if !sa.IsServiceToken("bare-tok") {
		t.Fatal("bare token must remain valid when a sidecar policy is attached")
	}

	user, _, err := sa.Authenticate("bare-tok", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	// Impersonating a full admin, but the sidecar policy caps it at read.
	if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierRead {
		t.Errorf("MaxEffectiveAdminTier() = %v, want read", got)
	}
}

// A sidecar policy may also restrict subjects without changing the token.
func TestServiceAuth_SidecarPolicyRestrictsSubjects(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_alpha_developer"})
	defer server.Close()

	sa := NewServiceAuth(nil, resolver)
	sa.RefreshWithPolicies(
		map[string]string{"jas-agent": "bare-tok"},
		map[string]string{"jas-agent": `{"maxAdminTier":"none","allowedSubjects":["allowed@test.com"]}`},
	)

	if _, _, err := sa.Authenticate("bare-tok", "user@test.com"); err == nil {
		t.Error("subject outside the sidecar allowlist must be rejected")
	}
	if _, _, err := sa.Authenticate("bare-tok", "allowed@test.com"); err != nil {
		t.Errorf("subject inside the sidecar allowlist must be accepted, got: %v", err)
	}
}

// Absent a sidecar policy a bare token keeps the secure default of no admin.
func TestServiceAuth_NoSidecarPolicyKeepsBareTokenAtNone(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()

	sa := NewServiceAuth(nil, resolver)
	sa.RefreshWithPolicies(map[string]string{"jas-agent": "bare-tok"}, nil)

	user, _, err := sa.Authenticate("bare-tok", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierNone {
		t.Errorf("MaxEffectiveAdminTier() = %v, want none", got)
	}
}

// When a value is inline JSON AND a sidecar policy exists, the stricter of the
// two wins, so adding a sidecar can never widen an already-capped key.
func TestServiceAuth_SidecarAndInlineTakeStricter(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()

	sa := NewServiceAuth(nil, resolver)
	sa.RefreshWithPolicies(
		map[string]string{"agent": `{"key":"tok","maxAdminTier":"read"}`},
		map[string]string{"agent": `{"maxAdminTier":"full"}`}, // attempts to widen
	)

	user, _, err := sa.Authenticate("tok", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierRead {
		t.Errorf("MaxEffectiveAdminTier() = %v, want read (sidecar must not widen)", got)
	}
}

// A malformed sidecar policy must not silently leave the key uncapped.
func TestServiceAuth_MalformedSidecarCapsAtNone(t *testing.T) {
	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()

	sa := NewServiceAuth(nil, resolver)
	sa.RefreshWithPolicies(
		map[string]string{"agent": "tok"},
		map[string]string{"agent": `{"maxAdminTier":`},
	)

	user, _, err := sa.Authenticate("tok", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierNone {
		t.Errorf("MaxEffectiveAdminTier() = %v, want none", got)
	}
}

// Refresh must swap policies atomically, including revoking a policy key.
func TestServiceAuth_RefreshReplacesPolicies(t *testing.T) {
	sa := NewServiceAuth(map[string]string{
		"agent-slack": `{"key":"old-tok","maxAdminTier":"read"}`,
	}, nil)

	if !sa.IsServiceToken("old-tok") {
		t.Fatal("old token should be valid before refresh")
	}

	sa.Refresh(map[string]string{
		"agent-slack": `{"key":"new-tok","maxAdminTier":"none"}`,
	})

	if sa.IsServiceToken("old-tok") {
		t.Error("old token must be invalid after refresh")
	}
	if !sa.IsServiceToken("new-tok") {
		t.Error("new token must be valid after refresh")
	}
}
