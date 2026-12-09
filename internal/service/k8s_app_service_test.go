package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	gogithub "github.com/google/go-github/v79/github"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// loadK8sAppTestSchema loads the update-k8s-app schema for tests.
func loadK8sAppTestSchema(t *testing.T) []byte {
	t.Helper()
	// Navigate up to the project root to find schemas directory
	schema, err := os.ReadFile("../../schemas/update-k8s-app.request.schema.json")
	if err != nil {
		t.Fatalf("Failed to read test schema: %v", err)
	}
	return schema
}

// MockGitHubServiceForK8s is a simple mock for K8s tests.
type MockGitHubServiceForK8s struct {
	IsRepoAllowedFunc func(owner, repo string) bool
}

func (m *MockGitHubServiceForK8s) IsRepoAllowed(owner, repo string) bool {
	if m.IsRepoAllowedFunc != nil {
		return m.IsRepoAllowedFunc(owner, repo)
	}
	return true
}

func (m *MockGitHubServiceForK8s) GetRepository(ctx context.Context, owner, repo string) (*gogithub.Repository, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) CreateBranch(ctx context.Context, owner, repo, baseBranch, newBranch string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) DeleteBranch(ctx context.Context, owner, repo, branch string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) GetBranch(ctx context.Context, owner, repo, branch string) (*gogithub.Branch, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) GetFile(ctx context.Context, owner, repo, path, branch string) (content, sha string, err error) {
	return "", "", errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) CreateFile(ctx context.Context, owner, repo, path, content, commitMsg, branch string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) CreateFilesAsCommit(ctx context.Context, owner, repo, branch, message string, files []github.NewFileEntry) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) UpdateFile(ctx context.Context, owner, repo, path, content, sha, commitMsg, branch string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) ListDirectories(ctx context.Context, owner, repo, path, branch string) ([]string, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) ListDirectoryFiles(ctx context.Context, owner, repo, path, branch string) ([]github.FileInfo, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) GetTree(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) GetPullRequest(ctx context.Context, owner, repo string, number int) (*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) ListOpenPullRequests(ctx context.Context, owner, repo string) ([]*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) CreatePullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) ClosePullRequest(ctx context.Context, owner, repo string, number int) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) MergePullRequest(ctx context.Context, owner, repo string, number int, commitMessage, mergeMethod string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) AddLabelsToPullRequest(ctx context.Context, owner, repo string, number int, labels []string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) ListPullRequestReviews(ctx context.Context, owner, repo string, number int) ([]*gogithub.PullRequestReview, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) ListPullRequestsByLabels(ctx context.Context, owner, repo, state string, labels []string) ([]*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) GetPullRequestStatus(ctx context.Context, owner, repo string, number int) (*PullRequestStatus, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) ListPullRequests(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) GetCombinedCheckStatus(ctx context.Context, owner, repo, ref string) (string, []*github.CheckStatus, error) {
	return "", nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) EnableAutoMerge(ctx context.Context, owner, repo string, number int, mergeMethod string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) DisableAutoMerge(ctx context.Context, owner, repo string, number int) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) CreateDraftPullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) UpdatePullRequestBody(ctx context.Context, owner, repo string, number int, body string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) MarkPullRequestReady(ctx context.Context, owner, repo string, number int) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) GetPullRequestBranch(ctx context.Context, owner, repo string, number int) (headBranch, baseBranch string, err error) {
	return "", "", errors.New("not implemented")
}

func (m *MockGitHubServiceForK8s) DeleteFile(_ context.Context, _, _, _, _, _, _ string) error {
	return nil
}

