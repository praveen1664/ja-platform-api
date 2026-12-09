package service

import (
	"context"
	"errors"
	"testing"

	gogithub "github.com/google/go-github/v79/github"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/repository"
)

// mockGitHubServiceForK8sConfiguration is a mock for testing K8s configuration service.
type mockGitHubServiceForK8sConfiguration struct {
	getTreeFunc   func(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error)
	getBranchFunc func(ctx context.Context, owner, repo, branch string) (*gogithub.Branch, error)
}

func (m *mockGitHubServiceForK8sConfiguration) IsRepoAllowed(owner, repo string) bool {
	return true
}

func (m *mockGitHubServiceForK8sConfiguration) GetRepository(ctx context.Context, owner, repo string) (*gogithub.Repository, error) {
	defaultBranch := "main"
	return &gogithub.Repository{DefaultBranch: &defaultBranch}, nil
}

func (m *mockGitHubServiceForK8sConfiguration) GetBranch(ctx context.Context, owner, repo, branch string) (*gogithub.Branch, error) {
	if m.getBranchFunc != nil {
		return m.getBranchFunc(ctx, owner, repo, branch)
	}
	sha := "abc123def456"
	return &gogithub.Branch{
		Commit: &gogithub.RepositoryCommit{
			SHA: &sha,
		},
	}, nil
}

func (m *mockGitHubServiceForK8sConfiguration) GetTree(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
	if m.getTreeFunc != nil {
		return m.getTreeFunc(ctx, owner, repo, ref, recursive)
	}
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) CreateBranch(ctx context.Context, owner, repo, baseBranch, newBranch string) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) DeleteBranch(ctx context.Context, owner, repo, branch string) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) GetFile(ctx context.Context, owner, repo, path, branch string) (content, sha string, err error) {
	return "", "", nil
}

func (m *mockGitHubServiceForK8sConfiguration) CreateFile(ctx context.Context, owner, repo, path, content, commitMsg, branch string) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) CreateFilesAsCommit(ctx context.Context, owner, repo, branch, message string, files []github.NewFileEntry) error {
	return errors.New("not implemented")
}

func (m *mockGitHubServiceForK8sConfiguration) UpdateFile(ctx context.Context, owner, repo, path, content, sha, commitMsg, branch string) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) ListDirectories(ctx context.Context, owner, repo, path, branch string) ([]string, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) ListDirectoryFiles(ctx context.Context, owner, repo, path, branch string) ([]github.FileInfo, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) GetPullRequest(ctx context.Context, owner, repo string, number int) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) ListOpenPullRequests(ctx context.Context, owner, repo string) ([]*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) CreatePullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) ClosePullRequest(ctx context.Context, owner, repo string, number int) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) MergePullRequest(ctx context.Context, owner, repo string, number int, commitMessage, mergeMethod string) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) AddLabelsToPullRequest(ctx context.Context, owner, repo string, number int, labels []string) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) ListPullRequestReviews(ctx context.Context, owner, repo string, number int) ([]*gogithub.PullRequestReview, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) ListPullRequestsByLabels(ctx context.Context, owner, repo, state string, labels []string) ([]*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) GetPullRequestStatus(ctx context.Context, owner, repo string, number int) (*PullRequestStatus, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) ListPullRequests(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) GetCombinedCheckStatus(ctx context.Context, owner, repo, ref string) (string, []*github.CheckStatus, error) {
	return "", nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) EnableAutoMerge(ctx context.Context, owner, repo string, number int, mergeMethod string) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) DisableAutoMerge(ctx context.Context, owner, repo string, number int) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) CreateDraftPullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubServiceForK8sConfiguration) UpdatePullRequestBody(ctx context.Context, owner, repo string, number int, body string) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) MarkPullRequestReady(ctx context.Context, owner, repo string, number int) error {
	return nil
}

func (m *mockGitHubServiceForK8sConfiguration) GetPullRequestBranch(ctx context.Context, owner, repo string, number int) (headBranch, baseBranch string, err error) {
	return "", "", nil
}

func (m *mockGitHubServiceForK8sConfiguration) DeleteFile(_ context.Context, _, _, _, _, _, _ string) error {
	return nil
}

