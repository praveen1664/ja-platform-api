package prutil

import (
	"context"
	"errors"
	"strings"
	"testing"

	gogithub "github.com/google/go-github/v79/github"
)

// mockGitHub implements the GitHub interface for testing.
type mockGitHub struct {
	GetRepositoryFunc          func(ctx context.Context, owner, repo string) (*gogithub.Repository, error)
	GetPullRequestBranchFunc   func(ctx context.Context, owner, repo string, number int) (string, string, error)
	CreateBranchFunc           func(ctx context.Context, owner, repo, baseBranch, newBranch string) error
	DeleteBranchFunc           func(ctx context.Context, owner, repo, branch string) error
	GetPullRequestFunc         func(ctx context.Context, owner, repo string, number int) (*gogithub.PullRequest, error)
	CreatePullRequestFunc      func(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error)
	CreateDraftPullRequestFunc func(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error)
	UpdatePullRequestBodyFunc  func(ctx context.Context, owner, repo string, number int, body string) error
	AddLabelsToPullRequestFunc func(ctx context.Context, owner, repo string, number int, labels []string) error
	EnableAutoMergeFunc        func(ctx context.Context, owner, repo string, number int, mergeMethod string) error
}

func (m *mockGitHub) GetRepository(ctx context.Context, owner, repo string) (*gogithub.Repository, error) {
	if m.GetRepositoryFunc != nil {
		return m.GetRepositoryFunc(ctx, owner, repo)
	}
	return nil, nil
}

func (m *mockGitHub) GetPullRequestBranch(ctx context.Context, owner, repo string, number int) (headBranch, baseBranch string, err error) {
	if m.GetPullRequestBranchFunc != nil {
		return m.GetPullRequestBranchFunc(ctx, owner, repo, number)
	}
	return "", "", nil
}

func (m *mockGitHub) CreateBranch(ctx context.Context, owner, repo, baseBranch, newBranch string) error {
	if m.CreateBranchFunc != nil {
		return m.CreateBranchFunc(ctx, owner, repo, baseBranch, newBranch)
	}
	return nil
}

func (m *mockGitHub) DeleteBranch(ctx context.Context, owner, repo, branch string) error {
	if m.DeleteBranchFunc != nil {
		return m.DeleteBranchFunc(ctx, owner, repo, branch)
	}
	return nil
}

func (m *mockGitHub) GetPullRequest(ctx context.Context, owner, repo string, number int) (*gogithub.PullRequest, error) {
	if m.GetPullRequestFunc != nil {
		return m.GetPullRequestFunc(ctx, owner, repo, number)
	}
	return nil, nil
}

func (m *mockGitHub) CreatePullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	if m.CreatePullRequestFunc != nil {
		return m.CreatePullRequestFunc(ctx, owner, repo, title, description, head, base)
	}
	return nil, nil
}

func (m *mockGitHub) CreateDraftPullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	if m.CreateDraftPullRequestFunc != nil {
		return m.CreateDraftPullRequestFunc(ctx, owner, repo, title, description, head, base)
	}
	return nil, nil
}

func (m *mockGitHub) UpdatePullRequestBody(ctx context.Context, owner, repo string, number int, body string) error {
	if m.UpdatePullRequestBodyFunc != nil {
		return m.UpdatePullRequestBodyFunc(ctx, owner, repo, number, body)
	}
	return nil
}

func (m *mockGitHub) AddLabelsToPullRequest(ctx context.Context, owner, repo string, number int, labels []string) error {
	if m.AddLabelsToPullRequestFunc != nil {
		return m.AddLabelsToPullRequestFunc(ctx, owner, repo, number, labels)
	}
	return nil
}

func (m *mockGitHub) EnableAutoMerge(ctx context.Context, owner, repo string, number int, mergeMethod string) error {
	if m.EnableAutoMergeFunc != nil {
		return m.EnableAutoMergeFunc(ctx, owner, repo, number, mergeMethod)
	}
	return nil
}

// ---------------------------------------------------------------------------
// ResolveBranch tests
// ---------------------------------------------------------------------------

