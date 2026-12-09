package service

import (
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

// A service credential capped at read tier must be indistinguishable from a
// native read-tier (platform) admin, even while impersonating a FULL admin.
// This is the protection against a leaked bot key reaching full cross-project
// admin by naming an admin's email in X-On-Behalf-Of.
func TestAuthorizationService_AdminCapClampsImpersonatedFullAdmin(t *testing.T) {
	svc := NewAuthorizationService(testRBACService())

	// Same identity (a real full admin) under three different credentials.
	fullAdminUncapped := func() *authctx.User {
		return &authctx.User{Groups: []string{"role_ja_admin"}, AdminMode: true}
	}
	fullAdminCappedRead := func() *authctx.User {
		return &authctx.User{
			Groups:    []string{"role_ja_admin"},
			AdminMode: true,
			AdminCap:  rbac.CapAt(rbac.AdminTierRead),
		}
	}
	fullAdminCappedNone := func() *authctx.User {
		return &authctx.User{
			Groups:    []string{"role_ja_admin"},
			AdminMode: true,
			AdminCap:  rbac.CapAt(rbac.AdminTierNone),
		}
	}

	const (
		crossProject = "alpha-lima"
		prodCluster  = "apps-prod-1"
	)

	tests := []struct {
		name   string
		user   *authctx.User
		method string
		want   bool
	}{
		// Baseline: uncapped full admin has full cross-project power.
		{"uncapped writes cross-project", fullAdminUncapped(), "CanWriteToCluster", true},
		{"uncapped reads logs cross-project", fullAdminUncapped(), "CanReadLogs", true},
		{"uncapped reads secrets cross-project", fullAdminUncapped(), "CanReadSecrets", true},
		{"uncapped reads cross-project", fullAdminUncapped(), "CanReadFromCluster", true},

		// Capped at read: reads survive, every direct mutation and sensitive read
		// dies. Proposing a change is not a mutation — see CanWrite below.
		{"capped read still reads cross-project", fullAdminCappedRead(), "CanReadFromCluster", true},
		{"capped read cannot write cross-project", fullAdminCappedRead(), "CanWriteToCluster", false},
		{"capped read may still propose a PR cross-project", fullAdminCappedRead(), "CanWrite", true},
		{"capped read cannot read logs cross-project", fullAdminCappedRead(), "CanReadLogs", false},
		{"capped read cannot read secrets cross-project", fullAdminCappedRead(), "CanReadSecrets", false},
		{"capped read cannot access any secret cross-project", fullAdminCappedRead(), "CanAccessAnySecret", false},

		// Capped at none: no cross-project bypass at all, as if not an admin.
		{"capped none cannot read cross-project", fullAdminCappedNone(), "CanReadFromCluster", false},
		{"capped none cannot write cross-project", fullAdminCappedNone(), "CanWriteToCluster", false},
		{"capped none cannot propose a PR cross-project", fullAdminCappedNone(), "CanWrite", false},
		{"capped none cannot read secrets cross-project", fullAdminCappedNone(), "CanReadSecrets", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got bool
			switch tt.method {
			case "CanReadFromCluster":
				got = svc.CanReadFromCluster(tt.user, crossProject, prodCluster)
			case "CanWriteToCluster":
				got = svc.CanWriteToCluster(tt.user, crossProject, prodCluster)
			case "CanWrite":
				got = svc.CanWrite(tt.user, crossProject)
			case "CanReadLogs":
				got = svc.CanReadLogs(tt.user, crossProject, prodCluster)
			case "CanReadSecrets":
				got = svc.CanReadSecrets(tt.user, crossProject, prodCluster)
			case "CanAccessAnySecret":
				got = svc.CanAccessAnySecret(tt.user, crossProject)
			default:
				t.Fatalf("unknown method %q", tt.method)
			}
			if got != tt.want {
				t.Errorf("%s() = %v, want %v", tt.method, got, tt.want)
			}
		})
	}
}

// The cap must not disturb an ordinary interactive user: the zero-value cap is
// uncapped, so a full admin with no cap keeps full power (regression guard for
// the zero value being misread as "cap at none").
func TestAuthorizationService_ZeroValueCapIsUncapped(t *testing.T) {
	svc := NewAuthorizationService(testRBACService())

	user := &authctx.User{Groups: []string{"role_ja_admin"}, AdminMode: true}
	if user.AdminCap != (rbac.AdminCap{}) {
		t.Fatal("expected zero-value AdminCap on a plain user literal")
	}
	if !svc.CanWriteToCluster(user, "alpha-lima", "apps-prod-1") {
		t.Error("zero-value cap must leave a full admin unrestricted")
	}
}

// A cap can only lower privilege, never raise it: capping a non-admin at full
// must not turn them into an admin.
func TestAuthorizationService_CapCannotGrantAdmin(t *testing.T) {
	svc := NewAuthorizationService(testRBACService())

	user := &authctx.User{
		Groups:    []string{"role_alpha_developer"},
		AdminMode: true,
		AdminCap:  rbac.CapAt(rbac.AdminTierFull),
	}
	if svc.CanWriteToCluster(user, "ja-platform", "apps-prod-1") {
		t.Error("cap must not grant cross-project admin to a non-admin role")
	}
	if svc.CanWrite(user, "ja-platform") {
		t.Error("cap must not let a non-admin role propose cross-project changes")
	}
}

// CanWrite guards two operations that can only open a pull request: updating a
// project config and creating an ArgoCD project. Both still need human review to
// land, so read tier is enough to propose one. Direct mutations must not follow.
//
// This is the regression behind the 2026-07-30 report that JAS "can't create PRs
// anymore": a full admin acting through a read-capped service credential (the
// bots and the MCP server all share one) got 403 on a project config update,
// because CanWrite used to demand full tier.
func TestAuthorizationService_ReadTierMayProposeButNotMutate(t *testing.T) {
	svc := NewAuthorizationService(testRBACService())

	const crossProject = "alpha-lima"

	readTierAdmin := &authctx.User{
		Groups:    []string{"role_ja_platform_devops"}, // natively read tier
		AdminMode: true,
	}
	fullAdminCappedRead := &authctx.User{
		Groups:    []string{"role_ja_admin"}, // full tier, clamped by the credential
		AdminMode: true,
		AdminCap:  rbac.CapAt(rbac.AdminTierRead),
	}

	for _, u := range []struct {
		name string
		user *authctx.User
	}{
		{"native read-tier admin", readTierAdmin},
		{"full admin on a read-capped credential", fullAdminCappedRead},
	} {
		t.Run(u.name, func(t *testing.T) {
			if !svc.CanWrite(u.user, crossProject) {
				t.Error("CanWrite = false, want true: opening a PR needs review to land")
			}
			if svc.CanWriteToCluster(u.user, crossProject, "apps-prod-1") {
				t.Error("CanWriteToCluster = true, want false: that is a direct mutation")
			}
			if svc.CanAccessAnySecret(u.user, crossProject) {
				t.Error("CanAccessAnySecret = true, want false: secrets stay full-tier only")
			}
		})
	}

	// Admin mode is still the switch: without it, no cross-project reach at all.
	notInAdminMode := &authctx.User{Groups: []string{"role_ja_admin"}}
	if svc.CanWrite(notInAdminMode, crossProject) {
		t.Error("CanWrite = true outside admin mode, want false")
	}
}
