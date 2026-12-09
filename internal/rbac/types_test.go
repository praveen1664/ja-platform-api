package rbac

import (
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
)

func TestAccessLevel_Valid(t *testing.T) {
	tests := []struct {
		level AccessLevel
		want  bool
	}{
		{AccessLevelAdmin, true},
		{AccessLevelDevOps, true},
		{AccessLevelDeveloper, true},
		{AccessLevelIntern, true},
		{AccessLevel("unknown"), false},
		{AccessLevel(""), false},
		{AccessLevel("DEVOPS"), false},
	}
	for _, tt := range tests {
		t.Run(string(tt.level), func(t *testing.T) {
			if got := tt.level.Valid(); got != tt.want {
				t.Errorf("AccessLevel(%q).Valid() = %v, want %v", tt.level, got, tt.want)
			}
		})
	}
}

func TestPolicy_GetProjectAccess(t *testing.T) {
	proj := &domain.Project{ID: "alpha_lima", Name: "Alpha Lima", Group: "alpha"}

	policy := &Policy{
		Roles: map[string]*RolePolicy{
			"role_alpha_lima_devops": {
				RoleName: "role_alpha_lima_devops",
				Projects: []ProjectAccess{
					{Project: proj, AccessLevel: AccessLevelDevOps},
				},
			},
		},
	}

	// Additional projects for namespace and group match tests
	coreProj := &domain.Project{ID: "advancetechie2", Name: "Core", Group: "advancetechie2"}

	// Cross-project access with namespace scoping
	policyWithNamespaces := &Policy{
		Roles: map[string]*RolePolicy{
			"role_ja_devops": {
				RoleName: "role_ja_devops",
				Projects: []ProjectAccess{
					{Project: &domain.Project{ID: "ja", Name: "Ja", Group: "ja"}, AccessLevel: AccessLevelDevOps},
					{Project: coreProj, AccessLevel: AccessLevelDeveloper, Namespaces: []string{"advancetechie2-ansible", "advancetechie2-client-nodes"}},
				},
			},
			"role_advancetechie2_devops": {
				RoleName: "role_advancetechie2_devops",
				Projects: []ProjectAccess{
					{Project: coreProj, AccessLevel: AccessLevelDevOps, OwnProject: true}, // own project = all namespaces in group
				},
			},
		},
	}

	tests := []struct {
		name      string
		policy    *Policy
		role      string
		projectID string
		wantNil   bool
		wantLevel AccessLevel
	}{
		// Strategy 1: exact project ID match
		{"exact match", policy, "role_alpha_lima_devops", "alpha_lima", false, AccessLevelDevOps},
		{"unknown role", policy, "role_unknown", "alpha_lima", true, ""},
		{"unknown project", policy, "role_alpha_lima_devops", "advancetechie2", true, ""},
		{"nil policy", nil, "role_alpha_lima_devops", "alpha_lima", true, ""},

		// Strategy 2: namespace match (cross-project scoped)
		{"namespace match advancetechie2-ansible", policyWithNamespaces, "role_ja_devops", "advancetechie2_ansible", false, AccessLevelDeveloper},
		{"namespace match advancetechie2-client-nodes", policyWithNamespaces, "role_ja_devops", "advancetechie2_client_nodes", false, AccessLevelDeveloper},
		{"namespace no match advancetechie2-surge", policyWithNamespaces, "role_ja_devops", "advancetechie2_surge", true, ""},

		// Strategy 3: group match (own project, empty Namespaces = all in group)
		{"group match advancetechie2_ansible via own-project", policyWithNamespaces, "role_advancetechie2_devops", "advancetechie2_ansible", false, AccessLevelDevOps},
		{"group match advancetechie2_surge via own-project", policyWithNamespaces, "role_advancetechie2_devops", "advancetechie2_surge", false, AccessLevelDevOps},
		{"group match exact core", policyWithNamespaces, "role_advancetechie2_devops", "advancetechie2", false, AccessLevelDevOps},
		{"group no match alpha", policyWithNamespaces, "role_advancetechie2_devops", "alpha_lima", true, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.policy.GetProjectAccess(tt.role, tt.projectID)
			if tt.wantNil {
				if got != nil {
					t.Errorf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("expected non-nil ProjectAccess")
			}
			if got.AccessLevel != tt.wantLevel {
				t.Errorf("AccessLevel = %q, want %q", got.AccessLevel, tt.wantLevel)
			}
		})
	}
}
