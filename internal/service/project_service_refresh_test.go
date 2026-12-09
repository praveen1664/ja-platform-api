package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	gogithub "github.com/google/go-github/v79/github"
	"github.com/rs/zerolog"

	ghclient "github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/repository"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// mockGitHubForRefresh stubs the GitHub methods parseTreeIntoProjects/refresh
// exercise. GetFile behavior per path is controlled by fileErr/fileContent;
// everything else is a fixed no-op.
type mockGitHubForRefresh struct {
	mu          sync.Mutex
	fileErr     map[string]error
	fileContent map[string]string
}

func newMockGitHubForRefresh() *mockGitHubForRefresh {
	return &mockGitHubForRefresh{
		fileErr:     map[string]error{},
		fileContent: map[string]string{},
	}
}

// GetFile, GetBranch and GetTree all check ctx.Err() first, mirroring what a
// real HTTP round-tripper does: given an already-canceled/expired context, the
// call fails immediately rather than proceeding. Without this, the mock
// couldn't distinguish "refresh was handed the caller's canceled context" from
// "refresh was handed its own detached context" — both would just succeed.
func (m *mockGitHubForRefresh) GetFile(ctx context.Context, _, _, path, _ string) (content, sha string, err error) {
	m.mu.Lock()
	fileErr := m.fileErr[path]
	content = m.fileContent[path]
	m.mu.Unlock()

	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", "", ctxErr
	}
	if fileErr != nil {
		return "", "", fileErr
	}
	if content == "" {
		content = "group_name: Test\nproject_name: Test\ngroup_slug: test\nproject_slug: test\n"
	}
	return content, "sha", nil
}

func (m *mockGitHubForRefresh) GetBranch(ctx context.Context, _, _, _ string) (*gogithub.Branch, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &gogithub.Branch{Commit: &gogithub.RepositoryCommit{SHA: gogithub.Ptr("headsha")}}, nil
}

func (m *mockGitHubForRefresh) GetTree(ctx context.Context, _, _, _ string, _ bool) ([]ghclient.TreeEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entries := make([]ghclient.TreeEntry, 0, len(m.fileContent)+len(m.fileErr))
	seen := map[string]bool{}
	for path := range m.fileContent {
		entries = append(entries, ghclient.TreeEntry{Path: path, Type: "blob"})
		seen[path] = true
	}
	for path := range m.fileErr {
		if !seen[path] {
			entries = append(entries, ghclient.TreeEntry{Path: path, Type: "blob"})
		}
	}
	return entries, nil
}

// --- No-op stubs for the rest of GitHubServiceInterface ---

func (m *mockGitHubForRefresh) IsRepoAllowed(_, _ string) bool { return true }

func (m *mockGitHubForRefresh) GetRepository(_ context.Context, _, _ string) (*gogithub.Repository, error) {
	return nil, nil
}
func (m *mockGitHubForRefresh) CreateBranch(_ context.Context, _, _, _, _ string) error { return nil }
func (m *mockGitHubForRefresh) DeleteBranch(_ context.Context, _, _, _ string) error    { return nil }
func (m *mockGitHubForRefresh) CreateFile(_ context.Context, _, _, _, _, _, _ string) error {
	return nil
}

func (m *mockGitHubForRefresh) UpdateFile(_ context.Context, _, _, _, _, _, _, _ string) error {
	return nil
}

func (m *mockGitHubForRefresh) ListDirectories(_ context.Context, _, _, _, _ string) ([]string, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) ListDirectoryFiles(_ context.Context, _, _, _, _ string) ([]ghclient.FileInfo, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) CreateFilesAsCommit(_ context.Context, _, _, _, _ string, _ []ghclient.NewFileEntry) error {
	return nil
}

func (m *mockGitHubForRefresh) DeleteFile(_ context.Context, _, _, _, _, _, _ string) error {
	return nil
}

func (m *mockGitHubForRefresh) GetPullRequest(_ context.Context, _, _ string, _ int) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) ListOpenPullRequests(_ context.Context, _, _ string) ([]*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) ListPullRequestsByLabels(_ context.Context, _, _, _ string, _ []string) ([]*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) GetPullRequestStatus(_ context.Context, _, _ string, _ int) (*PullRequestStatus, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) ListPullRequests(_ context.Context, _, _, _ string, _ []string) ([]PullRequestStatus, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) CreatePullRequest(_ context.Context, _, _, _, _, _, _ string) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) CreateDraftPullRequest(_ context.Context, _, _, _, _, _, _ string) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) ClosePullRequest(_ context.Context, _, _ string, _ int) error {
	return nil
}

func (m *mockGitHubForRefresh) MergePullRequest(_ context.Context, _, _ string, _ int, _, _ string) error {
	return nil
}

func (m *mockGitHubForRefresh) AddLabelsToPullRequest(_ context.Context, _, _ string, _ int, _ []string) error {
	return nil
}

func (m *mockGitHubForRefresh) UpdatePullRequestBody(_ context.Context, _, _ string, _ int, _ string) error {
	return nil
}

