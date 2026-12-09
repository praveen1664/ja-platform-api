package service

import (
	"context"
	"errors"
	"testing"
	"time"

	gogithub "github.com/google/go-github/v79/github"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// MockGitHubServiceForPR implements GitHubServiceInterface for pull request tests.
type MockGitHubServiceForPR struct {
	IsRepoAllowedFunc        func(owner, repo string) bool
	ListPullRequestsFunc     func(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error)
	GetPullRequestStatusFunc func(ctx context.Context, owner, repo string, number int) (*PullRequestStatus, error)
}

func (m *MockGitHubServiceForPR) IsRepoAllowed(owner, repo string) bool {
	if m.IsRepoAllowedFunc != nil {
		return m.IsRepoAllowedFunc(owner, repo)
	}
	return true
}

func (m *MockGitHubServiceForPR) ListPullRequests(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error) {
	if m.ListPullRequestsFunc != nil {
		return m.ListPullRequestsFunc(ctx, owner, repo, state, labels)
	}
	return nil, nil
}

func (m *MockGitHubServiceForPR) GetPullRequestStatus(ctx context.Context, owner, repo string, number int) (*PullRequestStatus, error) {
	if m.GetPullRequestStatusFunc != nil {
		return m.GetPullRequestStatusFunc(ctx, owner, repo, number)
	}
	return nil, nil
}

// Stub implementations for unused interface methods.
func (m *MockGitHubServiceForPR) GetRepository(ctx context.Context, owner, repo string) (*gogithub.Repository, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) CreateBranch(ctx context.Context, owner, repo, baseBranch, newBranch string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) DeleteBranch(ctx context.Context, owner, repo, branch string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) GetBranch(ctx context.Context, owner, repo, branch string) (*gogithub.Branch, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) GetFile(ctx context.Context, owner, repo, path, branch string) (content, sha string, err error) {
	return "", "", errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) CreateFile(ctx context.Context, owner, repo, path, content, commitMsg, branch string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) CreateFilesAsCommit(ctx context.Context, owner, repo, branch, message string, files []github.NewFileEntry) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) UpdateFile(ctx context.Context, owner, repo, path, content, sha, commitMsg, branch string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) ListDirectories(ctx context.Context, owner, repo, path, branch string) ([]string, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) ListDirectoryFiles(ctx context.Context, owner, repo, path, branch string) ([]github.FileInfo, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) GetTree(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) GetPullRequest(ctx context.Context, owner, repo string, number int) (*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) ListOpenPullRequests(ctx context.Context, owner, repo string) ([]*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) CreatePullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) ClosePullRequest(ctx context.Context, owner, repo string, number int) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) MergePullRequest(ctx context.Context, owner, repo string, number int, commitMessage, mergeMethod string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) AddLabelsToPullRequest(ctx context.Context, owner, repo string, number int, labels []string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) ListPullRequestReviews(ctx context.Context, owner, repo string, number int) ([]*gogithub.PullRequestReview, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) ListPullRequestsByLabels(ctx context.Context, owner, repo, state string, labels []string) ([]*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) GetCombinedCheckStatus(ctx context.Context, owner, repo, ref string) (string, []*github.CheckStatus, error) {
	return "", nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) EnableAutoMerge(ctx context.Context, owner, repo string, number int, mergeMethod string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) DisableAutoMerge(ctx context.Context, owner, repo string, number int) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) CreateDraftPullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	return nil, errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) UpdatePullRequestBody(ctx context.Context, owner, repo string, number int, body string) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) MarkPullRequestReady(ctx context.Context, owner, repo string, number int) error {
	return errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) GetPullRequestBranch(ctx context.Context, owner, repo string, number int) (headBranch, baseBranch string, err error) {
	return "", "", errors.New("not implemented")
}

func (m *MockGitHubServiceForPR) DeleteFile(_ context.Context, _, _, _, _, _, _ string) error {
	return nil
}

