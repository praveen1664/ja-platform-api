package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	gogithub "github.com/google/go-github/v79/github"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// GitHubServiceInterface abstracts GitHub operations used across all services.
// This interface centralizes common GitHub API operations and makes services easier to test.
type GitHubServiceInterface interface {
	// Permission checks
	IsRepoAllowed(owner, repo string) bool

	// Repository operations
	GetRepository(ctx context.Context, owner, repo string) (*gogithub.Repository, error)

	// Branch operations
	GetBranch(ctx context.Context, owner, repo, branch string) (*gogithub.Branch, error)
	CreateBranch(ctx context.Context, owner, repo, baseBranch, newBranch string) error
	DeleteBranch(ctx context.Context, owner, repo, branch string) error

	// File operations
	GetFile(ctx context.Context, owner, repo, path, branch string) (content string, sha string, err error)
	CreateFile(ctx context.Context, owner, repo, path, content, commitMsg, branch string) error
	UpdateFile(ctx context.Context, owner, repo, path, content, sha, commitMsg, branch string) error
	ListDirectories(ctx context.Context, owner, repo, path, branch string) ([]string, error)
	ListDirectoryFiles(ctx context.Context, owner, repo, path, branch string) ([]github.FileInfo, error)
	GetTree(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error)
	CreateFilesAsCommit(ctx context.Context, owner, repo, branch, message string, files []github.NewFileEntry) error
	DeleteFile(ctx context.Context, owner, repo, path, sha, commitMsg, branch string) error

	// Pull request operations
	GetPullRequest(ctx context.Context, owner, repo string, number int) (*gogithub.PullRequest, error)
	ListOpenPullRequests(ctx context.Context, owner, repo string) ([]*gogithub.PullRequest, error)
	ListPullRequestsByLabels(ctx context.Context, owner, repo, state string, labels []string) ([]*gogithub.PullRequest, error)
	GetPullRequestStatus(ctx context.Context, owner, repo string, number int) (*PullRequestStatus, error)
	ListPullRequests(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error)
	CreatePullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error)
	CreateDraftPullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error)
	ClosePullRequest(ctx context.Context, owner, repo string, number int) error
	MergePullRequest(ctx context.Context, owner, repo string, number int, commitMessage, mergeMethod string) error
	AddLabelsToPullRequest(ctx context.Context, owner, repo string, number int, labels []string) error
	UpdatePullRequestBody(ctx context.Context, owner, repo string, number int, body string) error
	MarkPullRequestReady(ctx context.Context, owner, repo string, number int) error
	ListPullRequestReviews(ctx context.Context, owner, repo string, number int) ([]*gogithub.PullRequestReview, error)
	// GetPullRequestBranch resolves a PR number to its head and base branches.
	// Returns error if the PR is merged or closed.
	GetPullRequestBranch(ctx context.Context, owner, repo string, number int) (headBranch, baseBranch string, err error)

	// Check operations
	GetCombinedCheckStatus(ctx context.Context, owner, repo, ref string) (string, []*github.CheckStatus, error)

	// Auto-merge operations
	EnableAutoMerge(ctx context.Context, owner, repo string, number int, mergeMethod string) error
	DisableAutoMerge(ctx context.Context, owner, repo string, number int) error
}

// GitHubService implements GitHubServiceInterface by wrapping github.Client.
type GitHubService struct {
	client       *github.Client
	allowedRepos []types.RepoRef
	logger       zerolog.Logger
}

// NewGitHubService creates a new GitHub service implementation.
func NewGitHubService(client *github.Client, allowedRepos []types.RepoRef) GitHubServiceInterface {
	return &GitHubService{
		client:       client,
		allowedRepos: allowedRepos,
		logger:       log.With().Str("service", "github").Logger(),
	}
}

// Permission checks

// IsRepoAllowed checks if the given repository is in the allowed list.
func (svc *GitHubService) IsRepoAllowed(owner, repo string) bool {
	for _, r := range svc.allowedRepos {
		if strings.EqualFold(r.Owner, owner) && strings.EqualFold(r.Repo, repo) {
			return true
		}
	}
	return false
}