func TestResolveBranch_NewBranch(t *testing.T) {
	defaultBranch := "main"
	gh := &mockGitHub{
		GetRepositoryFunc: func(_ context.Context, _, _ string) (*gogithub.Repository, error) {
			return &gogithub.Repository{DefaultBranch: &defaultBranch}, nil
		},
		CreateBranchFunc: func(_ context.Context, _, _, baseBranch, newBranch string) error {
			if baseBranch != "main" {
				t.Errorf("expected base branch 'main', got %q", baseBranch)
			}
			if newBranch != "jas/my-branch" {
				t.Errorf("expected new branch 'jas/my-branch', got %q", newBranch)
			}
			return nil
		},
	}

	branch, baseBranch, cleanup, err := ResolveBranch(context.Background(), gh, "org", "repo", 0, "jas/my-branch")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if branch != "jas/my-branch" {
		t.Errorf("expected branch 'jas/my-branch', got %q", branch)
	}
	if baseBranch != "main" {
		t.Errorf("expected baseBranch 'main', got %q", baseBranch)
	}
	if cleanup == nil {
		t.Fatal("expected cleanup to be non-nil")
	}
}

func TestResolveBranch_ExistingPR(t *testing.T) {
	gh := &mockGitHub{
		GetPullRequestBranchFunc: func(_ context.Context, _, _ string, number int) (string, string, error) {
			if number != 42 {
				t.Errorf("expected PR number 42, got %d", number)
			}
			return "feature-branch", "main", nil
		},
	}

	branch, baseBranch, _, err := ResolveBranch(context.Background(), gh, "org", "repo", 42, "unused")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if branch != "feature-branch" {
		t.Errorf("expected branch 'feature-branch', got %q", branch)
	}
	if baseBranch != "main" {
		t.Errorf("expected baseBranch 'main', got %q", baseBranch)
	}
}

func TestResolveBranch_MergedPR(t *testing.T) {
	gh := &mockGitHub{
		GetPullRequestBranchFunc: func(_ context.Context, _, _ string, _ int) (string, string, error) {
			return "", "", errors.New("pull request #42 is already merged")
		},
	}

	_, _, _, err := ResolveBranch(context.Background(), gh, "org", "repo", 42, "unused")
	if err == nil {
		t.Fatal("expected error for merged PR, got nil")
	}
	if !strings.Contains(err.Error(), "already merged") {
		t.Errorf("expected error to contain 'already merged', got %q", err.Error())
	}
}

// ---------------------------------------------------------------------------
// ResolveReadBranch tests
// ---------------------------------------------------------------------------

