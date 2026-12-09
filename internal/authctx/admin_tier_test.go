package authctx

import (
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

const (
	roleFullAdmin = "role_ja_admin"           // AdminTierFull
	rolePlatform  = "role_ja_platform_devops" // AdminTierRead
	roleDeveloper = "role_alpha_developer"        // not an admin role
)

func TestUser_EffectiveAdminTier(t *testing.T) {
	tests := []struct {
		name string
		user User
		role string
		want rbac.AdminTier
	}{
		// Admin mode off: no admin tier is ever wielded, whatever the role.
		{
			name: "admin mode off yields none even for full admin role",
			user: User{Groups: []string{roleFullAdmin}},
			role: roleFullAdmin,
			want: rbac.AdminTierNone,
		},
		// Interactive user credential (uncapped): tier comes from the role.
		{
			name: "uncapped full admin role wields full",
			user: User{Groups: []string{roleFullAdmin}, AdminMode: true},
			role: roleFullAdmin,
			want: rbac.AdminTierFull,
		},
		{
			name: "uncapped platform role wields read",
			user: User{Groups: []string{rolePlatform}, AdminMode: true},
			role: rolePlatform,
			want: rbac.AdminTierRead,
		},
		{
			name: "non-admin role wields none",
			user: User{Groups: []string{roleDeveloper}, AdminMode: true},
			role: roleDeveloper,
			want: rbac.AdminTierNone,
		},
		// Credential cap: the core protection. A bot key capped at read must not
		// wield full admin even while impersonating a real full admin.
		{
			name: "cap read clamps full admin role to read",
			user: User{Groups: []string{roleFullAdmin}, AdminMode: true, AdminCap: rbac.CapAt(rbac.AdminTierRead)},
			role: roleFullAdmin,
			want: rbac.AdminTierRead,
		},
		{
			name: "cap none blocks full admin role entirely",
			user: User{Groups: []string{roleFullAdmin}, AdminMode: true, AdminCap: rbac.CapAt(rbac.AdminTierNone)},
			role: roleFullAdmin,
			want: rbac.AdminTierNone,
		},
		// A cap never grants a tier the role itself does not confer.
		{
			name: "cap full does not grant admin to a non-admin role",
			user: User{Groups: []string{roleDeveloper}, AdminMode: true, AdminCap: rbac.CapAt(rbac.AdminTierFull)},
			role: roleDeveloper,
			want: rbac.AdminTierNone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.user.EffectiveAdminTier(tt.role); got != tt.want {
				t.Errorf("EffectiveAdminTier(%q) = %v, want %v", tt.role, got, tt.want)
			}
		})
	}
}

func TestUser_MaxEffectiveAdminTier(t *testing.T) {
	tests := []struct {
		name string
		user User
		want rbac.AdminTier
	}{
		// Capability is reported regardless of AdminMode — this drives /me and
		// bounds X-Assume-Role, both of which describe what the credential COULD
		// do, not what it is doing right now.
		{
			name: "full admin without admin mode still reports full capability",
			user: User{Groups: []string{roleFullAdmin}},
			want: rbac.AdminTierFull,
		},
		{
			name: "highest of several roles wins",
			user: User{Groups: []string{roleDeveloper, rolePlatform, roleFullAdmin}},
			want: rbac.AdminTierFull,
		},
		{
			name: "no admin roles reports none",
			user: User{Groups: []string{roleDeveloper}},
			want: rbac.AdminTierNone,
		},
		{
			name: "cap read lowers reported capability of a full admin",
			user: User{Groups: []string{roleFullAdmin}, AdminCap: rbac.CapAt(rbac.AdminTierRead)},
			want: rbac.AdminTierRead,
		},
		{
			name: "cap none reports no admin capability",
			user: User{Groups: []string{roleFullAdmin}, AdminCap: rbac.CapAt(rbac.AdminTierNone)},
			want: rbac.AdminTierNone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.user.MaxEffectiveAdminTier(); got != tt.want {
				t.Errorf("MaxEffectiveAdminTier() = %v, want %v", got, tt.want)
			}
		})
	}
}

// A nil user must be safe to interrogate — handlers receive *User and the
// authorization layer already tolerates nil.
func TestUser_AdminTier_NilReceiver(t *testing.T) {
	var u *User
	if got := u.EffectiveAdminTier(roleFullAdmin); got != rbac.AdminTierNone {
		t.Errorf("nil user EffectiveAdminTier() = %v, want none", got)
	}
	if got := u.MaxEffectiveAdminTier(); got != rbac.AdminTierNone {
		t.Errorf("nil user MaxEffectiveAdminTier() = %v, want none", got)
	}
}