func TestK8sAppService_BuildFilePath(t *testing.T) {
	tests := []struct {
		name      string
		provider  string
		cluster   string
		projectID string
		appName   string
		want      string
	}{
		{
			name:      "standard path with aws provider",
			provider:  "aws",
			cluster:   "apps-dev-1",
			projectID: "ja-testing",
			appName:   "echo",
			want:      "aws/clusters/apps-dev-1/ja-testing/echo",
		},
		{
			name:      "production cluster",
			provider:  "aws",
			cluster:   "apps-prod-1",
			projectID: "production",
			appName:   "api",
			want:      "aws/clusters/apps-prod-1/production/api",
		},
		{
			name:      "empty provider defaults to aws",
			provider:  "",
			cluster:   "apps-dev-1",
			projectID: "ja-testing",
			appName:   "echo",
			want:      "aws/clusters/apps-dev-1/ja-testing/echo",
		},
		{
			name:      "ovh provider",
			provider:  "ovh",
			cluster:   "apps-dev-1",
			projectID: "ja-testing",
			appName:   "echo",
			want:      "ovh/clusters/apps-dev-1/ja-testing/echo",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &K8sAppService{}
			got := s.buildFilePath(tt.provider, tt.cluster, tt.projectID, tt.appName)
			if got != tt.want {
				t.Errorf("buildFilePath() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestK8sAppService_ValidateUpdateInput(t *testing.T) {
	schemaContent := loadK8sAppTestSchema(t)

	tests := []struct {
		name        string
		input       UpdateAppConfigInput
		wantErr     bool
		errContains string
	}{
		{
			name: "valid input with single file",
			input: UpdateAppConfigInput{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "test: value"},
				},
				Title: "Test PR",
			},
			wantErr: false,
		},
		{
			name: "valid input with multiple files",
			input: UpdateAppConfigInput{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "test: value"},
					{FilePath: "config/app.yaml", Content: "enabled: true"},
				},
				Title: "Test PR",
			},
			wantErr: false,
		},
		{
			name: "missing cluster",
			input: UpdateAppConfigInput{
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "test: value"},
				},
				Title: "Test PR",
			},
			wantErr:     true,
			errContains: "cluster",
		},
		{
			name: "missing project_id",
			input: UpdateAppConfigInput{
				Cluster: "apps-dev-1",
				AppName: "echo",
				Files: []K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "test: value"},
				},
				Title: "Test PR",
			},
			wantErr:     true,
			errContains: "project_id",
		},
		{
			name: "missing app_name",
			input: UpdateAppConfigInput{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				Files: []K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "test: value"},
				},
				Title: "Test PR",
			},
			wantErr:     true,
			errContains: "app_name",
		},
		{
			name: "missing files",
			input: UpdateAppConfigInput{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files:     []K8sAppFileUpdate{},
				Title:     "Test PR",
			},
			wantErr:     true,
			errContains: "files",
		},
		{
			name: "missing title",
			input: UpdateAppConfigInput{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "test: value"},
				},
			},
			wantErr:     true,
			errContains: "title",
		},
		{
			name: "path traversal attempt",
			input: UpdateAppConfigInput{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []K8sAppFileUpdate{
					{FilePath: "../../../etc/passwd", Content: "test: value"},
				},
				Title: "Test PR",
			},
			wantErr:     true,
			errContains: "path traversal",
		},
		{
			name: "absolute path not allowed",
			input: UpdateAppConfigInput{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []K8sAppFileUpdate{
					{FilePath: "/absolute/path/file.yaml", Content: "test: value"},
				},
				Title: "Test PR",
			},
			wantErr:     true,
			errContains: "file_path",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockGitHub := &MockGitHubServiceForK8s{}
			gitOpsRepo := types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"}
			svc := NewK8sAppService(mockGitHub, gitOpsRepo, schemaContent, nil)
			s := svc.(*K8sAppService)
			err := s.validateUpdateInput(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateUpdateInput() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr && tt.errContains != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errContains) {
					t.Errorf("validateUpdateInput() error = %v, want error containing %q", err, tt.errContains)
				}
			}
		})
	}
}

func TestK8sAppService_GetAppConfig(t *testing.T) {
	tests := []struct {
		name    string
		wantErr bool
		errType error
	}{
		{
			name:    "repository not allowed",
			wantErr: true,
			errType: types.ErrRepoNotAllowed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockGitHub := &MockGitHubServiceForK8s{
				IsRepoAllowedFunc: func(owner, repo string) bool {
					return false // Not allowed
				},
			}
			gitOpsRepo := types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"}
			schemaContent := loadK8sAppTestSchema(t)
			s := NewK8sAppService(mockGitHub, gitOpsRepo, schemaContent, nil)

			input := GetAppConfigInput{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
			}
			_, err := s.GetAppConfig(context.Background(), input)
			if (err != nil) != tt.wantErr {
				t.Errorf("GetAppConfig() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if tt.errType != nil && !errors.Is(err, tt.errType) {
				t.Errorf("GetAppConfig() error type = %v, want %v", err, tt.errType)
			}
		})
	}
}