func TestNewK8sConfigurationService(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()
	mock := &mockGitHubServiceForK8sConfiguration{}

	service := NewK8sConfigurationService(mock, repo, "owner", "repo", "main")
	if service == nil {
		t.Fatal("NewK8sConfigurationService returned nil")
	}

	// Type assert to concrete type to test internal fields
	concreteService, ok := service.(*K8sConfigurationService)
	if !ok {
		t.Fatal("Expected service to be *K8sConfigurationService")
	}

	if concreteService.repoOwner != "owner" {
		t.Errorf("Expected repoOwner 'owner', got %s", concreteService.repoOwner)
	}
	if concreteService.repoName != "repo" {
		t.Errorf("Expected repoName 'repo', got %s", concreteService.repoName)
	}
	if concreteService.baseBranch != "main" {
		t.Errorf("Expected baseBranch 'main', got %s", concreteService.baseBranch)
	}
}

func TestNewK8sConfigurationService_DefaultBranch(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()
	mock := &mockGitHubServiceForK8sConfiguration{}

	service := NewK8sConfigurationService(mock, repo, "owner", "repo", "")

	// Type assert to concrete type to test internal fields
	concreteService, ok := service.(*K8sConfigurationService)
	if !ok {
		t.Fatal("Expected service to be *K8sConfigurationService")
	}

	if concreteService.baseBranch != "main" {
		t.Errorf("Expected default baseBranch 'main', got %s", concreteService.baseBranch)
	}
}

func TestK8sConfigurationService_ListAll_TriggersRefresh(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()

	// Mock tree entries simulating a GitOps repo structure
	// Structure: <provider>/clusters/<cluster>/<group>-<configuration>/<app>/...
	mockEntries := []github.TreeEntry{
		{Path: "aws/clusters/apps-dev-1/ja-testing/echo/values.yaml", Type: "blob"},
		{Path: "aws/clusters/apps-dev-1/ja-testing/api/values.yaml", Type: "blob"},
		{Path: "aws/clusters/apps-dev-1/platform-prod/gateway/values.yaml", Type: "blob"},
		{Path: "gcp/clusters/apps-prod-1/platform-prod/auth/values.yaml", Type: "blob"},
	}

	mock := &mockGitHubServiceForK8sConfiguration{
		getTreeFunc: func(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
			return mockEntries, nil
		},
	}

	service := NewK8sConfigurationService(mock, repo, "owner", "repo", "main")

	ctx := context.Background()
	// ListAll should trigger cache refresh when cache is empty
	configurations, err := service.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll returned error: %v", err)
	}

	// Verify cache was updated
	if len(configurations) != 2 {
		t.Fatalf("Expected 2 configurations, got %d", len(configurations))
	}

	// Check configurations by ID
	configurationsByID := make(map[string]domain.K8sConfiguration)
	for _, c := range configurations {
		configurationsByID[c.ID] = c
	}

	// Verify ja-testing configuration
	jaConfiguration, exists := configurationsByID["ja-testing"]
	if !exists {
		t.Fatal("Expected ja-testing K8s configuration")
	}
	if jaConfiguration.Name != "testing" {
		t.Errorf("Expected Name 'testing', got %s", jaConfiguration.Name)
	}
	if jaConfiguration.Group != "ja" {
		t.Errorf("Expected Group 'ja', got %s", jaConfiguration.Group)
	}
	if len(jaConfiguration.Apps) != 2 {
		t.Errorf("Expected 2 apps in ja-testing, got %d", len(jaConfiguration.Apps))
	}

	// Verify platform-prod configuration
	platformConfiguration, exists := configurationsByID["platform-prod"]
	if !exists {
		t.Fatal("Expected platform-prod K8s configuration")
	}
	if platformConfiguration.Name != "prod" {
		t.Errorf("Expected Name 'prod', got %s", platformConfiguration.Name)
	}
	if platformConfiguration.Group != "platform" {
		t.Errorf("Expected Group 'platform', got %s", platformConfiguration.Group)
	}
	if len(platformConfiguration.Apps) != 2 {
		t.Errorf("Expected 2 apps in platform-prod, got %d", len(platformConfiguration.Apps))
	}
}