// Repository operations

// GetRepository returns the repository metadata for owner/repo.
func (svc *GitHubService) GetRepository(ctx context.Context, owner, repo string) (*gogithub.Repository, error) {
	return svc.client.GetRepository(ctx, owner, repo)
}

// Branch operations

// GetBranch returns a single branch of the repository.
func (svc *GitHubService) GetBranch(ctx context.Context, owner, repo, branch string) (*gogithub.Branch, error) {
	return svc.client.GetBranch(ctx, owner, repo, branch)
}

// CreateBranch creates newBranch pointing at the head of baseBranch.
func (svc *GitHubService) CreateBranch(ctx context.Context, owner, repo, baseBranch, newBranch string) error {
	return svc.client.CreateBranch(ctx, owner, repo, baseBranch, newBranch)
}

// DeleteBranch deletes a branch from the repository.
func (svc *GitHubService) DeleteBranch(ctx context.Context, owner, repo, branch string) error {
	return svc.client.DeleteBranch(ctx, owner, repo, branch)
}

// File operations

// GetFile returns the decoded content of a file and its blob SHA.
func (svc *GitHubService) GetFile(ctx context.Context, owner, repo, path, branch string) (content, sha string, err error) {
	return svc.client.GetFile(ctx, owner, repo, path, branch)
}

// CreateFile commits a new file on the given branch.
func (svc *GitHubService) CreateFile(ctx context.Context, owner, repo, path, content, commitMsg, branch string) error {
	return svc.client.CreateFile(ctx, owner, repo, path, content, commitMsg, branch)
}

// UpdateFile commits a change to an existing file, guarded by its blob SHA.
func (svc *GitHubService) UpdateFile(ctx context.Context, owner, repo, path, content, sha, commitMsg, branch string) error {
	return svc.client.UpdateFile(ctx, owner, repo, path, content, sha, commitMsg, branch)
}

// DeleteFile removes a file on the given branch, guarded by its blob SHA.
func (svc *GitHubService) DeleteFile(ctx context.Context, owner, repo, path, sha, commitMsg, branch string) error {
	return svc.client.DeleteFile(ctx, owner, repo, path, sha, commitMsg, branch)
}

// ListDirectories returns the subdirectory names under path.
func (svc *GitHubService) ListDirectories(ctx context.Context, owner, repo, path, branch string) ([]string, error) {
	return svc.client.ListDirectories(ctx, owner, repo, path, branch)
}

// ListDirectoryFiles returns the files under path, without recursing.
func (svc *GitHubService) ListDirectoryFiles(ctx context.Context, owner, repo, path, branch string) ([]github.FileInfo, error) {
	return svc.client.ListDirectoryFiles(ctx, owner, repo, path, branch)
}

// GetTree returns the git tree at ref, optionally recursing into subtrees.
func (svc *GitHubService) GetTree(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
	return svc.client.GetTree(ctx, owner, repo, ref, recursive)
}

// CreateFilesAsCommit writes several files in a single commit on branch.
func (svc *GitHubService) CreateFilesAsCommit(ctx context.Context, owner, repo, branch, message string, files []github.NewFileEntry) error {
	return svc.client.CreateFilesAsCommit(ctx, owner, repo, branch, message, files)
}

// Pull request operations

// GetPullRequest returns a single pull request by number.
func (svc *GitHubService) GetPullRequest(ctx context.Context, owner, repo string, number int) (*gogithub.PullRequest, error) {
	return svc.client.GetPullRequest(ctx, owner, repo, number)
}

// ListOpenPullRequests returns every open pull request in the repository.
func (svc *GitHubService) ListOpenPullRequests(ctx context.Context, owner, repo string) ([]*gogithub.PullRequest, error) {
	return svc.client.ListOpenPullRequests(ctx, owner, repo)
}

