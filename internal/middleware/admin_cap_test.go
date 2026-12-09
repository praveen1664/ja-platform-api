package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

func TestApplyAdminHeaders_CredentialCap(t *testing.T) {
	tests := []struct {
		name       string
		groups     []string
		cap        rbac.AdminCap
		adminMode  bool
		assumeRole string
		wantErr    bool
		wantTier   rbac.AdminTier
	}{
		// Uncapped interactive credentials keep today's behaviour exactly.
		{
			name:      "uncapped full admin may enter admin mode",
			groups:    []string{"role_ja_admin"},
			cap:       rbac.Uncapped(),
			adminMode: true,
			wantErr:   false,
			wantTier:  rbac.AdminTierFull,
		},
		{
			name:      "uncapped non-admin denied admin mode",
			groups:    []string{"role_alpha_developer"},
			cap:       rbac.Uncapped(),
			adminMode: true,
			wantErr:   true,
		},

		// A credential capped at none must not enter admin mode at all, even
		// while impersonating a genuine full admin. This is the leaked-key case.
		{
			name:      "cap none denies admin mode for a full admin",
			groups:    []string{"role_ja_admin"},
			cap:       rbac.CapAt(rbac.AdminTierNone),
			adminMode: true,
			wantErr:   true,
		},
		{
			name:       "cap none denies assume-role for a full admin",
			groups:     []string{"role_ja_admin"},
			cap:        rbac.CapAt(rbac.AdminTierNone),
			assumeRole: "role_ja_admin",
			wantErr:    true,
		},

		// A credential capped at read may enter admin mode, but only ever wields
		// read tier.
		{
			name:      "cap read allows admin mode at read tier",
			groups:    []string{"role_ja_admin"},
			cap:       rbac.CapAt(rbac.AdminTierRead),
			adminMode: true,
			wantErr:   false,
			wantTier:  rbac.AdminTierRead,
		},
		// Assume-role must be bounded by the CAPPED tier, not the raw group tier.
		// Without this, a capped key could assume role_ja_admin and recover
		// the full tier the cap was meant to remove.
		{
			name:       "cap read denies assuming a full-tier role",
			groups:     []string{"role_ja_admin"},
			cap:        rbac.CapAt(rbac.AdminTierRead),
			adminMode:  true,
			assumeRole: "role_ja_admin",
			wantErr:    true,
		},
		{
			name:       "cap read allows assuming a read-tier role",
			groups:     []string{"role_ja_admin", "role_ja_platform_devops"},
			cap:        rbac.CapAt(rbac.AdminTierRead),
			adminMode:  true,
			assumeRole: "role_ja_platform_devops",
			wantErr:    false,
			wantTier:   rbac.AdminTierRead,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody)
			if tt.adminMode {
				r.Header.Set("X-Admin-Mode", "true")
			}
			if tt.assumeRole != "" {
				r.Header.Set("X-Assume-Role", tt.assumeRole)
			}

			user := &User{Email: "u@test.com", Groups: tt.groups, AdminCap: tt.cap}
			err := applyAdminHeaders(r, user)

			if tt.wantErr {
				if err == nil {
					t.Fatal("applyAdminHeaders() = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("applyAdminHeaders() unexpected error: %v", err)
			}
			if got := user.MaxEffectiveAdminTier(); got != tt.wantTier {
				t.Errorf("MaxEffectiveAdminTier() = %v, want %v", got, tt.wantTier)
			}
		})
	}
}

// A capped credential must not use X-Assume-Role to pick up a role it does not
// hold. rbac.AdminTierOf returns None for every ordinary project role, so the
// admin-tier bound alone lets any project role through; combined with
// resolveRoles substituting the assumed role wholesale, a read-capped key could
// otherwise obtain that role's write/secrets access on its projects — exactly
// the privilege the cap exists to remove.
//
// Full-tier callers are exempt: they already hold every cross-project
// permission in admin mode, so assuming any role is genuinely a narrowing and
// the "inspect as role" capability is preserved.
func TestApplyAdminHeaders_AssumeRoleRequiresMembership(t *testing.T) {
	tests := []struct {
		name       string
		groups     []string
		cap        rbac.AdminCap
		assumeRole string
		wantErr    bool
	}{
		{
			name:       "read-capped cannot assume an unheld project role",
			groups:     []string{"role_ja_admin"},
			cap:        rbac.CapAt(rbac.AdminTierRead),
			assumeRole: "role_alpha_developer",
			wantErr:    true,
		},
		{
			name:       "read-capped may assume a project role it holds",
			groups:     []string{"role_ja_admin", "role_alpha_developer"},
			cap:        rbac.CapAt(rbac.AdminTierRead),
			assumeRole: "role_alpha_developer",
			wantErr:    false,
		},
		{
			name:       "uncapped full admin may still assume an unheld role",
			groups:     []string{"role_ja_admin"},
			cap:        rbac.Uncapped(),
			assumeRole: "role_alpha_developer",
			wantErr:    false,
		},
		{
			// A read-tier human admin has cross-project READ via admin mode, so
			// denying an unheld role costs them nothing and closes the same
			// write/secrets widening.
			name:       "uncapped read-tier admin cannot assume an unheld role",
			groups:     []string{"role_ja_platform_devops"},
			cap:        rbac.Uncapped(),
			assumeRole: "role_alpha_developer",
			wantErr:    true,
		},
		{
			name:       "uncapped read-tier admin may assume a role it holds",
			groups:     []string{"role_ja_platform_devops", "role_alpha_developer"},
			cap:        rbac.Uncapped(),
			assumeRole: "role_alpha_developer",
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody)
			r.Header.Set("X-Admin-Mode", "true")
			r.Header.Set("X-Assume-Role", tt.assumeRole)

			user := &User{Email: "u@test.com", Groups: tt.groups, AdminCap: tt.cap}
			err := applyAdminHeaders(r, user)

			if tt.wantErr && err == nil {
				t.Fatal("applyAdminHeaders() = nil, want error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("applyAdminHeaders() unexpected error: %v", err)
			}
		})
	}
}

// Regression: with no admin headers at all, a capped credential is still a valid
// non-admin request — the cap must not reject ordinary traffic.
func TestApplyAdminHeaders_CapWithoutAdminHeadersIsAllowed(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody)
	user := &User{
		Email:    "u@test.com",
		Groups:   []string{"role_ja_admin"},
		AdminCap: rbac.CapAt(rbac.AdminTierNone),
	}

	if err := applyAdminHeaders(r, user); err != nil {
		t.Fatalf("applyAdminHeaders() unexpected error: %v", err)
	}
	if user.AdminMode {
		t.Error("AdminMode must stay false when no header is sent")
	}
}