func TestK8sConfigurationService_GetByID(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()

	mockEntries := []github.TreeEntry{
		{Path: "aws/clusters/apps-dev-1/ja-testing/echo/values.yaml", Type: "blob"},
	}

	mock := &mockGitHubServiceForK8sConfiguration{
		getTreeFunc: func(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
			return mockEntries, nil
		},
	}

	service := NewK8sConfigurationService(mock, repo, "owner", "repo", "main")

	ctx := context.Background()

	// Test getting existing configuration by ID (triggers cache refresh since cache is empty)
	configuration, err := service.GetByID(ctx, "ja-testing")
	if err != nil {
		t.Fatalf("GetByID returned error: %v", err)
	}
	if configuration == nil {
		t.Fatal("GetByID returned no configuration")
	}
	if configuration.ID != "ja-testing" {
		t.Errorf("Expected configuration ID 'ja-testing', got %s", configuration.ID)
	}
	if configuration.Name != "testing" {
		t.Errorf("Expected configuration name 'testing', got %s", configuration.Name)
	}
	if configuration.Group != "ja" {
		t.Errorf("Expected configuration group 'ja', got %s", configuration.Group)
	}

	// Test getting non-existent configuration
	_, err = service.GetByID(ctx, "nonexistent-configuration")
	if err == nil {
		t.Error("Expected error for non-existent K8s configuration")
	}
}

func TestK8sConfigurationService_GetByName(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()

	mockEntries := []github.TreeEntry{
		{Path: "aws/clusters/apps-dev-1/ja-testing/echo/values.yaml", Type: "blob"},
	}

	mock := &mockGitHubServiceForK8sConfiguration{
		getTreeFunc: func(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
			return mockEntries, nil
		},
	}

	service := NewK8sConfigurationService(mock, repo, "owner", "repo", "main")

	ctx := context.Background()

	// Test getting existing configuration by name (deprecated, but still works)
	configuration, err := service.GetByName(ctx, "testing")
	if err != nil {
		t.Fatalf("GetByName returned error: %v", err)
	}
	if configuration == nil {
		t.Fatal("GetByName returned no configuration")
	}
	if configuration.Name != "testing" {
		t.Errorf("Expected configuration name 'testing', got %s", configuration.Name)
	}

	// Test getting non-existent configuration
	_, err = service.GetByName(ctx, "nonexistent")
	if err == nil {
		t.Error("Expected error for non-existent K8s configuration")
	}
}

func TestK8sConfigurationService_ListByGroup(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()

	mockEntries := []github.TreeEntry{
		{Path: "aws/clusters/apps-dev-1/ja-testing/echo/values.yaml", Type: "blob"},
		{Path: "aws/clusters/apps-dev-1/ja-staging/api/values.yaml", Type: "blob"},
		{Path: "aws/clusters/apps-dev-1/platform-prod/gateway/values.yaml", Type: "blob"},
	}

	mock := &mockGitHubServiceForK8sConfiguration{
		getTreeFunc: func(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
			return mockEntries, nil
		},
	}

	service := NewK8sConfigurationService(mock, repo, "owner", "repo", "main")

	ctx := context.Background()

	// Test filtering by group (triggers cache refresh since cache is empty)
	jaConfigurations, err := service.ListByGroup(ctx, "ja")
	if err != nil {
		t.Fatalf("ListByGroup returned error: %v", err)
	}
	if len(jaConfigurations) != 2 {
		t.Fatalf("Expected 2 ja K8s configurations, got %d", len(jaConfigurations))
	}

	platformConfigurations, err := service.ListByGroup(ctx, "platform")
	if err != nil {
		t.Fatalf("ListByGroup returned error: %v", err)
	}
	if len(platformConfigurations) != 1 {
		t.Fatalf("Expected 1 platform K8s configuration, got %d", len(platformConfigurations))
	}
}