// CreatePullRequest opens a pull request from head into base.
func (svc *GitHubService) CreatePullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	return svc.client.CreatePullRequest(ctx, owner, repo, title, description, head, base)
}

// ClosePullRequest closes a pull request without merging it.
func (svc *GitHubService) ClosePullRequest(ctx context.Context, owner, repo string, number int) error {
	return svc.client.ClosePullRequest(ctx, owner, repo, number)
}

// MergePullRequest merges a pull request using the given merge method.
func (svc *GitHubService) MergePullRequest(ctx context.Context, owner, repo string, number int, commitMessage, mergeMethod string) error {
	return svc.client.MergePullRequest(ctx, owner, repo, number, commitMessage, mergeMethod)
}

// AddLabelsToPullRequest adds labels to an existing pull request.
func (svc *GitHubService) AddLabelsToPullRequest(ctx context.Context, owner, repo string, number int, labels []string) error {
	return svc.client.AddLabelsToPullRequest(ctx, owner, repo, number, labels)
}

// CreateDraftPullRequest opens a pull request in draft state.
func (svc *GitHubService) CreateDraftPullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	return svc.client.CreateDraftPullRequest(ctx, owner, repo, title, description, head, base)
}

// UpdatePullRequestBody replaces the description of an existing pull request.
func (svc *GitHubService) UpdatePullRequestBody(ctx context.Context, owner, repo string, number int, body string) error {
	return svc.client.UpdatePullRequestBody(ctx, owner, repo, number, body)
}

// MarkPullRequestReady takes a pull request out of draft state.
func (svc *GitHubService) MarkPullRequestReady(ctx context.Context, owner, repo string, number int) error {
	return svc.client.MarkPullRequestReady(ctx, owner, repo, number)
}

// GetPullRequestBranch returns the head and base branches of an open pull request.
// It fails if the pull request is already merged or closed, since callers use it
// to decide where to write.
func (svc *GitHubService) GetPullRequestBranch(ctx context.Context, owner, repo string, number int) (headBranch, baseBranch string, err error) {
	pr, err := svc.client.GetPullRequest(ctx, owner, repo, number)
	if err != nil {
		return "", "", fmt.Errorf("failed to get pull request #%d: %w", number, err)
	}

	state := pr.GetState()
	if pr.GetMerged() {
		return "", "", fmt.Errorf("pull request #%d is already merged", number)
	}
	if state == "closed" {
		return "", "", fmt.Errorf("pull request #%d is closed", number)
	}

	headBranch = pr.GetHead().GetRef()
	baseBranch = pr.GetBase().GetRef()
	if headBranch == "" {
		return "", "", fmt.Errorf("pull request #%d has no head branch", number)
	}

	return headBranch, baseBranch, nil
}

// ListPullRequestReviews returns the reviews submitted on a pull request.
func (svc *GitHubService) ListPullRequestReviews(ctx context.Context, owner, repo string, number int) ([]*gogithub.PullRequestReview, error) {
	return svc.client.ListPullRequestReviews(ctx, owner, repo, number)
}

// ListPullRequestsByLabels returns pull requests in the given state carrying all the labels.
func (svc *GitHubService) ListPullRequestsByLabels(ctx context.Context, owner, repo, state string, labels []string) ([]*gogithub.PullRequest, error) {
	return svc.client.ListPullRequestsByLabels(ctx, owner, repo, state, labels)
}

// GetPullRequestStatus returns a pull request with its CI and review state resolved.
func (svc *GitHubService) GetPullRequestStatus(ctx context.Context, owner, repo string, number int) (*PullRequestStatus, error) {
	pr, err := svc.client.GetPullRequest(ctx, owner, repo, number)
	if err != nil {
		return nil, err
	}
	return svc.buildPRStatus(ctx, owner, repo, pr)
}

