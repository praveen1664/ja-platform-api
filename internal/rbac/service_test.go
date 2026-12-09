package rbac

import (
	"errors"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
)

func TestBuildPolicy_SingleProject(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "alpha_lima",
			Name:  "Alpha Lima",
			Group: "alpha",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_alpha_lima_devops": map[string]interface{}{
						"infisical": map[string]interface{}{
							"role": "devops",
						},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.GetProjectAccess("role_alpha_lima_devops", "alpha_lima")
	if rp == nil {
		t.Fatal("expected non-nil ProjectAccess for role_alpha_lima_devops on alpha_lima")
	}
	if rp.AccessLevel != AccessLevelDevOps {
		t.Errorf("AccessLevel = %q, want %q", rp.AccessLevel, AccessLevelDevOps)
	}
	if !rp.Environments["dev"].Write {
		t.Error("devops should have write in dev")
	}
	if !rp.Environments["staging"].Write {
		t.Error("devops should have write in staging")
	}
	if !rp.Environments["prod"].Read {
		t.Error("devops should have read in prod")
	}
}

func TestBuildPolicy_UnknownRole_NoAccess(t *testing.T) {
	projects := []domain.Project{
		{
			ID: "alpha_lima",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_alpha_lima_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	if got := policy.GetProjectAccess("role_unknown", "alpha_lima"); got != nil {
		t.Errorf("unknown role should have no access, got %+v", got)
	}
}

func TestBuildPolicy_InvalidAccessLevel_Skipped(t *testing.T) {
	projects := []domain.Project{
		{
			ID: "test",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_test_badlevel": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "superuser"},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	if _, ok := policy.Roles["role_test_badlevel"]; ok {
		t.Error("role with invalid access level should be skipped")
	}
}

func TestBuildPolicy_ProjectWithoutRoles_Skipped(t *testing.T) {
	projects := []domain.Project{
		{ID: "empty", Data: map[string]interface{}{}},
	}

	policy := BuildPolicy(projects)

	if len(policy.Roles) != 0 {
		t.Errorf("expected 0 roles, got %d", len(policy.Roles))
	}
}

func TestBuildPolicy_CrossProjectAccess(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "ja",
			Name:  "Ja",
			Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
		{
			ID:    "advancetechie2_surge",
			Name:  "Core Surge",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_surge_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
				"github": map[string]interface{}{
					"custom_teams": []interface{}{
						map[string]interface{}{
							"name":        "role_ja_devops",
							"access":      "maintain",
							"secret_role": "developer",
						},
					},
					"repositories": []interface{}{
						map[string]interface{}{
							"name":       "surge-app",
							"namespaces": []interface{}{"advancetechie2-surge"},
						},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	// role_ja_devops should have devops on ja
	access := policy.GetProjectAccess("role_ja_devops", "ja")
	if access == nil || access.AccessLevel != AccessLevelDevOps {
		t.Errorf("expected devops on ja, got %v", access)
	}

	// role_ja_devops should have developer (cross-project) on advancetechie2_surge namespace
	cross := policy.GetProjectAccess("role_ja_devops", "advancetechie2_surge")
	if cross == nil {
		t.Fatal("expected cross-project access on advancetechie2_surge (via namespace)")
	}
	if cross.AccessLevel != AccessLevelDeveloper {
		t.Errorf("cross-project AccessLevel = %q, want %q", cross.AccessLevel, AccessLevelDeveloper)
	}
	if cross.Environments["dev"].Secrets {
		t.Error("developer should not have secrets access")
	}

	// Should NOT have access to other advancetechie2 namespaces
	if other := policy.GetProjectAccess("role_ja_devops", "advancetechie2_india"); other != nil {
		t.Error("should NOT have access to advancetechie2_india (not in allowed namespaces)")
	}
}

func TestNewRBACService(t *testing.T) {
	projects := []domain.Project{
		{
			ID: "test",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_test_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
	}

	svc := NewService(projects)

	if svc.GetProjectAccess("role_test_devops", "test") == nil {
		t.Error("expected access for role_test_devops on test")
	}
}

func TestRBACService_OnProjectCacheRefresh(t *testing.T) {
	svc := NewService(nil)

	if len(svc.GetPolicy().Roles) != 0 {
		t.Error("expected empty policy initially")
	}

	// Simulate cache refresh
	projects := []domain.Project{
		{
			ID: "new_project",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_new_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
	}
	svc.OnProjectCacheRefresh(projects)

	if svc.GetProjectAccess("role_new_devops", "new_project") == nil {
		t.Error("expected access after cache refresh")
	}
}

func TestRBACService_ConcurrentReadsDuringRefresh(t *testing.T) {
	// Initial data
	initialProjects := []domain.Project{
		{
			ID:    "alpha",
			Name:  "Alpha",
			Group: "alpha",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_alpha_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
	}

	svc := NewService(initialProjects)

	// New data for refresh
	refreshProjects := []domain.Project{
		{
			ID:    "beta",
			Name:  "Beta",
			Group: "beta",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_beta_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
	}

	const numReaders = 10
	const numIterations = 1000
	done := make(chan struct{})
	errs := make(chan error, numReaders)

	// Launch concurrent readers
	for range numReaders {
		go func() {
			for range numIterations {
				policy := svc.GetPolicy()
				if policy == nil {
					errs <- errors.New("GetPolicy() returned nil")
					return
				}
				// policy.Roles must not be nil
				if policy.Roles == nil {
					errs <- errors.New("policy.Roles is nil")
					return
				}
				// Access some data to exercise reads
				_ = svc.GetProjectAccess("role_alpha_devops", "alpha")
				_ = svc.GetProjectAccess("role_beta_devops", "beta")
				_ = svc.GetRolePolicy("role_alpha_devops")
			}
			errs <- nil
		}()
	}

	// Concurrently refresh the policy multiple times
	go func() {
		for j := range numIterations {
			if j%2 == 0 {
				svc.OnProjectCacheRefresh(refreshProjects)
			} else {
				svc.OnProjectCacheRefresh(initialProjects)
			}
		}
		close(done)
	}()

	// Wait for writer to finish
	<-done

	// Collect reader results
	for range numReaders {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent reader error: %v", err)
		}
	}
}

func TestBuildPolicy_OwnProjectSecretPaths(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "alpha_lima",
			Name:  "Alpha Lima",
			Group: "alpha",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_alpha_lima_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.Roles["role_alpha_lima_devops"]
	if rp == nil {
		t.Fatalf("no policy for role role_alpha_lima_devops")
	}
	if len(rp.Secrets) != 1 {
		t.Fatalf("expected 1 SecretProjectAccess, got %d", len(rp.Secrets))
	}
	sa := rp.Secrets[0]
	if sa.Project == nil || sa.Project.ID != "alpha_lima" {
		t.Error("secret access should reference the own project")
	}
	if len(sa.Paths) != 1 {
		t.Fatalf("expected 1 SecretPathAccess, got %d", len(sa.Paths))
	}
	pa := sa.Paths[0]
	if len(pa.Paths) != 2 || pa.Paths[0] != "/github/**" || pa.Paths[1] != "/apps/**" {
		t.Errorf("unexpected paths: %v", pa.Paths)
	}
	// devops should have read+write on all envs
	for _, env := range Environments {
		perms, ok := pa.Environments[env]
		if !ok {
			t.Errorf("missing env %s", env)
			continue
		}
		if !perms.Read || !perms.Write {
			t.Errorf("devops should have read+write on %s, got read=%v write=%v", env, perms.Read, perms.Write)
		}
	}
}

func TestBuildPolicy_CrossProjectSecretPaths_ProjectLevel(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "ja",
			Name:  "Ja",
			Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
		{
			ID:    "advancetechie2_surge",
			Name:  "Core Surge",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_surge_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
				"github": map[string]interface{}{
					"custom_teams": []interface{}{
						map[string]interface{}{
							"name":        "role_ja_devops",
							"access":      "maintain",
							"secret_role": "developer",
						},
					},
					"repositories": []interface{}{
						map[string]interface{}{
							"name":       "justadvancetechnology",
							"namespaces": []interface{}{"advancetechie1-yokai", "advancetechie1-yokai-demo"},
						},
						map[string]interface{}{
							"name":       "surge-api",
							"namespaces": []interface{}{"surge-api"},
						},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.Roles["role_ja_devops"]
	if rp == nil {
		t.Fatalf("no policy for role role_ja_devops")
	}

	// Should have: own project (ja) secret + cross-project (advancetechie2_surge) secret
	if len(rp.Secrets) != 2 {
		t.Fatalf("expected 2 SecretProjectAccess entries, got %d", len(rp.Secrets))
	}

	// Find the cross-project secret access
	var crossSecret *SecretProjectAccess
	for i := range rp.Secrets {
		if rp.Secrets[i].Project != nil && rp.Secrets[i].Project.ID == "advancetechie2_surge" {
			crossSecret = &rp.Secrets[i]
			break
		}
	}
	if crossSecret == nil {
		t.Fatal("expected cross-project secret access for advancetechie2_surge")
	}

	if len(crossSecret.Paths) != 1 {
		t.Fatalf("expected 1 SecretPathAccess, got %d", len(crossSecret.Paths))
	}
	pa := crossSecret.Paths[0]

	// Project-level custom_teams should generate paths for ALL repos
	expectedPaths := []string{
		"/github/workflows/justadvancetechnology/**",
		"/apps/advancetechie1-yokai/**",
		"/apps/advancetechie1-yokai-demo/**",
		"/github/workflows/surge-api/**",
		"/apps/surge-api/**",
	}
	if len(pa.Paths) != len(expectedPaths) {
		t.Fatalf("expected %d paths, got %d: %v", len(expectedPaths), len(pa.Paths), pa.Paths)
	}
	for i, exp := range expectedPaths {
		if pa.Paths[i] != exp {
			t.Errorf("path[%d] = %q, want %q", i, pa.Paths[i], exp)
		}
	}

	// developer secret_role: dev=read+write, staging=read, prod=none
	if perms := pa.Environments["dev"]; !perms.Read || !perms.Write {
		t.Errorf("developer should have read+write on dev, got %+v", perms)
	}
	if perms := pa.Environments["staging"]; !perms.Read || perms.Write {
		t.Errorf("developer should have read-only on staging, got %+v", perms)
	}
	if perms := pa.Environments["prod"]; perms.Read || perms.Write {
		t.Errorf("developer should have no access on prod, got %+v", perms)
	}
}

func TestBuildPolicy_CrossProjectSecretPaths_RepoLevel(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "ja",
			Name:  "Ja",
			Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
		{
			ID:    "advancetechie2_surge",
			Name:  "Core Surge",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_surge_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
				"github": map[string]interface{}{
					"repositories": []interface{}{
						map[string]interface{}{
							"name":       "justadvancetechnology",
							"namespaces": []interface{}{"advancetechie1-yokai"},
							"custom_teams": []interface{}{
								map[string]interface{}{
									"name":        "role_ja_devops",
									"secret_role": "devops",
								},
							},
						},
						map[string]interface{}{
							"name":       "surge-api",
							"namespaces": []interface{}{"surge-api"},
						},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.Roles["role_ja_devops"]
	if rp == nil {
		t.Fatalf("no policy for role role_ja_devops")
	}

	// Should have: own project (ja) secret + repo-level cross-project (advancetechie2_surge) secret
	if len(rp.Secrets) != 2 {
		t.Fatalf("expected 2 SecretProjectAccess entries, got %d", len(rp.Secrets))
	}

	var crossSecret *SecretProjectAccess
	for i := range rp.Secrets {
		if rp.Secrets[i].Project != nil && rp.Secrets[i].Project.ID == "advancetechie2_surge" {
			crossSecret = &rp.Secrets[i]
			break
		}
	}
	if crossSecret == nil {
		t.Fatal("expected cross-project secret access for advancetechie2_surge")
	}

	if len(crossSecret.Paths) != 1 {
		t.Fatalf("expected 1 SecretPathAccess, got %d", len(crossSecret.Paths))
	}
	pa := crossSecret.Paths[0]

	// Repo-level: only paths for the specific repo (justadvancetechnology), NOT surge-api
	expectedPaths := []string{
		"/github/workflows/justadvancetechnology/**",
		"/apps/advancetechie1-yokai/**",
	}
	if len(pa.Paths) != len(expectedPaths) {
		t.Fatalf("expected %d paths, got %d: %v", len(expectedPaths), len(pa.Paths), pa.Paths)
	}
	for i, exp := range expectedPaths {
		if pa.Paths[i] != exp {
			t.Errorf("path[%d] = %q, want %q", i, pa.Paths[i], exp)
		}
	}

	// devops secret_role: all envs read+write
	for _, env := range Environments {
		perms := pa.Environments[env]
		if !perms.Read || !perms.Write {
			t.Errorf("devops should have read+write on %s, got %+v", env, perms)
		}
	}
}

func TestBuildPolicy_CrossProjectNoSecretRole(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "ja",
			Name:  "Ja",
			Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
		{
			ID:    "advancetechie2_surge",
			Name:  "Core Surge",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_surge_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
				"github": map[string]interface{}{
					"custom_teams": []interface{}{
						map[string]interface{}{
							"name":   "role_ja_devops",
							"access": "maintain",
							// no secret_role
						},
					},
					"repositories": []interface{}{
						map[string]interface{}{
							"name":       "justadvancetechnology",
							"namespaces": []interface{}{"advancetechie1-yokai"},
						},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.Roles["role_ja_devops"]
	if rp == nil {
		t.Fatalf("no policy for role role_ja_devops")
	}

	// Only own project secret access, no cross-project (custom_teams has no secret_role)
	if len(rp.Secrets) != 1 {
		t.Fatalf("expected 1 SecretProjectAccess (own project only), got %d", len(rp.Secrets))
	}
	if rp.Secrets[0].Project == nil || rp.Secrets[0].Project.ID != "ja" {
		t.Error("only secret access should be for own project")
	}
}

func TestBuildPolicy_RepoWithoutNamespaces(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "ja",
			Name:  "Ja",
			Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
		{
			ID:    "advancetechie2_surge",
			Name:  "Core Surge",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_surge_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
				"github": map[string]interface{}{
					"custom_teams": []interface{}{
						map[string]interface{}{
							"name":        "role_ja_devops",
							"secret_role": "developer",
						},
					},
					"repositories": []interface{}{
						map[string]interface{}{
							"name": "infra-tools",
							// no namespaces
						},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.Roles["role_ja_devops"]
	if rp == nil {
		t.Fatalf("no policy for role role_ja_devops")
	}

	// Find cross-project secret access
	var crossSecret *SecretProjectAccess
	for i := range rp.Secrets {
		if rp.Secrets[i].Project != nil && rp.Secrets[i].Project.ID == "advancetechie2_surge" {
			crossSecret = &rp.Secrets[i]
			break
		}
	}
	if crossSecret == nil {
		t.Fatal("expected cross-project secret access for advancetechie2_surge")
	}

	pa := crossSecret.Paths[0]
	// Repo without namespaces: only /github/workflows/{repo}/**
	expectedPaths := []string{"/github/workflows/infra-tools/**"}
	if len(pa.Paths) != len(expectedPaths) {
		t.Fatalf("expected %d paths, got %d: %v", len(expectedPaths), len(pa.Paths), pa.Paths)
	}
	if pa.Paths[0] != expectedPaths[0] {
		t.Errorf("path[0] = %q, want %q", pa.Paths[0], expectedPaths[0])
	}
}

// MaxAdminTier replaces the removed HasAdminRole helper: "is an admin" is
// expressed as a tier above None, so callers are forced to think in tiers (and,
// via authctx.User, in credential caps) rather than a bare boolean.
func TestMaxAdminTier_AdminDetection(t *testing.T) {
	tests := []struct {
		name    string
		groups  []string
		isAdmin bool
	}{
		{"has admin", []string{"role_ja_platform_devops", "role_ja_devops"}, true},
		{"no admin", []string{"role_ja_devops", "role_alpha_devops"}, false},
		{"empty", nil, false},
		{"only admin", []string{"role_ja_platform_devops"}, true},
		{"ja_admin is admin", []string{"role_ja_admin"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MaxAdminTier(tt.groups) > AdminTierNone; got != tt.isAdmin {
				t.Errorf("MaxAdminTier(%v) > None = %v, want %v", tt.groups, got, tt.isAdmin)
			}
		})
	}
}

func TestGitHubAccessToJASLevel(t *testing.T) {
	tests := []struct {
		access string
		want   AccessLevel
	}{
		{"admin", AccessLevelDevOps},
		{"maintain", AccessLevelDeveloper},
		{"push", AccessLevelDeveloper},
		{"triage", AccessLevelIntern},
		{"pull", AccessLevelIntern},
		{"unknown", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.access, func(t *testing.T) {
			if got := GitHubAccessToJASLevel(tt.access); got != tt.want {
				t.Errorf("GitHubAccessToJASLevel(%q) = %q, want %q", tt.access, got, tt.want)
			}
		})
	}
}

func TestBuildPolicy_CrossProject_NoNamespaces_NoJASAccess(t *testing.T) {
	// When custom_teams has access: maintain but the project has no repos with namespaces,
	// the role should get NO JAS resource visibility (no way to scope).
	projects := []domain.Project{
		{
			ID:    "ja",
			Name:  "Ja",
			Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
				"github": map[string]interface{}{
					"custom_teams": []interface{}{
						map[string]interface{}{
							"name":   "role_ja_devops",
							"access": "maintain",
						},
					},
					// no repositories with namespaces
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	// role_ja_devops should have NO JAS access to advancetechie2 (no namespaces = no scoping possible)
	access := policy.GetProjectAccess("role_ja_devops", "advancetechie2")
	if access != nil {
		t.Error("expected NO JAS access to advancetechie2 — no namespaces defined")
	}
}

func TestBuildPolicy_CrossProject_WithNamespaces_JASAccess(t *testing.T) {
	// When custom_teams has access + repos have namespaces → scoped JAS access + no secrets
	projects := []domain.Project{
		{
			ID: "ja", Name: "Ja", Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
		{
			ID: "advancetechie2", Name: "Core", Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_devops": map[string]interface{}{"infisical": map[string]interface{}{"role": "devops"}},
				},
				"github": map[string]interface{}{
					"custom_teams": []interface{}{
						map[string]interface{}{"name": "role_ja_devops", "access": "maintain"},
					},
					"repositories": []interface{}{
						map[string]interface{}{"name": "ansible-deployments", "namespaces": []interface{}{"advancetechie2-ansible"}},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	// Scoped to advancetechie2-ansible namespace only
	access := policy.GetProjectAccess("role_ja_devops", "advancetechie2_ansible")
	if access == nil {
		t.Fatal("expected JAS access to advancetechie2_ansible namespace")
	}
	if access.AccessLevel != AccessLevelDeveloper {
		t.Errorf("AccessLevel = %q, want developer", access.AccessLevel)
	}

	// Should NOT match other advancetechie2 namespaces
	if other := policy.GetProjectAccess("role_ja_devops", "advancetechie2_surge"); other != nil {
		t.Error("should NOT have access to advancetechie2_surge")
	}

	// No secret access (no secret_role)
	rp := policy.Roles["role_ja_devops"]
	if rp == nil {
		t.Fatalf("no policy for role role_ja_devops")
	}
	for _, sa := range rp.Secrets {
		if sa.Project != nil && sa.Project.ID == "advancetechie2" {
			t.Error("should have no secret access on advancetechie2")
		}
	}
}

func TestBuildPolicy_OwnProjectRole_WithGitHubAccess(t *testing.T) {
	// When a role has explicit github.access, use that for JAS level
	// instead of falling back to infisical.role
	projects := []domain.Project{
		{
			ID:    "alpha_lima",
			Name:  "Alpha Lima",
			Group: "alpha",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_alpha_lima_devops": map[string]interface{}{
						"github": map[string]interface{}{
							"access": "maintain", // explicit: maps to developer
						},
						"infisical": map[string]interface{}{
							"role": "devops", // secret access stays devops
						},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	// JAS access should be developer (from github.access: maintain)
	access := policy.GetProjectAccess("role_alpha_lima_devops", "alpha_lima")
	if access == nil {
		t.Fatal("expected JAS access")
	}
	if access.AccessLevel != AccessLevelDeveloper {
		t.Errorf("JAS AccessLevel = %q, want %q (from github.access: maintain)", access.AccessLevel, AccessLevelDeveloper)
	}

	// Secret access should be devops (from infisical.role: devops)
	rp := policy.Roles["role_alpha_lima_devops"]
	if rp == nil {
		t.Fatalf("no policy for role role_alpha_lima_devops")
	}
	if len(rp.Secrets) == 0 {
		t.Fatal("expected secret access")
	}
	secretPerms := rp.Secrets[0].Paths[0].Environments["prod"]
	if !secretPerms.Write {
		t.Error("devops secret level should have write on prod")
	}
}

func TestBuildPolicy_RepoLevelAccessOnly_GrantsJASAccess(t *testing.T) {
	// Repo-level custom_teams with access but no secret_role
	// should still grant JAS resource visibility to the project
	projects := []domain.Project{
		{
			ID:    "ja",
			Name:  "Ja",
			Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
				"github": map[string]interface{}{
					"repositories": []interface{}{
						map[string]interface{}{
							"name":       "ansible-deployments",
							"namespaces": []interface{}{"advancetechie2-ansible"},
							"custom_teams": []interface{}{
								map[string]interface{}{
									"name":   "role_ja_devops",
									"access": "maintain",
									// no secret_role
								},
							},
						},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	// role_ja_devops should have JAS access via namespace advancetechie2-ansible (from repo-level access: maintain)
	access := policy.GetProjectAccess("role_ja_devops", "advancetechie2_ansible")
	if access == nil {
		t.Fatal("expected JAS access to advancetechie2_ansible namespace from repo-level access: maintain")
	}
	if access.AccessLevel != AccessLevelDeveloper {
		t.Errorf("AccessLevel = %q, want %q", access.AccessLevel, AccessLevelDeveloper)
	}

	// Should NOT have access to advancetechie2 directly or other namespaces
	if other := policy.GetProjectAccess("role_ja_devops", "advancetechie2"); other != nil {
		t.Error("should NOT have access to advancetechie2 project directly")
	}
}

func TestJASLevelFromRoleSuffix(t *testing.T) {
	tests := []struct {
		roleName string
		want     AccessLevel
	}{
		{"role_advancetechie2_devops", AccessLevelDevOps},
		{"role_advancetechie2_developer", AccessLevelDeveloper},
		{"role_advancetechie2_intern", AccessLevelIntern},
		{"role_advancetechie2_admin", AccessLevelAdmin},
		{"role_automation_leader", ""},
		{"norolewithoutunderscore", ""},
	}
	for _, tt := range tests {
		t.Run(tt.roleName, func(t *testing.T) {
			if got := JASLevelFromRoleSuffix(tt.roleName); got != tt.want {
				t.Errorf("JASLevelFromRoleSuffix(%q) = %q, want %q", tt.roleName, got, tt.want)
			}
		})
	}
}

// A role that has a recognized access level but no infisical.role should still
// get secret access, defaulted from its own access level. Developers get
// dev read+write, staging read-only, and NO prod access.
func TestBuildPolicy_OwnProjectRole_DefaultsSecretsFromLevel(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					// No infisical block at all.
					"role_advancetechie2_developer": map[string]interface{}{},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.Roles["role_advancetechie2_developer"]
	if rp == nil {
		t.Fatalf("no policy for role role_advancetechie2_developer")
	}
	if len(rp.Secrets) != 1 {
		t.Fatalf("expected 1 SecretProjectAccess (defaulted from role level), got %d", len(rp.Secrets))
	}
	perms := rp.Secrets[0].Paths[0].Environments
	if !perms["dev"].Read || !perms["dev"].Write {
		t.Errorf("developer should have read+write on dev secrets, got %+v", perms["dev"])
	}
	if !perms["staging"].Read || perms["staging"].Write {
		t.Errorf("developer should have read-only on staging secrets, got %+v", perms["staging"])
	}
	if perms["prod"].Read || perms["prod"].Write {
		t.Errorf("developer must NOT have any prod secret access, got %+v", perms["prod"])
	}
}

// An empty admin role block (roles.role_x_admin: {}) should produce a real
// admin role with full access to its own project, including prod secrets.
func TestBuildPolicy_OwnProjectRole_AdminSuffixEmptyBlock(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_admin": map[string]interface{}{},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	access := policy.GetProjectAccess("role_advancetechie2_admin", "advancetechie2")
	if access == nil {
		t.Fatal("expected role_advancetechie2_admin to have JAS access on advancetechie2")
	}
	if access.AccessLevel != AccessLevelAdmin {
		t.Errorf("AccessLevel = %q, want %q", access.AccessLevel, AccessLevelAdmin)
	}
	if !access.Environments["prod"].Secrets {
		t.Error("admin should have prod secrets access on JAS resources")
	}

	rp := policy.Roles["role_advancetechie2_admin"]
	if rp == nil {
		t.Fatalf("no policy for role role_advancetechie2_admin")
	}
	if len(rp.Secrets) != 1 {
		t.Fatalf("expected 1 SecretProjectAccess for admin, got %d", len(rp.Secrets))
	}
	prod := rp.Secrets[0].Paths[0].Environments["prod"]
	if !prod.Read || !prod.Write {
		t.Errorf("admin should have read+write on prod secrets, got %+v", prod)
	}
}

// An explicit infisical.role always wins over the defaulted level.
func TestBuildPolicy_OwnProjectRole_ExplicitInfisicalOverridesLevel(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					// JAS level is developer (suffix), but secrets explicitly devops.
					"role_advancetechie2_developer": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.Roles["role_advancetechie2_developer"]
	if rp == nil {
		t.Fatalf("no policy for role role_advancetechie2_developer")
	}
	if len(rp.Secrets) != 1 {
		t.Fatalf("expected secret access for role_advancetechie2_developer")
	}
	prod := rp.Secrets[0].Paths[0].Environments["prod"]
	if !prod.Read || !prod.Write {
		t.Errorf("explicit infisical.role=devops should grant prod read+write, got %+v", prod)
	}
}

// An explicit but unrecognized infisical.role (e.g. "none") is an opt-out:
// the role keeps its JAS access but gets NO secret access.
func TestBuildPolicy_OwnProjectRole_ExplicitSecretOptOut(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_developer": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "none"},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.Roles["role_advancetechie2_developer"]
	if rp == nil {
		t.Fatalf("no policy for role role_advancetechie2_developer")
	}
	if len(rp.Secrets) != 0 {
		t.Errorf("explicit infisical.role=none should grant NO secret access, got %d entries", len(rp.Secrets))
	}
}

// A github.access override must NOT escalate secret access: a role whose JAS
// level comes only from github.access (unknown name suffix) and has no
// infisical.role gets JAS visibility but NO secrets. Guards against defaulting
// secrets from the github-mapped level.
func TestBuildPolicy_OwnProjectRole_GitHubAccessNoInfisical_NoSecretEscalation(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					// Unknown suffix ("botaccount"), JAS level from github.access only.
					"role_advancetechie2_botaccount": map[string]interface{}{
						"github": map[string]interface{}{"access": "admin"},
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	access := policy.GetProjectAccess("role_advancetechie2_botaccount", "advancetechie2")
	if access == nil {
		t.Fatal("expected JAS access from github.access: admin")
	}
	if access.AccessLevel != AccessLevelDevOps {
		t.Errorf("JAS AccessLevel = %q, want %q (github admin maps to devops)", access.AccessLevel, AccessLevelDevOps)
	}
	rp := policy.Roles["role_advancetechie2_botaccount"]
	if rp == nil {
		t.Fatalf("no policy for role role_advancetechie2_botaccount")
	}
	if len(rp.Secrets) != 0 {
		t.Errorf("github.access-only role must NOT get defaulted secret access, got %d entries", len(rp.Secrets))
	}
}

// When both a github.access override and a known suffix are present (and no
// infisical.role), secrets follow the SUFFIX, not the elevated github level.
func TestBuildPolicy_OwnProjectRole_SecretsFollowSuffixNotGitHub(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_developer": map[string]interface{}{
						"github": map[string]interface{}{"access": "admin"}, // JAS: devops
						// no infisical.role → secrets default from suffix: developer
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	access := policy.GetProjectAccess("role_advancetechie2_developer", "advancetechie2")
	if access == nil || access.AccessLevel != AccessLevelDevOps {
		t.Fatalf("expected devops JAS access from github override, got %v", access)
	}
	rp := policy.Roles["role_advancetechie2_developer"]
	if rp == nil {
		t.Fatalf("no policy for role role_advancetechie2_developer")
	}
	if len(rp.Secrets) != 1 {
		t.Fatalf("expected 1 SecretProjectAccess, got %d", len(rp.Secrets))
	}
	prod := rp.Secrets[0].Paths[0].Environments["prod"]
	if prod.Read || prod.Write {
		t.Errorf("secrets should follow developer suffix (no prod), not github devops, got prod=%+v", prod)
	}
	if !rp.Secrets[0].Paths[0].Environments["dev"].Write {
		t.Error("developer-suffix secrets should have dev write")
	}
}

// A mistyped infisical.role (not the "none" opt-out) grants no secret access.
func TestBuildPolicy_OwnProjectRole_TypoSecretRole_NoSecrets(t *testing.T) {
	projects := []domain.Project{
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_advancetechie2_developer": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "develper"}, // typo
					},
				},
			},
		},
	}

	policy := BuildPolicy(projects)

	rp := policy.Roles["role_advancetechie2_developer"]
	if rp == nil {
		t.Fatalf("no policy for role role_advancetechie2_developer")
	}
	if len(rp.Secrets) != 0 {
		t.Errorf("typo'd infisical.role should grant NO secret access, got %d entries", len(rp.Secrets))
	}
}

func TestAdminTierOf(t *testing.T) {
	tests := []struct {
		role string
		want AdminTier
	}{
		{"role_ja_platform_devops", AdminTierRead},
		{"role_ja_admin", AdminTierFull},
		{"role_ja_devops", AdminTierNone},
		{"role_alpha_devops", AdminTierNone},
		{"", AdminTierNone},
	}
	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			if got := AdminTierOf(tt.role); got != tt.want {
				t.Errorf("AdminTierOf(%q) = %v, want %v", tt.role, got, tt.want)
			}
		})
	}
}

func TestMaxAdminTier(t *testing.T) {
	tests := []struct {
		name  string
		roles []string
		want  AdminTier
	}{
		{"none", []string{"role_ja_devops", "role_alpha_devops"}, AdminTierNone},
		{"read only", []string{"role_ja_platform_devops"}, AdminTierRead},
		{"full only", []string{"role_ja_admin"}, AdminTierFull},
		{"full wins over read", []string{"role_ja_platform_devops", "role_ja_admin"}, AdminTierFull},
		{"empty", nil, AdminTierNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MaxAdminTier(tt.roles); got != tt.want {
				t.Errorf("MaxAdminTier(%v) = %v, want %v", tt.roles, got, tt.want)
			}
		})
	}
}

func TestAdminTierString(t *testing.T) {
	tests := []struct {
		tier AdminTier
		want string
	}{
		{AdminTierNone, "none"},
		{AdminTierRead, "read"},
		{AdminTierFull, "full"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.tier.String(); got != tt.want {
				t.Errorf("AdminTier.String() = %q, want %q", got, tt.want)
			}
		})
	}
}