func TestK8sConfigurationService_GetApp(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()

	mockEntries := []github.TreeEntry{
		{Path: "aws/clusters/apps-dev-1/ja-testing/echo/values.yaml", Type: "blob"},
		{Path: "aws/clusters/apps-dev-1/ja-testing/api/values.yaml", Type: "blob"},
	}

	mock := &mockGitHubServiceForK8sConfiguration{
		getTreeFunc: func(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
			return mockEntries, nil
		},
	}

	service := NewK8sConfigurationService(mock, repo, "owner", "repo", "main")

	ctx := context.Background()

	// Test getting existing app using configuration ID (triggers cache refresh since cache is empty)
	app, err := service.GetApp(ctx, "ja-testing", "echo")
	if err != nil {
		t.Fatalf("GetApp returned error: %v", err)
	}
	if app == nil {
		t.Fatal("GetApp returned no app")
	}
	if app.Name != "echo" {
		t.Errorf("Expected app name 'echo', got %s", app.Name)
	}
	if app.Cluster != "apps-dev-1" {
		t.Errorf("Expected cluster 'apps-dev-1', got %s", app.Cluster)
	}
	if app.Provider != "aws" {
		t.Errorf("Expected provider 'aws', got %s", app.Provider)
	}

	// Test getting non-existent app
	_, err = service.GetApp(ctx, "ja-testing", "nonexistent")
	if err == nil {
		t.Error("Expected error for non-existent app")
	}

	// Test getting app from non-existent configuration
	_, err = service.GetApp(ctx, "nonexistent-configuration", "echo")
	if err == nil {
		t.Error("Expected error for non-existent K8s configuration")
	}
}

func TestListAllStale_ReturnsCachedData(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()
	// Pre-populate cache
	repo.SetHeadSHA("sha-1")
	repo.SetAll([]domain.K8sConfiguration{
		{ID: "group-app1", Name: "app1", Group: "group", Apps: []domain.K8sApp{{Name: "echo", Cluster: "dev-1", Provider: "aws"}}},
	})

	mock := &mockGitHubServiceForK8sConfiguration{
		getBranchFunc: func(ctx context.Context, owner, repo, branch string) (*gogithub.Branch, error) {
			sha := "sha-2" // different SHA — would trigger refresh in ListAll
			return &gogithub.Branch{Commit: &gogithub.RepositoryCommit{SHA: &sha}}, nil
		},
		getTreeFunc: func(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
			return []github.TreeEntry{
				{Path: "aws/clusters/dev-1/group-app1/echo/values.yaml", Type: "blob"},
			}, nil
		},
	}

	svc := NewK8sConfigurationService(mock, repo, "owner", "repo", "main")

	configs, err := svc.ListAllStale(context.Background())
	if err != nil {
		t.Fatalf("ListAllStale() error = %v", err)
	}
	if len(configs) != 1 {
		t.Fatalf("ListAllStale() returned %d configs, want 1", len(configs))
	}
	if configs[0].ID != "group-app1" {
		t.Errorf("ListAllStale() config ID = %q, want %q", configs[0].ID, "group-app1")
	}
}

func TestListAllStale_BlocksOnColdStart(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()
	// Cache is empty — no SetAll/SetHeadSHA

	sha := "sha-1"
	mock := &mockGitHubServiceForK8sConfiguration{
		getBranchFunc: func(ctx context.Context, owner, repo, branch string) (*gogithub.Branch, error) {
			return &gogithub.Branch{Commit: &gogithub.RepositoryCommit{SHA: &sha}}, nil
		},
		getTreeFunc: func(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
			return []github.TreeEntry{
				{Path: "aws/clusters/dev-1/group-app1/echo/values.yaml", Type: "blob"},
			}, nil
		},
	}

	svc := NewK8sConfigurationService(mock, repo, "owner", "repo", "main")

	configs, err := svc.ListAllStale(context.Background())
	if err != nil {
		t.Fatalf("ListAllStale() error = %v", err)
	}
	// Cold start should have blocked and returned real data
	if len(configs) != 1 {
		t.Fatalf("ListAllStale() returned %d configs on cold start, want 1", len(configs))
	}
}