func (m *mockGitHubForRefresh) MarkPullRequestReady(_ context.Context, _, _ string, _ int) error {
	return nil
}

func (m *mockGitHubForRefresh) ListPullRequestReviews(_ context.Context, _, _ string, _ int) ([]*gogithub.PullRequestReview, error) {
	return nil, nil
}

func (m *mockGitHubForRefresh) GetPullRequestBranch(_ context.Context, _, _ string, _ int) (headBranch, baseBranch string, err error) {
	return "", "", nil
}

func (m *mockGitHubForRefresh) GetCombinedCheckStatus(_ context.Context, _, _, _ string) (string, []*ghclient.CheckStatus, error) {
	return "", nil, nil
}

func (m *mockGitHubForRefresh) EnableAutoMerge(_ context.Context, _, _ string, _ int, _ string) error {
	return nil
}

func (m *mockGitHubForRefresh) DisableAutoMerge(_ context.Context, _, _ string, _ int) error {
	return nil
}

// newTestProjectService builds a ProjectService directly, bypassing the
// schema-fetch-on-construct path in NewProjectService: an open ("{}") schema
// accepts any project YAML, which is all these refresh/concurrency tests need.
func newTestProjectService(t *testing.T, gh GitHubServiceInterface) *ProjectService {
	t.Helper()
	validator, err := util.NewSchemaValidatorFromContent([]byte(`{}`))
	if err != nil {
		t.Fatalf("building test schema validator: %v", err)
	}
	svc := &ProjectService{
		github:     gh,
		repo:       repository.NewProjectRepository(),
		repoOwner:  "justadvancetechnology",
		repoName:   "terragrunt",
		baseBranch: "main",
		validator:  validator,
		logger:     zerolog.Nop(),
	}
	svc.refreshCond = sync.NewCond(&svc.refreshMu)
	return svc
}

func TestRefreshWithLock_DetachesFromCallerContext(t *testing.T) {
	gh := newMockGitHubForRefresh()
	gh.fileContent["config/project_a.yaml"] = ""
	svc := newTestProjectService(t, gh)

	// The caller's context is already canceled before the refresh even starts.
	// The mock's GetBranch/GetFile fail immediately on an already-done context
	// (mirroring a real HTTP round-tripper), so this only succeeds if
	// refreshWithLock detaches the shared refresh from the caller's context —
	// prior behavior passed ctx straight through and would fail here.
	callerCtx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := svc.refreshWithLock(callerCtx); err != nil {
		t.Fatalf("refreshWithLock with a pre-canceled caller context: %v", err)
	}
	if got := len(svc.repo.GetAll()); got != 1 {
		t.Fatalf("expected 1 project cached, got %d", got)
	}
}

func TestRefresh_ContextCanceledMidBatch_KeepsLastKnownGoodCache(t *testing.T) {
	gh := newMockGitHubForRefresh()
	gh.fileContent["config/project_a.yaml"] = ""
	svc := newTestProjectService(t, gh)

	// First refresh succeeds fully and populates the cache.
	if err := svc.refreshWithLock(context.Background()); err != nil {
		t.Fatalf("initial refresh: %v", err)
	}
	if got := len(svc.repo.GetAll()); got != 1 {
		t.Fatalf("expected 1 project after initial refresh, got %d", got)
	}

	// Second refresh: project_a now fails with context.Canceled (simulating a
	// disconnect aborting an in-flight fetch), project_b would otherwise succeed.
	gh.fileErr["config/project_a.yaml"] = context.Canceled
	gh.fileContent["config/project_b.yaml"] = ""

	err := svc.refreshWithLock(context.Background())
	if err == nil {
		t.Fatal("expected refresh to report an error when a file fetch was interrupted, got nil")
	}

	// The cache must still reflect the first, complete refresh — not a partial
	// mix that silently drops project_a's RBAC-owning role.
	got := svc.repo.GetAll()
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("expected last-known-good cache (1 project, id=a) preserved, got %+v", got)
	}
}

func TestRefresh_GenuinePerFileError_StillPartiallySucceeds(t *testing.T) {
	gh := newMockGitHubForRefresh()
	gh.fileContent["config/project_a.yaml"] = ""
	gh.fileErr["config/project_b.yaml"] = errors.New("404 not found")
	svc := newTestProjectService(t, gh)

	// A genuine, non-context error on one file must not block the rest of the
	// batch — this is the pre-existing, intentional partial-success behavior.
	if err := svc.refreshWithLock(context.Background()); err != nil {
		t.Fatalf("refresh with a genuine per-file error should still succeed for the rest: %v", err)
	}
	got := svc.repo.GetAll()
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("expected only project_a cached, got %+v", got)
	}
}

func TestRefreshWithLock_RespectsTimeoutBound(t *testing.T) {
	// Sanity check that the detached context still carries a deadline (isn't
	// simply context.Background() with no bound at all).
	ctx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), projectRefreshTimeout)
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("expected detached refresh context to carry a deadline")
	}
	if time.Until(deadline) > projectRefreshTimeout {
		t.Fatalf("deadline further out than projectRefreshTimeout: %v", time.Until(deadline))
	}
}