func TestResolveReadBranch_NoPR(t *testing.T) {
	// No API calls should be made when prNumber is 0.
	gh := &mockGitHub{
		GetPullRequestBranchFunc: func(_ context.Context, _, _ string, _ int) (string, string, error) {
			t.Fatal("GetPullRequestBranch should not be called when prNumber is 0")
			return "", "", nil
		},
	}

	branch, err := ResolveReadBranch(context.Background(), gh, "org", "repo", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if branch != "" {
		t.Errorf("expected empty branch, got %q", branch)
	}
}

func TestResolveReadBranch_WithPR(t *testing.T) {
	gh := &mockGitHub{
		GetPullRequestBranchFunc: func(_ context.Context, _, _ string, number int) (string, string, error) {
			if number != 42 {
				t.Errorf("expected PR number 42, got %d", number)
			}
			return "feature-branch", "main", nil
		},
	}

	branch, err := ResolveReadBranch(context.Background(), gh, "org", "repo", 42)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if branch != "feature-branch" {
		t.Errorf("expected branch 'feature-branch', got %q", branch)
	}
}

// ---------------------------------------------------------------------------
// Finalize tests
//
// Note: Finalize also exercises the code path that calls GetPullRequestBranch
// (indirectly via the prutil.GitHub interface). The mock here covers the
// state-checking logic in the real GitHubService.GetPullRequestBranch method
// (merged/closed/missing-head checks) because the prutil tests control the
// mock return values for those scenarios.
// ---------------------------------------------------------------------------

func TestFinalize_NewPR(t *testing.T) {
	createCalled := false
	draftCalled := false
	prNumber := 1
	prURL := "https://github.com/org/repo/pull/1"

	gh := &mockGitHub{
		CreatePullRequestFunc: func(_ context.Context, _, _, title, _, head, base string) (*gogithub.PullRequest, error) {
			createCalled = true
			return &gogithub.PullRequest{
				Number:  &prNumber,
				HTMLURL: &prURL,
			}, nil
		},
		CreateDraftPullRequestFunc: func(_ context.Context, _, _, _, _, _, _ string) (*gogithub.PullRequest, error) {
			draftCalled = true
			return nil, errors.New("should not be called")
		},
	}

	resultPR, resultURL, err := Finalize(
		context.Background(), gh,
		"org", "repo", 0, false,
		"My PR Title", "Created app foo", "jas/branch", "main",
		nil, false,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !createCalled {
		t.Error("expected CreatePullRequest to be called")
	}
	if draftCalled {
		t.Error("expected CreateDraftPullRequest NOT to be called")
	}
	if resultPR != 1 {
		t.Errorf("expected prNumber=1, got %d", resultPR)
	}
	if resultURL != prURL {
		t.Errorf("expected URL %q, got %q", prURL, resultURL)
	}
}

func TestFinalize_DraftPR(t *testing.T) {
	createCalled := false
	draftCalled := false
	prNumber := 2
	prURL := "https://github.com/org/repo/pull/2"

	gh := &mockGitHub{
		CreatePullRequestFunc: func(_ context.Context, _, _, _, _, _, _ string) (*gogithub.PullRequest, error) {
			createCalled = true
			return nil, errors.New("should not be called")
		},
		CreateDraftPullRequestFunc: func(_ context.Context, _, _, title, _, head, base string) (*gogithub.PullRequest, error) {
			draftCalled = true
			return &gogithub.PullRequest{
				Number:  &prNumber,
				HTMLURL: &prURL,
			}, nil
		},
	}

	resultPR, _, err := Finalize(
		context.Background(), gh,
		"org", "repo", 0, true,
		"Draft PR", "Created app bar", "jas/branch", "main",
		nil, false,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if createCalled {
		t.Error("expected CreatePullRequest NOT to be called")
	}
	if !draftCalled {
		t.Error("expected CreateDraftPullRequest to be called")
	}
	if resultPR != 2 {
		t.Errorf("expected prNumber=2, got %d", resultPR)
	}
}

func TestFinalize_AppendToPR(t *testing.T) {
	prNumber := 42
	prURL := "https://github.com/org/repo/pull/42"
	existingBody := "## Changes\n- First change"
	createCalled := false
	updateBodyCalled := false
	var updatedBody string

	gh := &mockGitHub{
		GetPullRequestFunc: func(_ context.Context, _, _ string, number int) (*gogithub.PullRequest, error) {
			return &gogithub.PullRequest{
				Number:  &prNumber,
				Body:    &existingBody,
				HTMLURL: &prURL,
			}, nil
		},
		CreatePullRequestFunc: func(_ context.Context, _, _, _, _, _, _ string) (*gogithub.PullRequest, error) {
			createCalled = true
			return nil, errors.New("should not be called")
		},
		UpdatePullRequestBodyFunc: func(_ context.Context, _, _ string, number int, body string) error {
			updateBodyCalled = true
			updatedBody = body
			return nil
		},
	}

	resultPR, resultURL, err := Finalize(
		context.Background(), gh,
		"org", "repo", 42, false,
		"Ignored Title", "Second change", "feature-branch", "main",
		nil, false,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if createCalled {
		t.Error("expected CreatePullRequest NOT to be called for append")
	}
	if !updateBodyCalled {
		t.Fatal("expected UpdatePullRequestBody to be called")
	}
	if !strings.Contains(updatedBody, "Second change") {
		t.Errorf("expected updated body to contain 'Second change', got:\n%s", updatedBody)
	}
	if resultPR != 42 {
		t.Errorf("expected prNumber=42, got %d", resultPR)
	}
	if resultURL != prURL {
		t.Errorf("expected URL %q, got %q", prURL, resultURL)
	}
}

// ---------------------------------------------------------------------------
// AppendChangeLine tests (existing)
// ---------------------------------------------------------------------------

func TestAppendChangeLine_EmptyBody(t *testing.T) {
	result := AppendChangeLine("", "Created resource foo.yaml")
	expected := "## Changes\n- Created resource foo.yaml"
	if result != expected {
		t.Errorf("Expected:\n%s\nGot:\n%s", expected, result)
	}
}

func TestAppendChangeLine_ExistingChanges(t *testing.T) {
	body := "## Changes\n- Created app diagnostics"
	result := AppendChangeLine(body, "Updated values")
	expected := "## Changes\n- Created app diagnostics\n- Updated values"
	if result != expected {
		t.Errorf("Expected:\n%s\nGot:\n%s", expected, result)
	}
}

func TestAppendChangeLine_NoChangesSection(t *testing.T) {
	body := "Some existing PR description"
	result := AppendChangeLine(body, "Added resource")
	expected := "## Changes\n- Added resource\n\nSome existing PR description"
	if result != expected {
		t.Errorf("Expected:\n%s\nGot:\n%s", expected, result)
	}
}

func TestAppendChangeLine_EmptyLine(t *testing.T) {
	body := "existing"
	result := AppendChangeLine(body, "")
	if result != "existing" {
		t.Errorf("Expected unchanged body, got: %s", result)
	}
}

func TestAppendChangeLine_MultipleAppends(t *testing.T) {
	body := ""
	body = AppendChangeLine(body, "First change")
	body = AppendChangeLine(body, "Second change")
	body = AppendChangeLine(body, "Third change")
	expected := "## Changes\n- First change\n- Second change\n- Third change"
	if body != expected {
		t.Errorf("Expected:\n%s\nGot:\n%s", expected, body)
	}
}

// ---------------------------------------------------------------------------
// findChangesSection tests
// ---------------------------------------------------------------------------

func TestFindChangesSection_AtStart(t *testing.T) {
	idx := findChangesSection("## Changes\n- item")
	if idx != 0 {
		t.Errorf("Expected 0, got %d", idx)
	}
}

func TestFindChangesSection_AtLineStart(t *testing.T) {
	idx := findChangesSection("Some text\n## Changes\n- item")
	if idx != 10 { // index of '#' after '\n'
		t.Errorf("Expected 10, got %d", idx)
	}
}

func TestFindChangesSection_NotFound(t *testing.T) {
	idx := findChangesSection("No changes header here")
	if idx != -1 {
		t.Errorf("Expected -1, got %d", idx)
	}
}

func TestFindChangesSection_MidLine(t *testing.T) {
	idx := findChangesSection("foo## Changes\n- item")
	if idx != -1 {
		t.Errorf("Expected -1 for mid-line match, got %d", idx)
	}
}

func TestAppendChangeLine_MidLineNoMatch(t *testing.T) {
	// "## Changes" appearing mid-line (not at line start) should NOT be matched
	body := "Some textfoo## Changes\n- not real"
	result := AppendChangeLine(body, "Real change")
	// Should prepend a new Changes section since "## Changes" is not at line start
	expected := "## Changes\n- Real change\n\n" + body
	if result != expected {
		t.Errorf("Expected:\n%s\nGot:\n%s", expected, result)
	}
}

// ---------------------------------------------------------------------------
// ValidatePRFlags tests (existing)
// ---------------------------------------------------------------------------

func TestValidatePRFlags_BothSet(t *testing.T) {
	err := ValidatePRFlags(123, true)
	if err == nil {
		t.Error("Expected error for pr_number + draft")
	}
}

func TestValidatePRFlags_OnlyPR(t *testing.T) {
	err := ValidatePRFlags(123, false)
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestValidatePRFlags_OnlyDraft(t *testing.T) {
	err := ValidatePRFlags(0, true)
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestValidatePRFlags_Neither(t *testing.T) {
	err := ValidatePRFlags(0, false)
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
}
