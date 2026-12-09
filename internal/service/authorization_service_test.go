package service

import (
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

// testRBACService creates an RBACService with test project data for authorization tests.
func testRBACService() *rbac.Service {
	projects := []domain.Project{
		{
			ID:    "ja_platform",
			Name:  "Ja Platform",
			Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_platform_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "admin"},
					},
					"role_ja_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
					"role_ja_developer": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "developer"},
					},
					"role_ja_intern": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "intern"},
					},
				},
			},
		},
		{
			ID:    "alpha_lima",
			Name:  "Alpha Lima",
			Group: "alpha",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_alpha_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
					"role_alpha_developer": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "developer"},
					},
				},
			},
		},
	}
	return rbac.NewService(projects)
}

func TestAuthorizationService_CanReadFromCluster(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		cluster   string
		want      bool
	}{
		{
			name:      "devops on own project can read dev",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      true,
		},
		{
			name:      "devops on own project can read staging",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-staging-1",
			want:      true,
		},
		{
			name:      "devops on own project can read prod",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-prod-1",
			want:      true,
		},
		{
			name:      "developer can read dev",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      true,
		},
		{
			name:      "developer can read staging",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			cluster:   "apps-staging-1",
			want:      true,
		},
		{
			name:      "developer cannot read prod",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			cluster:   "apps-prod-1",
			want:      false,
		},
		{
			name:      "intern can read dev",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      true,
		},
		{
			name:      "intern cannot read staging",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			cluster:   "apps-staging-1",
			want:      false,
		},
		{
			name:      "unknown role denied",
			user:      &authctx.User{Groups: []string{"role_unknown_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      false,
		},
		{
			name:      "wrong project denied",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "alpha-lima",
			cluster:   "apps-dev-1",
			want:      false,
		},
		{
			name:      "nil user denied",
			user:      nil,
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      false,
		},
		{
			name:      "dash-to-underscore normalization works",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform", // dashes normalized to underscores
			cluster:   "apps-dev-1",
			want:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanReadFromCluster(tt.user, tt.projectID, tt.cluster)
			if got != tt.want {
				t.Errorf("CanReadFromCluster() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_AdminMode(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		cluster   string
		method    string
		want      bool
	}{
		{
			name:      "admin with AdminMode=true gets full access",
			user:      &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true},
			projectID: "alpha-lima",
			cluster:   "apps-prod-1",
			method:    "CanReadFromCluster",
			want:      true,
		},
		{
			name:      "admin with AdminMode=true can write to prod",
			user:      &authctx.User{Groups: []string{"role_ja_admin"}, AdminMode: true},
			projectID: "alpha-lima",
			cluster:   "apps-prod-1",
			method:    "CanWriteToCluster",
			want:      true,
		},
		{
			name:      "admin WITHOUT AdminMode scoped to own project only",
			user:      &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: false},
			projectID: "alpha-lima",
			cluster:   "apps-dev-1",
			method:    "CanReadFromCluster",
			want:      false,
		},
		{
			name:      "admin WITHOUT AdminMode can read own project",
			user:      &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: false},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			method:    "CanReadFromCluster",
			want:      true,
		},
		// read-tier (platform_devops) in admin mode: cross-project READS allowed.
		{"read-tier admin reads cross-project cluster", &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanReadFromCluster", true},
		{"read-tier admin reads cross-project project", &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanReadProject", true},
		{"read-tier admin reads any project in group", &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanReadAnyProjectInGroup", true},
		// read-tier in admin mode: direct write/logs/secrets DENIED cross-project
		// (fall through to scoped). CanWrite is the exception — it only opens a PR,
		// which still needs review, so read tier may propose one.
		{"read-tier admin cannot write cross-project", &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanWriteToCluster", false},
		{"read-tier admin may propose a PR cross-project", &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanWrite", true},
		{"read-tier admin cannot read logs cross-project", &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanReadLogs", false},
		{"read-tier admin cannot read secrets cross-project", &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanReadSecrets", false},
		{"read-tier admin cannot access any secret cross-project", &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanAccessAnySecret", false},
		// full-tier (ja_admin) in admin mode: everything allowed cross-project.
		{"full-tier admin writes cross-project", &authctx.User{Groups: []string{"role_ja_admin"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanWriteToCluster", true},
		{"full-tier admin reads logs cross-project", &authctx.User{Groups: []string{"role_ja_admin"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanReadLogs", true},
		{"full-tier admin reads secrets cross-project", &authctx.User{Groups: []string{"role_ja_admin"}, AdminMode: true}, "alpha-lima", "apps-prod-1", "CanReadSecrets", true},
		// regression: no admin mode → no cross-project bypass at either tier.
		{"read-tier admin without admin mode no bypass", &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: false}, "alpha-lima", "apps-dev-1", "CanReadFromCluster", false},
		{"full-tier admin without admin mode no bypass", &authctx.User{Groups: []string{"role_ja_admin"}, AdminMode: false}, "alpha-lima", "apps-dev-1", "CanReadFromCluster", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got bool
			switch tt.method {
			case "CanReadFromCluster":
				got = svc.CanReadFromCluster(tt.user, tt.projectID, tt.cluster)
			case "CanWriteToCluster":
				got = svc.CanWriteToCluster(tt.user, tt.projectID, tt.cluster)
			case "CanReadProject":
				got = svc.CanReadProject(tt.user, tt.projectID)
			case "CanWrite":
				got = svc.CanWrite(tt.user, tt.projectID)
			case "CanReadLogs":
				got = svc.CanReadLogs(tt.user, tt.projectID, tt.cluster)
			case "CanReadSecrets":
				got = svc.CanReadSecrets(tt.user, tt.projectID, tt.cluster)
			case "CanReadAnyProjectInGroup":
				got = svc.CanReadAnyProjectInGroup(tt.user, "alpha")
			case "CanAccessAnySecret":
				got = svc.CanAccessAnySecret(tt.user, tt.projectID)
			default:
				t.Fatalf("unknown method %q", tt.method)
			}
			if got != tt.want {
				t.Errorf("%s() = %v, want %v", tt.method, got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_AssumeRole(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	// User normally has ja_devops, but assumes alpha_devops
	user := &authctx.User{
		Groups:     []string{"role_ja_devops"},
		AssumeRole: "role_alpha_devops",
		AdminMode:  true, // assume-role requires admin, but AdminMode here is for the check
	}

	// Should NOT have access to ja-platform via assumed role
	if svc.CanReadFromCluster(user, "ja-platform", "apps-dev-1") {
		t.Error("AssumeRole should replace user's own roles — ja access should be denied")
	}

	// Should have access to alpha-lima via assumed role
	if !svc.CanReadFromCluster(user, "alpha-lima", "apps-dev-1") {
		t.Error("AssumeRole should grant alpha-lima access via role_alpha_devops")
	}
}

func TestAuthorizationService_CanWrite(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		want      bool
	}{
		{
			name:      "devops can write (dev env has write=true)",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			want:      true,
		},
		{
			name:      "developer can write (dev env has write=true)",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			want:      true,
		},
		{
			name:      "intern cannot write (no env has write=true)",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			want:      false,
		},
		{
			name:      "nil user denied",
			user:      nil,
			projectID: "ja-platform",
			want:      false,
		},
		{
			name:      "admin with AdminMode can write anything",
			user:      &authctx.User{Groups: []string{"role_ja_admin"}, AdminMode: true},
			projectID: "alpha-lima",
			want:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanWrite(tt.user, tt.projectID)
			if got != tt.want {
				t.Errorf("CanWrite() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_CanReadProject(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		want      bool
	}{
		{
			name:      "devops can read project",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			want:      true,
		},
		{
			name:      "developer can read project",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			want:      true,
		},
		{
			name:      "intern can read project (dev has read=true)",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			want:      true,
		},
		{
			name:      "unknown role cannot read project",
			user:      &authctx.User{Groups: []string{"role_unknown_devops"}},
			projectID: "ja-platform",
			want:      false,
		},
		{
			name:      "nil user denied",
			user:      nil,
			projectID: "ja-platform",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanReadProject(tt.user, tt.projectID)
			if got != tt.want {
				t.Errorf("CanReadProject() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_CanReadLogs(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		cluster   string
		want      bool
	}{
		{
			name:      "devops can read logs on prod",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-prod-1",
			want:      true,
		},
		{
			name:      "developer can read logs on dev",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      true,
		},
		{
			name:      "developer can read logs on staging",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			cluster:   "apps-staging-1",
			want:      true,
		},
		{
			name:      "developer cannot read logs on prod",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			cluster:   "apps-prod-1",
			want:      false,
		},
		{
			name:      "intern cannot read logs on dev",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      false,
		},
		{
			name:      "nil user denied",
			user:      nil,
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanReadLogs(tt.user, tt.projectID, tt.cluster)
			if got != tt.want {
				t.Errorf("CanReadLogs() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_CanReadSecrets(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		cluster   string
		want      bool
	}{
		{
			name:      "devops can read secrets on dev",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      true,
		},
		{
			name:      "devops can read secrets on staging",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-staging-1",
			want:      true,
		},
		{
			name:      "devops can read secrets on prod",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-prod-1",
			want:      true,
		},
		{
			name:      "developer cannot read secrets",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      false,
		},
		{
			name:      "intern cannot read secrets",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      false,
		},
		{
			name:      "nil user denied",
			user:      nil,
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanReadSecrets(tt.user, tt.projectID, tt.cluster)
			if got != tt.want {
				t.Errorf("CanReadSecrets() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_CanReadAnyProjectInGroup(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name  string
		user  *authctx.User
		group string
		want  bool
	}{
		{
			name:  "ja devops can read ja group",
			user:  &authctx.User{Groups: []string{"role_ja_devops"}},
			group: "ja",
			want:  true,
		},
		{
			name:  "ja devops cannot read alpha group",
			user:  &authctx.User{Groups: []string{"role_ja_devops"}},
			group: "alpha",
			want:  false,
		},
		{
			name:  "alpha devops can read alpha group",
			user:  &authctx.User{Groups: []string{"role_alpha_devops"}},
			group: "alpha",
			want:  true,
		},
		{
			name:  "admin with AdminMode can read any group",
			user:  &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true},
			group: "alpha",
			want:  true,
		},
		{
			name:  "nil user denied",
			user:  nil,
			group: "ja",
			want:  false,
		},
		{
			name:  "empty group denied",
			user:  &authctx.User{Groups: []string{"role_ja_devops"}},
			group: "",
			want:  false,
		},
		{
			name:  "unknown group denied",
			user:  &authctx.User{Groups: []string{"role_ja_devops"}},
			group: "nonexistent",
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanReadAnyProjectInGroup(tt.user, tt.group)
			if got != tt.want {
				t.Errorf("CanReadAnyProjectInGroup() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_NilUser(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	if svc.CanWrite(nil, "ja-platform") {
		t.Error("CanWrite(nil) should return false")
	}
	if svc.CanWriteToCluster(nil, "ja-platform", "apps-dev-1") {
		t.Error("CanWriteToCluster(nil) should return false")
	}
	if svc.CanReadFromCluster(nil, "ja-platform", "apps-dev-1") {
		t.Error("CanReadFromCluster(nil) should return false")
	}
	if svc.CanReadSecrets(nil, "ja-platform", "apps-dev-1") {
		t.Error("CanReadSecrets(nil) should return false")
	}
	if svc.CanReadLogs(nil, "ja-platform", "apps-dev-1") {
		t.Error("CanReadLogs(nil) should return false")
	}
	if svc.CanReadProject(nil, "ja-platform") {
		t.Error("CanReadProject(nil) should return false")
	}
	if svc.CanAccessSecret(nil, "ja-platform", "/apps/foo", "dev", false) {
		t.Error("CanAccessSecret(nil) should return false")
	}
}

func TestAuthorizationService_CanAccessSecret_OwnProject(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		path      string
		env       string
		write     bool
		want      bool
	}{
		{
			name:      "devops can read /apps/foo in own project dev",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			path:      "/apps/foo/db_password",
			env:       "dev",
			write:     false,
			want:      true,
		},
		{
			name:      "devops can write /apps/foo in own project prod",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			path:      "/apps/foo/db_password",
			env:       "prod",
			write:     true,
			want:      true,
		},
		{
			name:      "devops can read /github/workflows path",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			path:      "/github/workflows/repo/secret",
			env:       "dev",
			write:     false,
			want:      true,
		},
		{
			name:      "developer can read on staging",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			path:      "/apps/foo/key",
			env:       "staging",
			write:     false,
			want:      true,
		},
		{
			name:      "developer cannot write on staging",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			path:      "/apps/foo/key",
			env:       "staging",
			write:     true,
			want:      false,
		},
		{
			name:      "developer can write on dev",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			path:      "/apps/foo/key",
			env:       "dev",
			write:     true,
			want:      true,
		},
		{
			name:      "intern can read /apps on dev",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			path:      "/apps/foo/key",
			env:       "dev",
			write:     false,
			want:      true,
		},
		{
			name:      "intern cannot write on dev",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			path:      "/apps/foo/key",
			env:       "dev",
			write:     true,
			want:      false,
		},
		{
			name:      "intern cannot read on staging",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			path:      "/apps/foo/key",
			env:       "staging",
			write:     false,
			want:      false,
		},
		{
			name:      "wrong project denied",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "alpha-lima",
			path:      "/apps/foo/key",
			env:       "dev",
			write:     false,
			want:      false,
		},
		{
			name:      "nil user denied",
			user:      nil,
			projectID: "ja-platform",
			path:      "/apps/foo/key",
			env:       "dev",
			write:     false,
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanAccessSecret(tt.user, tt.projectID, tt.path, tt.env, tt.write)
			if got != tt.want {
				t.Errorf("CanAccessSecret() = %v, want %v", got, tt.want)
			}
		})
	}
}

// testRBACServiceWithCrossProject creates an RBAC service with cross-project secret access.
func testRBACServiceWithCrossProject() *rbac.Service {
	projects := []domain.Project{
		{
			ID:    "ja_platform",
			Name:  "Ja Platform",
			Group: "ja",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					"role_ja_platform_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "admin"},
					},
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
					},
				},
			},
		},
	}
	return rbac.NewService(projects)
}

func TestAuthorizationService_CanAccessSecret_CrossProject_Allowed(t *testing.T) {
	rbacSvc := testRBACServiceWithCrossProject()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		path      string
		env       string
		write     bool
		want      bool
	}{
		{
			name:      "cross-project: can read workflow path",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "advancetechie2_surge",
			path:      "/github/workflows/justadvancetechnology/secret",
			env:       "dev",
			write:     false,
			want:      true,
		},
		{
			name:      "cross-project: can read namespace path",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "advancetechie2_surge",
			path:      "/apps/advancetechie1-yokai/db_password",
			env:       "dev",
			write:     false,
			want:      true,
		},
		{
			name:      "cross-project: developer can write on dev",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "advancetechie2_surge",
			path:      "/apps/advancetechie1-yokai/key",
			env:       "dev",
			write:     true,
			want:      true,
		},
		{
			name:      "cross-project: developer can read on staging",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "advancetechie2_surge",
			path:      "/apps/advancetechie1-yokai-demo/key",
			env:       "staging",
			write:     false,
			want:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanAccessSecret(tt.user, tt.projectID, tt.path, tt.env, tt.write)
			if got != tt.want {
				t.Errorf("CanAccessSecret() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_CanAccessSecret_CrossProject_Denied(t *testing.T) {
	rbacSvc := testRBACServiceWithCrossProject()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		path      string
		env       string
		write     bool
		want      bool
	}{
		{
			name:      "cross-project: cannot access path outside scope",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "advancetechie2_surge",
			path:      "/apps/surge-api/key", // not in granted namespaces
			env:       "dev",
			write:     false,
			want:      false,
		},
		{
			name:      "cross-project: developer cannot write on staging",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "advancetechie2_surge",
			path:      "/apps/advancetechie1-yokai/key",
			env:       "staging",
			write:     true,
			want:      false,
		},
		{
			name:      "cross-project: developer cannot write on prod",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "advancetechie2_surge",
			path:      "/apps/advancetechie1-yokai/key",
			env:       "prod",
			write:     true,
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanAccessSecret(tt.user, tt.projectID, tt.path, tt.env, tt.write)
			if got != tt.want {
				t.Errorf("CanAccessSecret() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_CanAccessSecret_WriteVsRead(t *testing.T) {
	rbacSvc := testRBACServiceWithCrossProject()
	svc := NewAuthorizationService(rbacSvc)

	user := &authctx.User{Groups: []string{"role_ja_devops"}}

	// Cross-project: developer secret_role
	// dev: read+write, staging: read-only, prod: none

	if !svc.CanAccessSecret(user, "advancetechie2_surge", "/apps/advancetechie1-yokai/key", "staging", false) {
		t.Error("developer should be able to read on staging")
	}
	if svc.CanAccessSecret(user, "advancetechie2_surge", "/apps/advancetechie1-yokai/key", "staging", true) {
		t.Error("developer should NOT be able to write on staging")
	}
	if svc.CanAccessSecret(user, "advancetechie2_surge", "/apps/advancetechie1-yokai/key", "prod", false) {
		t.Error("developer should NOT be able to read on prod")
	}
	if svc.CanAccessSecret(user, "advancetechie2_surge", "/apps/advancetechie1-yokai/key", "prod", true) {
		t.Error("developer should NOT be able to write on prod")
	}
}

func TestAuthorizationService_CanAccessSecret_AdminMode(t *testing.T) {
	rbacSvc := testRBACServiceWithCrossProject()
	svc := NewAuthorizationService(rbacSvc)

	admin := &authctx.User{
		Groups:    []string{"role_ja_admin"},
		AdminMode: true,
	}

	// Admin should bypass all checks
	if !svc.CanAccessSecret(admin, "advancetechie2_surge", "/any/path/at/all", "prod", true) {
		t.Error("admin with AdminMode should have full secret access")
	}

	// read-tier admin (platform_devops) must NOT get cross-project secret access.
	readTier := &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true}
	if svc.CanAccessSecret(readTier, "alpha_lima", "/any/path", "prod", false) {
		t.Error("read-tier admin must not have cross-project secret access")
	}
}

func TestAuthorizationService_CanAccessSecret_InternScoped(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	intern := &authctx.User{Groups: []string{"role_ja_intern"}}

	// Intern only has dev read on /apps/** (per defaults.go AccessLevelIntern).
	if !svc.CanAccessSecret(intern, "ja-platform", "/apps/foo/key", "dev", false) {
		t.Error("intern should have read access on dev /apps/**")
	}
	if svc.CanAccessSecret(intern, "ja-platform", "/apps/foo/key", "dev", true) {
		t.Error("intern should not have write access on dev")
	}
	for _, env := range []string{"staging", "prod"} {
		if svc.CanAccessSecret(intern, "ja-platform", "/apps/foo/key", env, false) {
			t.Errorf("intern should not have read access on %s", env)
		}
		if svc.CanAccessSecret(intern, "ja-platform", "/apps/foo/key", env, true) {
			t.Errorf("intern should not have write access on %s", env)
		}
	}
}

func TestAuthorizationService_CanWriteToCluster(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		cluster   string
		want      bool
	}{
		{
			name:      "devops can write to dev",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      true,
		},
		{
			name:      "devops can write to staging",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-staging-1",
			want:      true,
		},
		{
			name:      "devops can write to prod",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			cluster:   "apps-prod-1",
			want:      true,
		},
		{
			name:      "developer can write to dev",
			user:      &authctx.User{Groups: []string{"role_ja_developer"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      true,
		},
		{
			name:      "intern cannot write to dev",
			user:      &authctx.User{Groups: []string{"role_ja_intern"}},
			projectID: "ja-platform",
			cluster:   "apps-dev-1",
			want:      false,
		},
		{
			name:      "wrong project denied",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "alpha-lima",
			cluster:   "apps-dev-1",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanWriteToCluster(tt.user, tt.projectID, tt.cluster)
			if got != tt.want {
				t.Errorf("CanWriteToCluster() = %v, want %v", got, tt.want)
			}
		})
	}
}

// testRBACServiceWithSlugAlias builds a fixture where a project's
// infisical.slug diverges from its filename-derived ID (mirrors the real
// advancetechie1 / advancetechie2 / bravo-kilo / tfh-backup divergence).
func testRBACServiceWithSlugAlias() *rbac.Service {
	projects := []domain.Project{
		{
			ID:    "advancetechie1", // filename-derived
			Name:  "Advancetechie1",
			Group: "advancetechie1",
			Data: map[string]interface{}{
				"infisical": map[string]interface{}{
					"name": "Advancetechie1",
					"slug": "advancetechie1-1", // diverges from ID
				},
				"roles": map[string]interface{}{
					"role_advancetechie1_devops": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "devops"},
					},
					"role_advancetechie1_developer": map[string]interface{}{
						"infisical": map[string]interface{}{"role": "developer"},
					},
				},
			},
		},
	}
	return rbac.NewService(projects)
}

func TestAuthorizationService_CanAccessSecret_InfisicalSlugAlias(t *testing.T) {
	rbacSvc := testRBACServiceWithSlugAlias()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		path      string
		env       string
		write     bool
		want      bool
	}{
		{
			name:      "devops accesses by Infisical slug advancetechie1-1",
			user:      &authctx.User{Groups: []string{"role_advancetechie1_devops"}},
			projectID: "advancetechie1-1", // Infisical slug, not filename ID
			path:      "/apps/foo/db_password",
			env:       "dev",
			write:     false,
			want:      true,
		},
		{
			name:      "devops still accesses by filename-derived ID pmo",
			user:      &authctx.User{Groups: []string{"role_advancetechie1_devops"}},
			projectID: "advancetechie1",
			path:      "/apps/foo/db_password",
			env:       "dev",
			write:     false,
			want:      true,
		},
		{
			name:      "unrelated slug does not grant access",
			user:      &authctx.User{Groups: []string{"role_advancetechie1_devops"}},
			projectID: "advancetechie2-1",
			path:      "/apps/foo/db_password",
			env:       "dev",
			write:     false,
			want:      false,
		},
		{
			name:      "developer write on prod via slug denied",
			user:      &authctx.User{Groups: []string{"role_advancetechie1_developer"}},
			projectID: "advancetechie1-1",
			path:      "/apps/foo/key",
			env:       "prod",
			write:     true,
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanAccessSecret(tt.user, tt.projectID, tt.path, tt.env, tt.write)
			if got != tt.want {
				t.Errorf("CanAccessSecret() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_CanAccessAnySecret_InfisicalSlugAlias(t *testing.T) {
	rbacSvc := testRBACServiceWithSlugAlias()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		want      bool
	}{
		{
			name:      "matches by Infisical slug advancetechie1-1",
			user:      &authctx.User{Groups: []string{"role_advancetechie1_devops"}},
			projectID: "advancetechie1-1",
			want:      true,
		},
		{
			name:      "matches by filename-derived ID pmo",
			user:      &authctx.User{Groups: []string{"role_advancetechie1_devops"}},
			projectID: "advancetechie1",
			want:      true,
		},
		{
			name:      "no match for unrelated slug",
			user:      &authctx.User{Groups: []string{"role_advancetechie1_devops"}},
			projectID: "advancetechie2-1",
			want:      false,
		},
		{
			name:      "no match for normalized-but-unknown slug",
			user:      &authctx.User{Groups: []string{"role_advancetechie1_devops"}},
			projectID: "pmo_2",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanAccessAnySecret(tt.user, tt.projectID)
			if got != tt.want {
				t.Errorf("CanAccessAnySecret() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthorizationService_CanAccessAnySecret(t *testing.T) {
	rbacSvc := testRBACService()
	svc := NewAuthorizationService(rbacSvc)

	tests := []struct {
		name      string
		user      *authctx.User
		projectID string
		want      bool
	}{
		{
			name:      "nil user denied",
			user:      nil,
			projectID: "ja-platform",
			want:      false,
		},
		{
			name:      "devops with secret access to project",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			want:      true,
		},
		{
			name:      "unknown role has no secret access",
			user:      &authctx.User{Groups: []string{"role_unknown_devops"}},
			projectID: "ja-platform",
			want:      false,
		},
		{
			name:      "admin with AdminMode bypasses checks",
			user:      &authctx.User{Groups: []string{"role_ja_admin"}, AdminMode: true},
			projectID: "alpha-lima",
			want:      true,
		},
		{
			name:      "project ID normalization dashes to underscores",
			user:      &authctx.User{Groups: []string{"role_ja_devops"}},
			projectID: "ja-platform",
			want:      true,
		},
		{
			name:      "user with access to different project denied",
			user:      &authctx.User{Groups: []string{"role_alpha_devops"}},
			projectID: "ja-platform",
			want:      false,
		},
		{
			name:      "read-tier admin has no cross-project secret access",
			user:      &authctx.User{Groups: []string{"role_ja_platform_devops"}, AdminMode: true},
			projectID: "alpha-lima",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.CanAccessAnySecret(tt.user, tt.projectID)
			if got != tt.want {
				t.Errorf("CanAccessAnySecret() = %v, want %v", got, tt.want)
			}
		})
	}
}

// testRBACServiceDefaultedSecrets builds a fixture where roles do NOT set an
// explicit infisical.role, so their secret access is defaulted from the role
// level (developer, admin). Mirrors the common terragrunt shape where only a
// devops/intern role was wired.
func testRBACServiceDefaultedSecrets() *rbac.Service {
	projects := []domain.Project{
		{
			ID:    "advancetechie2",
			Name:  "Core",
			Group: "advancetechie2",
			Data: map[string]interface{}{
				"roles": map[string]interface{}{
					// No infisical block: secret access defaults from role level.
					"role_advancetechie2_developer": map[string]interface{}{},
					"role_advancetechie2_admin":     map[string]interface{}{},
				},
			},
		},
	}
	return rbac.NewService(projects)
}

func TestAuthorizationService_CanAccessSecret_DefaultedDeveloper(t *testing.T) {
	rbacSvc := testRBACServiceDefaultedSecrets()
	svc := NewAuthorizationService(rbacSvc)

	dev := &authctx.User{Groups: []string{"role_advancetechie2_developer"}}

	// Developer reads dev + staging secrets, but is denied prod entirely.
	if !svc.CanAccessSecret(dev, "advancetechie2", "/apps/litellm/key", "dev", false) {
		t.Error("defaulted developer should read dev secrets")
	}
	if !svc.CanAccessSecret(dev, "advancetechie2", "/apps/litellm/key", "staging", false) {
		t.Error("defaulted developer should read staging secrets")
	}
	if svc.CanAccessSecret(dev, "advancetechie2", "/apps/litellm/key", "prod", false) {
		t.Error("developer must NOT read prod secrets")
	}
	if svc.CanAccessSecret(dev, "advancetechie2", "/apps/litellm/key", "prod", true) {
		t.Error("developer must NOT write prod secrets")
	}
}

func TestAuthorizationService_CanAccessSecret_DefaultedAdmin(t *testing.T) {
	rbacSvc := testRBACServiceDefaultedSecrets()
	svc := NewAuthorizationService(rbacSvc)

	admin := &authctx.User{Groups: []string{"role_advancetechie2_admin"}}

	// Admin gets full secret access, including prod read+write.
	if !svc.CanAccessSecret(admin, "advancetechie2", "/apps/litellm/key", "prod", false) {
		t.Error("admin should read prod secrets")
	}
	if !svc.CanAccessSecret(admin, "advancetechie2", "/apps/litellm/key", "prod", true) {
		t.Error("admin should write prod secrets")
	}
}
