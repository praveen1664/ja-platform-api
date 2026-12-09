package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// PullRequestServiceInterface defines the operations exposed by PullRequestService for handlers.
type PullRequestServiceInterface interface {
	ListPullRequests(ctx context.Context, input ListPullRequestsInput) ([]PullRequestStatus, error)
	GetPullRequestStatus(ctx context.Context, input GetPullRequestStatusInput) (*PullRequestStatus, error)
	MarkPullRequestReady(ctx context.Context, input MarkPullRequestReadyInput) (*PullRequestStatus, error)
}

// PullRequestService monitors pull requests created by the ja-platform-api
// and provides filtering capabilities based on labels.
type PullRequestService struct {
	github     GitHubServiceInterface
	gitOpsRepo types.RepoRef // Default repository
	infraRepo  types.RepoRef // Infrastructure repository
	logger     zerolog.Logger
}

// NewPullRequestService creates a new pull request monitor service.
func NewPullRequestService(github GitHubServiceInterface, gitOpsRepo, infraRepo types.RepoRef) PullRequestServiceInterface {
	return &PullRequestService{
		github:     github,
		gitOpsRepo: gitOpsRepo,
		infraRepo:  infraRepo,
		logger:     log.With().Str("service", "pull_request").Logger(),
	}
}

// ListPullRequests lists pull requests created by the API with optional label-based filtering.
func (svc *PullRequestService) ListPullRequests(ctx context.Context, input ListPullRequestsInput) ([]PullRequestStatus, error) {
	// Determine which repository to query
	owner := input.Owner
	repo := input.Repo
	if owner == "" {
		owner = svc.gitOpsRepo.Owner
	}
	if repo == "" {
		repo = svc.gitOpsRepo.Repo
	}

	// Check if the repository is allowed
	if !svc.github.IsRepoAllowed(owner, repo) {
		return nil, types.ErrRepoNotAllowed
	}

	// Default to open PRs
	state := input.State
	if state == "" {
		state = "open"
	}

	// Build label filters
	var labelFilters []string

	// Always filter by PRs created by this API
	labelFilters = append(labelFilters, apiCreatedLabel)

	if input.Provider != "" {
		labelFilters = append(labelFilters, "provider:"+input.Provider)
	}
	if input.Cluster != "" {
		labelFilters = append(labelFilters, "cluster:"+input.Cluster)
	}
	if input.Group != "" {
		labelFilters = append(labelFilters, "group:"+input.Group)
	}
	if input.Project != "" {
		labelFilters = append(labelFilters, "project:"+input.Project)
	}
	if input.App != "" {
		labelFilters = append(labelFilters, "app:"+input.App)
	}

	svc.logger.Info().
		Str("owner", owner).
		Str("repo", repo).
		Str("state", state).
		Strs("label_filters", labelFilters).
		Msg("Listing pull requests with filters")

	// List PRs from GitHub (GitHub API does server-side filtering)
	prs, err := svc.github.ListPullRequests(ctx, owner, repo, state, labelFilters)
	if err != nil {
		return nil, fmt.Errorf("failed to list pull requests: %w", err)
	}

	// Additional client-side filtering to ensure all labels match
	// (GitHub's label filter is OR-based via Issues API, but we've implemented AND logic in the client)
	var filteredPRs []PullRequestStatus
	for _, pr := range prs {
		if svc.matchesAllFilters(pr, labelFilters) {
			filteredPRs = append(filteredPRs, pr)
		}
	}

	svc.logger.Info().
		Str("owner", owner).
		Str("repo", repo).
		Int("total_prs", len(prs)).
		Int("filtered_prs", len(filteredPRs)).
		Msg("Pull requests retrieved")

	return filteredPRs, nil
}

// matchesAllFilters checks if a PR has all required labels.
func (svc *PullRequestService) matchesAllFilters(pr PullRequestStatus, requiredLabels []string) bool {
	prLabels := make(map[string]bool)
	for _, label := range pr.Labels {
		prLabels[label] = true
	}

	for _, required := range requiredLabels {
		if !prLabels[required] {
			return false
		}
	}

	return true
}

// GetPullRequestStatus retrieves the status of a specific pull request.
func (svc *PullRequestService) GetPullRequestStatus(ctx context.Context, input GetPullRequestStatusInput) (*PullRequestStatus, error) {
	// Use default repository if not specified
	owner := input.Owner
	repo := input.Repo
	if owner == "" {
		owner = svc.gitOpsRepo.Owner
	}
	if repo == "" {
		repo = svc.gitOpsRepo.Repo
	}

	if !svc.github.IsRepoAllowed(owner, repo) {
		return nil, types.ErrRepoNotAllowed
	}

	svc.logger.Info().
		Str("owner", owner).
		Str("repo", repo).
		Int("pr_number", input.Number).
		Msg("Getting pull request status")

	status, err := svc.github.GetPullRequestStatus(ctx, owner, repo, input.Number)
	if err != nil {
		return nil, fmt.Errorf("failed to get pull request status: %w", err)
	}
	if status == nil {
		return nil, fmt.Errorf("pull request #%d not found in %s/%s", input.Number, owner, repo)
	}

	// Verify it's a PR created by this API
	isAPICreated := false
	for _, label := range status.Labels {
		if label == apiCreatedLabel {
			isAPICreated = true
			break
		}
	}

	if !isAPICreated {
		svc.logger.Warn().
			Str("owner", owner).
			Str("repo", repo).
			Int("pr_number", input.Number).
			Msg("Pull request was not created by ja-platform-api")
	}

	return status, nil
}

// MarkPullRequestReady marks a draft pull request as ready for review.
func (svc *PullRequestService) MarkPullRequestReady(ctx context.Context, input MarkPullRequestReadyInput) (*PullRequestStatus, error) {
	owner := input.Owner
	repo := input.Repo
	if owner == "" {
		owner = svc.gitOpsRepo.Owner
	}
	if repo == "" {
		repo = svc.gitOpsRepo.Repo
	}

	if !svc.github.IsRepoAllowed(owner, repo) {
		return nil, types.ErrRepoNotAllowed
	}

	if err := svc.github.MarkPullRequestReady(ctx, owner, repo, input.Number); err != nil {
		return nil, fmt.Errorf("failed to mark PR as ready: %w", err)
	}

	status, err := svc.github.GetPullRequestStatus(ctx, owner, repo, input.Number)
	if err != nil {
		return nil, fmt.Errorf("failed to get updated PR status: %w", err)
	}

	return status, nil
}

// ParseLabelsFromPR extracts metadata from PR labels.
func (svc *PullRequestService) ParseLabelsFromPR(pr PullRequestStatus) map[string]string {
	metadata := make(map[string]string)

	for _, label := range pr.Labels {
		// Split on first colon
		parts := strings.SplitN(label, ":", 2)
		if len(parts) == 2 {
			key := parts[0]
			value := parts[1]
			metadata[key] = value
		}
	}

	return metadata
}