func TestPullRequestService_ListPullRequests_DefaultRepo(t *testing.T) {
	mock := &MockGitHubServiceForPR{
		ListPullRequestsFunc: func(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error) {
			if owner != "justadvancetechnology" || repo != "argocd" {
				t.Errorf("expected default repo, got %s/%s", owner, repo)
			}
			if state != "open" {
				t.Errorf("expected default state 'open', got %q", state)
			}
			return []PullRequestStatus{
				{
					Number:    1,
					Title:     "Test PR",
					Labels:    []string{"created_by:ja-platform-api", "group:ja"},
					UpdatedAt: time.Now(),
				},
			}, nil
		},
	}

	svc := NewPullRequestService(mock,
		types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"},
		types.RepoRef{Owner: "justadvancetechnology", Repo: "infra"},
	)

	prs, err := svc.ListPullRequests(context.Background(), ListPullRequestsInput{
		Group: "ja",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(prs) != 1 {
		t.Errorf("expected 1 PR, got %d", len(prs))
	}
}

func TestPullRequestService_ListPullRequests_CustomRepo(t *testing.T) {
	mock := &MockGitHubServiceForPR{
		ListPullRequestsFunc: func(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error) {
			if owner != "custom" || repo != "custom-repo" {
				t.Errorf("expected custom repo, got %s/%s", owner, repo)
			}
			return []PullRequestStatus{
				{
					Number: 1,
					Labels: []string{"created_by:ja-platform-api"},
				},
			}, nil
		},
	}

	svc := NewPullRequestService(mock,
		types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"},
		types.RepoRef{Owner: "justadvancetechnology", Repo: "infra"},
	)

	_, err := svc.ListPullRequests(context.Background(), ListPullRequestsInput{
		Owner: "custom",
		Repo:  "custom-repo",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPullRequestService_ListPullRequests_RepoNotAllowed(t *testing.T) {
	mock := &MockGitHubServiceForPR{
		IsRepoAllowedFunc: func(owner, repo string) bool { return false },
	}

	svc := NewPullRequestService(mock,
		types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"},
		types.RepoRef{Owner: "justadvancetechnology", Repo: "infra"},
	)

	_, err := svc.ListPullRequests(context.Background(), ListPullRequestsInput{})
	if !errors.Is(err, types.ErrRepoNotAllowed) {
		t.Errorf("expected ErrRepoNotAllowed, got %v", err)
	}
}

func TestPullRequestService_ListPullRequests_FiltersOutNonMatchingLabels(t *testing.T) {
	mock := &MockGitHubServiceForPR{
		ListPullRequestsFunc: func(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error) {
			return []PullRequestStatus{
				{Number: 1, Labels: []string{"created_by:ja-platform-api", "group:ja"}},
				{Number: 2, Labels: []string{"created_by:ja-platform-api", "group:alpha"}}, // wrong group
			}, nil
		},
	}

	svc := NewPullRequestService(mock,
		types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"},
		types.RepoRef{Owner: "justadvancetechnology", Repo: "infra"},
	)

	prs, err := svc.ListPullRequests(context.Background(), ListPullRequestsInput{
		Group: "ja",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(prs) != 1 {
		t.Fatalf("expected 1 filtered PR, got %d", len(prs))
	}
	if prs[0].Number != 1 {
		t.Errorf("expected PR #1, got #%d", prs[0].Number)
	}
}

func TestPullRequestService_ListPullRequests_AllLabelFilters(t *testing.T) {
	mock := &MockGitHubServiceForPR{
		ListPullRequestsFunc: func(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error) {
			// Verify all expected labels are passed
			expectedCount := 6 // created_by + provider + cluster + group + project + app
			if len(labels) != expectedCount {
				t.Errorf("expected %d labels, got %d: %v", expectedCount, len(labels), labels)
			}
			return []PullRequestStatus{}, nil
		},
	}

	svc := NewPullRequestService(mock,
		types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"},
		types.RepoRef{Owner: "justadvancetechnology", Repo: "infra"},
	)

	_, err := svc.ListPullRequests(context.Background(), ListPullRequestsInput{
		Provider: "aws",
		Cluster:  "apps-dev-1",
		Group:    "ja",
		Project:  "testing",
		App:      "echo",
		State:    "closed",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPullRequestService_GetPullRequestStatus_Success(t *testing.T) {
	mock := &MockGitHubServiceForPR{
		GetPullRequestStatusFunc: func(ctx context.Context, owner, repo string, number int) (*PullRequestStatus, error) {
			return &PullRequestStatus{
				Number: number,
				Title:  "Test PR",
				Labels: []string{"created_by:ja-platform-api"},
			}, nil
		},
	}

	svc := NewPullRequestService(mock,
		types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"},
		types.RepoRef{Owner: "justadvancetechnology", Repo: "infra"},
	)

	status, err := svc.GetPullRequestStatus(context.Background(), GetPullRequestStatusInput{Number: 42})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status.Number != 42 {
		t.Errorf("expected PR #42, got #%d", status.Number)
	}
}

func TestPullRequestService_GetPullRequestStatus_RepoNotAllowed(t *testing.T) {
	mock := &MockGitHubServiceForPR{
		IsRepoAllowedFunc: func(owner, repo string) bool { return false },
	}

	svc := NewPullRequestService(mock,
		types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"},
		types.RepoRef{Owner: "justadvancetechnology", Repo: "infra"},
	)

	_, err := svc.GetPullRequestStatus(context.Background(), GetPullRequestStatusInput{Number: 42})
	if !errors.Is(err, types.ErrRepoNotAllowed) {
		t.Errorf("expected ErrRepoNotAllowed, got %v", err)
	}
}

func TestPullRequestService_ParseLabelsFromPR(t *testing.T) {
	svc := &PullRequestService{}

	pr := PullRequestStatus{
		Labels: []string{
			"created_by:ja-platform-api",
			"group:ja",
			"project:testing",
			"app:echo",
			"no-colon-label",
		},
	}

	metadata := svc.ParseLabelsFromPR(pr)

	if metadata["created_by"] != "ja-platform-api" {
		t.Errorf("expected created_by=ja-platform-api, got %q", metadata["created_by"])
	}
	if metadata["group"] != "ja" {
		t.Errorf("expected group=ja, got %q", metadata["group"])
	}
	if metadata["project"] != "testing" {
		t.Errorf("expected project=testing, got %q", metadata["project"])
	}
	if metadata["app"] != "echo" {
		t.Errorf("expected app=echo, got %q", metadata["app"])
	}
	if _, ok := metadata["no-colon-label"]; ok {
		t.Error("labels without colon should not be parsed")
	}
}