func TestK8sConfigurationService_ParseTreeIntoConfigurations(t *testing.T) {
	repo := repository.NewK8sConfigurationRepository()
	mock := &mockGitHubServiceForK8sConfiguration{}
	service := NewK8sConfigurationService(mock, repo, "owner", "repo", "main")

	// Type assert to concrete type to test internal parseTreeIntoConfigurations method
	concreteService, ok := service.(*K8sConfigurationService)
	if !ok {
		t.Fatal("Expected service to be *K8sConfigurationService")
	}

	tests := []struct {
		name          string
		entries       []github.TreeEntry
		expectedCount int
		expectedNames []string
		validateApps  func(t *testing.T, configurations []domain.K8sConfiguration) // Optional app validation
	}{
		{
			name: "simple structure",
			entries: []github.TreeEntry{
				{Path: "aws/clusters/cluster1/configuration1/app1/values.yaml", Type: "blob"},
				{Path: "aws/clusters/cluster1/configuration1/app2/values.yaml", Type: "blob"},
			},
			expectedCount: 1,
			expectedNames: []string{"configuration1"},
		},
		{
			name: "multiple configurations",
			entries: []github.TreeEntry{
				{Path: "aws/clusters/cluster1/configuration1/app1/values.yaml", Type: "blob"},
				{Path: "aws/clusters/cluster1/configuration2/app1/values.yaml", Type: "blob"},
				{Path: "gcp/clusters/cluster2/configuration3/app1/values.yaml", Type: "blob"},
			},
			expectedCount: 3,
			expectedNames: []string{"configuration1", "configuration2", "configuration3"},
		},
		{
			name: "skip short paths",
			entries: []github.TreeEntry{
				{Path: "aws/clusters/values.yaml", Type: "blob"},
				{Path: "aws/clusters/cluster1/configuration1/app1/values.yaml", Type: "blob"},
			},
			expectedCount: 1,
			expectedNames: []string{"configuration1"},
		},
		{
			name: "skip directories",
			entries: []github.TreeEntry{
				{Path: "aws/clusters/cluster1/configuration1", Type: "tree"},
				{Path: "aws/clusters/cluster1/configuration1/app1", Type: "tree"},
				{Path: "aws/clusters/cluster1/configuration1/app1/values.yaml", Type: "blob"},
			},
			expectedCount: 1,
			expectedNames: []string{"configuration1"},
		},
		{
			name: "skip non-clusters path",
			entries: []github.TreeEntry{
				{Path: "aws/other/cluster1/configuration1/app1/values.yaml", Type: "blob"},
				{Path: "aws/clusters/cluster1/configuration1/app1/values.yaml", Type: "blob"},
			},
			expectedCount: 1,
			expectedNames: []string{"configuration1"},
		},
		{
			name: "ja-platform exception: skip files in configuration directory",
			entries: []github.TreeEntry{
				// Files directly in configuration directory (5 segments) - should be IGNORED
				{Path: "aws/clusters/prod/ja-platform/config.yaml", Type: "blob"},
				{Path: "aws/clusters/prod/ja-platform/README.md", Type: "blob"},
				// Files inside app directories (6+ segments) - should be PROCESSED
				{Path: "aws/clusters/prod/ja-platform/api/values.yaml", Type: "blob"},
				{Path: "aws/clusters/prod/ja-platform/web/values.yaml", Type: "blob"},
				{Path: "aws/clusters/prod/ja-platform/api/config/settings.yaml", Type: "blob"},
			},
			expectedCount: 1, // Only one configuration: ja-platform
			expectedNames: []string{"platform"},
			validateApps: func(t *testing.T, configurations []domain.K8sConfiguration) {
				t.Helper()
				if len(configurations) != 1 {
					t.Fatalf("Expected 1 configuration for validation, got %d", len(configurations))
				}
				configuration := configurations[0]
				if configuration.ID != "ja-platform" {
					t.Errorf("Expected configuration ID 'ja-platform', got %s", configuration.ID)
				}
				if len(configuration.Apps) != 2 {
					t.Errorf("Expected 2 apps (api, web), got %d apps", len(configuration.Apps))
				}
				// Verify only the app directories are included, not configuration-level files
				appNames := make(map[string]bool)
				for _, app := range configuration.Apps {
					appNames[app.Name] = true
				}
				if !appNames["api"] || !appNames["web"] {
					t.Errorf("Expected apps 'api' and 'web', got: %v", appNames)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configurations := concreteService.parseTreeIntoConfigurations(tt.entries)

			if len(configurations) != tt.expectedCount {
				t.Errorf("Expected %d K8s configurations, got %d", tt.expectedCount, len(configurations))
			}

			configurationNames := make(map[string]bool)
			for _, c := range configurations {
				configurationNames[c.Name] = true
			}

			for _, expectedName := range tt.expectedNames {
				if !configurationNames[expectedName] {
					t.Errorf("Expected K8s configuration %s not found", expectedName)
				}
			}

			// Run optional app validation if provided
			if tt.validateApps != nil {
				tt.validateApps(t, configurations)
			}
		})
	}
}