// ListPullRequests returns the resolved status of every matching pull request.
func (svc *GitHubService) ListPullRequests(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error) {
	prs, err := svc.client.ListPullRequestsByLabels(ctx, owner, repo, state, labels)
	if err != nil {
		return nil, err
	}

	var result []PullRequestStatus
	for _, pr := range prs {
		status, err := svc.buildPRStatus(ctx, owner, repo, pr)
		if err != nil {
			svc.logger.Warn().
				Err(err).
				Int("pr_number", pr.GetNumber()).
				Str("owner", owner).
				Str("repo", repo).
				Msg("Failed to build PR status")
			continue
		}
		result = append(result, *status)
	}

	return result, nil
}

// buildPRStatus converts a GitHub PR to a PullRequestStatus model (service layer).
func (svc *GitHubService) buildPRStatus(ctx context.Context, owner, repo string, pr *gogithub.PullRequest) (*PullRequestStatus, error) {
	if pr == nil {
		return nil, errors.New("pull request is nil")
	}

	headSHA := pr.GetHead().GetSHA()
	overallStatus, checks, err := svc.client.GetCombinedCheckStatus(ctx, owner, repo, headSHA)
	if err != nil {
		return nil, fmt.Errorf("failed to get check status: %w", err)
	}

	var checkResults []CheckResult
	for _, c := range checks {
		checkResults = append(checkResults, CheckResult{
			Name:       c.Name,
			Status:     c.Status,
			Conclusion: c.Conclusion,
		})
	}

	requiredState := overallStatus

	reviews, err := svc.client.ListPullRequestReviews(ctx, owner, repo, pr.GetNumber())
	if err != nil {
		return nil, fmt.Errorf("failed to list reviews: %w", err)
	}

	reviewerSet := make(map[string]struct{})
	for _, rev := range reviews {
		if rev.GetUser() != nil {
			reviewerSet[rev.GetUser().GetLogin()] = struct{}{}
		}
	}
	var reviewers []string
	for login := range reviewerSet {
		reviewers = append(reviewers, login)
	}
	slices.Sort(reviewers)

	var labels []string
	for _, l := range pr.Labels {
		labels = append(labels, l.GetName())
	}
	slices.Sort(labels)

	state := pr.GetState()
	if pr.GetMerged() {
		state = "merged"
	}

	needsAssistance := overallStatus == "failure" || overallStatus == "pending"

	author := ""
	if pr.GetUser() != nil {
		author = pr.GetUser().GetLogin()
	}

	return &PullRequestStatus{
		Owner:               owner,
		Repo:                repo,
		Number:              pr.GetNumber(),
		Title:               pr.GetTitle(),
		Author:              author,
		URL:                 pr.GetHTMLURL(),
		State:               state,
		Draft:               pr.GetDraft(),
		MergeableState:      pr.GetMergeableState(),
		Branch:              pr.GetHead().GetRef(),
		Labels:              labels,
		Reviewers:           reviewers,
		OverallCheckStatus:  overallStatus,
		Checks:              checkResults,
		NeedsAssistance:     needsAssistance,
		UpdatedAt:           pr.GetUpdatedAt().Time,
		RequiredChecksState: requiredState,
	}, nil
}

// Check operations

// GetCombinedCheckStatus returns the rolled-up check state for a commit ref.
func (svc *GitHubService) GetCombinedCheckStatus(ctx context.Context, owner, repo, ref string) (string, []*github.CheckStatus, error) {
	return svc.client.GetCombinedCheckStatus(ctx, owner, repo, ref)
}

// Auto-merge operations

// EnableAutoMerge asks GitHub to merge the pull request once its gates pass.
func (svc *GitHubService) EnableAutoMerge(ctx context.Context, owner, repo string, number int, mergeMethod string) error {
	return svc.client.EnableAutoMerge(ctx, owner, repo, number, mergeMethod)
}

// DisableAutoMerge cancels a pending auto-merge request.
func (svc *GitHubService) DisableAutoMerge(ctx context.Context, owner, repo string, number int) error {
	return svc.client.DisableAutoMerge(ctx, owner, repo, number)
}
