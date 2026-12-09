package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/go-github/v79/github"
	"github.com/shurcooL/githubv4"
)

// GitHub list pagination sizes. 100 is the API maximum.
const (
	listPageSize    = 50
	maxListPageSize = 100
)

// CreatePullRequest creates a new pull request.
func (c *Client) CreatePullRequest(ctx context.Context, owner, repo, title, body, head, base string) (*github.PullRequest, error) {
	newPR := &github.NewPullRequest{
		Title:               github.Ptr(title),
		Head:                github.Ptr(head),
		Base:                github.Ptr(base),
		Body:                github.Ptr(body),
		MaintainerCanModify: github.Ptr(true),
	}

	pr, _, err := c.client.PullRequests.Create(ctx, owner, repo, newPR)
	if err != nil {
		return nil, fmt.Errorf("failed to create pull request: %w", err)
	}

	return pr, nil
}

// CreateDraftPullRequest creates a new draft pull request.
func (c *Client) CreateDraftPullRequest(ctx context.Context, owner, repo, title, body, head, base string) (*github.PullRequest, error) {
	newPR := &github.NewPullRequest{
		Title:               github.Ptr(title),
		Head:                github.Ptr(head),
		Base:                github.Ptr(base),
		Body:                github.Ptr(body),
		MaintainerCanModify: github.Ptr(true),
		Draft:               github.Ptr(true),
	}

	pr, _, err := c.client.PullRequests.Create(ctx, owner, repo, newPR)
	if err != nil {
		return nil, fmt.Errorf("failed to create draft pull request: %w", err)
	}

	return pr, nil
}

// GetPullRequest retrieves a pull request by number.
func (c *Client) GetPullRequest(ctx context.Context, owner, repo string, number int) (*github.PullRequest, error) {
	pr, _, err := c.client.PullRequests.Get(ctx, owner, repo, number)
	if err != nil {
		return nil, fmt.Errorf("failed to get pull request: %w", err)
	}
	return pr, nil
}

// ListOpenPullRequests lists all open PRs in a repository.
func (c *Client) ListOpenPullRequests(ctx context.Context, owner, repo string) ([]*github.PullRequest, error) {
	opts := &github.PullRequestListOptions{
		State:     "open",
		Sort:      "updated",
		Direction: "desc",
		ListOptions: github.ListOptions{
			PerPage: listPageSize,
		},
	}

	var prs []*github.PullRequest
	for {
		results, resp, err := c.client.PullRequests.List(ctx, owner, repo, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to list pull requests: %w", err)
		}
		prs = append(prs, results...)
		if resp == nil || resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}
	return prs, nil
}

// MergePullRequest merges a pull request
// mergeMethod can be "merge", "squash", or "rebase".
func (c *Client) MergePullRequest(ctx context.Context, owner, repo string, number int, commitMessage, mergeMethod string) error {
	opts := &github.PullRequestOptions{
		MergeMethod: mergeMethod,
	}

	_, _, err := c.client.PullRequests.Merge(ctx, owner, repo, number, commitMessage, opts)
	if err != nil {
		return fmt.Errorf("failed to merge pull request: %w", err)
	}

	return nil
}

// ClosePullRequest closes a pull request without merging.
func (c *Client) ClosePullRequest(ctx context.Context, owner, repo string, number int) error {
	state := "closed"
	_, _, err := c.client.PullRequests.Edit(ctx, owner, repo, number, &github.PullRequest{
		State: &state,
	})
	if err != nil {
		return fmt.Errorf("failed to close pull request: %w", err)
	}
	return nil
}

// UpdatePullRequestBody updates the body/description of a pull request.
func (c *Client) UpdatePullRequestBody(ctx context.Context, owner, repo string, number int, body string) error {
	_, _, err := c.client.PullRequests.Edit(ctx, owner, repo, number, &github.PullRequest{
		Body: &body,
	})
	if err != nil {
		return fmt.Errorf("failed to update pull request body: %w", err)
	}
	return nil
}

// AddLabelsToPullRequest adds labels to a pull request.
func (c *Client) AddLabelsToPullRequest(ctx context.Context, owner, repo string, number int, labels []string) error {
	_, _, err := c.client.Issues.AddLabelsToIssue(ctx, owner, repo, number, labels)
	if err != nil {
		return fmt.Errorf("failed to add labels: %w", err)
	}
	return nil
}

// CheckStatus represents the status of a CI check.
type CheckStatus struct {
	Name       string
	Status     string // queued, in_progress, completed
	Conclusion string // success, failure, neutral, cancelled, skipped, timed_out, action_required (only when completed)
}

// GetCombinedCheckStatus gets the combined status of all checks for a ref.
func (c *Client) GetCombinedCheckStatus(ctx context.Context, owner, repo, ref string) (string, []*CheckStatus, error) {
	// Get check runs (GitHub Actions)
	checkRuns, _, err := c.client.Checks.ListCheckRunsForRef(ctx, owner, repo, ref, nil)
	if err != nil {
		return "", nil, fmt.Errorf("failed to get check runs: %w", err)
	}

	var checks []*CheckStatus
	allCompleted := true
	allSuccess := true

	for _, run := range checkRuns.CheckRuns {
		check := &CheckStatus{
			Name:       run.GetName(),
			Status:     run.GetStatus(),
			Conclusion: run.GetConclusion(),
		}
		checks = append(checks, check)

		if run.GetStatus() != "completed" {
			allCompleted = false
		} else if run.GetConclusion() != "success" && run.GetConclusion() != "skipped" && run.GetConclusion() != "neutral" {
			allSuccess = false
		}
	}

	// Also get commit status (for external CI systems)
	combinedStatus, _, err := c.client.Repositories.GetCombinedStatus(ctx, owner, repo, ref, nil)
	if err != nil {
		return "", nil, fmt.Errorf("failed to get combined status: %w", err)
	}

	for _, status := range combinedStatus.Statuses {
		check := &CheckStatus{
			Name:       status.GetContext(),
			Status:     "completed",
			Conclusion: status.GetState(), // pending, success, error, failure
		}
		checks = append(checks, check)

		if status.GetState() == "pending" {
			allCompleted = false
		} else if status.GetState() != "success" {
			allSuccess = false
		}
	}

	var overallStatus string
	switch {
	case len(checks) == 0:
		overallStatus = "no_checks"
	case !allCompleted:
		overallStatus = "pending"
	case allSuccess:
		overallStatus = "success"
	default:
		overallStatus = "failure"
	}

	return overallStatus, checks, nil
}

// DeleteBranch deletes a branch from the repository.
func (c *Client) DeleteBranch(ctx context.Context, owner, repo, branch string) error {
	_, err := c.client.Git.DeleteRef(ctx, owner, repo, "refs/heads/"+branch)
	if err != nil {
		return fmt.Errorf("failed to delete branch: %w", err)
	}
	return nil
}

// EnableAutoMerge enables GitHub's native auto-merge for a pull request.
// mergeMethod can be "MERGE", "SQUASH", or "REBASE".
// GitHub will automatically merge the PR when all required checks pass and reviews are approved.
func (c *Client) EnableAutoMerge(ctx context.Context, owner, repo string, prNumber int, mergeMethod string) error {
	// First, get the PR node ID (GraphQL requires node IDs)
	pr, _, err := c.client.PullRequests.Get(ctx, owner, repo, prNumber)
	if err != nil {
		return fmt.Errorf("failed to get pull request: %w", err)
	}

	nodeID := pr.GetNodeID()
	if nodeID == "" {
		return errors.New("pull request has no node ID")
	}

	// Convert merge method string to GraphQL enum
	var method githubv4.PullRequestMergeMethod
	switch mergeMethod {
	case "SQUASH", "squash":
		method = githubv4.PullRequestMergeMethodSquash
	case "REBASE", "rebase":
		method = githubv4.PullRequestMergeMethodRebase
	default:
		method = githubv4.PullRequestMergeMethodMerge
	}

	// GraphQL mutation to enable auto-merge
	var mutation struct {
		EnablePullRequestAutoMerge struct {
			PullRequest struct {
				ID githubv4.ID
			}
		} `graphql:"enablePullRequestAutoMerge(input: $input)"`
	}

	input := githubv4.EnablePullRequestAutoMergeInput{
		PullRequestID: githubv4.ID(nodeID),
		MergeMethod:   &method,
	}

	if err := c.graphql.Mutate(ctx, &mutation, input, nil); err != nil {
		return fmt.Errorf("failed to enable auto-merge: %w", err)
	}

	return nil
}

// DisableAutoMerge disables GitHub's native auto-merge for a pull request.
func (c *Client) DisableAutoMerge(ctx context.Context, owner, repo string, prNumber int) error {
	// First, get the PR node ID
	pr, _, err := c.client.PullRequests.Get(ctx, owner, repo, prNumber)
	if err != nil {
		return fmt.Errorf("failed to get pull request: %w", err)
	}

	nodeID := pr.GetNodeID()
	if nodeID == "" {
		return errors.New("pull request has no node ID")
	}

	var mutation struct {
		DisablePullRequestAutoMerge struct {
			PullRequest struct {
				ID githubv4.ID
			}
		} `graphql:"disablePullRequestAutoMerge(input: $input)"`
	}

	input := githubv4.DisablePullRequestAutoMergeInput{
		PullRequestID: githubv4.ID(nodeID),
	}

	if err := c.graphql.Mutate(ctx, &mutation, input, nil); err != nil {
		return fmt.Errorf("failed to disable auto-merge: %w", err)
	}

	return nil
}

// MarkPullRequestReady marks a draft pull request as ready for review.
// Uses the GraphQL API (same pattern as EnableAutoMerge).
func (c *Client) MarkPullRequestReady(ctx context.Context, owner, repo string, number int) error {
	pr, _, err := c.client.PullRequests.Get(ctx, owner, repo, number)
	if err != nil {
		return fmt.Errorf("failed to get pull request: %w", err)
	}

	nodeID := pr.GetNodeID()
	if nodeID == "" {
		return errors.New("pull request has no node ID")
	}

	var mutation struct {
		MarkPullRequestReadyForReview struct {
			PullRequest struct {
				ID githubv4.ID
			}
		} `graphql:"markPullRequestReadyForReview(input: $input)"`
	}

	input := githubv4.MarkPullRequestReadyForReviewInput{
		PullRequestID: githubv4.ID(nodeID),
	}

	if err := c.graphql.Mutate(ctx, &mutation, input, nil); err != nil {
		return fmt.Errorf("failed to mark pull request as ready: %w", err)
	}

	return nil
}

// ListPullRequestReviews returns all reviews for a PR.
func (c *Client) ListPullRequestReviews(ctx context.Context, owner, repo string, number int) ([]*github.PullRequestReview, error) {
	opts := &github.ListOptions{PerPage: listPageSize}
	var reviews []*github.PullRequestReview
	for {
		rs, resp, err := c.client.PullRequests.ListReviews(ctx, owner, repo, number, opts)
		if err != nil {
			if resp != nil && resp.Response != nil && resp.StatusCode == http.StatusNotFound {
				return nil, fmt.Errorf("reviews not found for PR %d", number)
			}
			return nil, fmt.Errorf("failed to list reviews: %w", err)
		}
		reviews = append(reviews, rs...)
		if resp == nil || resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}
	return reviews, nil
}

// ListPullRequestsByLabels lists pull requests filtered by state and labels
// Uses GitHub Issues API for efficient server-side label filtering.
func (c *Client) ListPullRequestsByLabels(ctx context.Context, owner, repo, state string, labels []string) ([]*github.PullRequest, error) {
	// If no labels specified, use standard PR list API
	if len(labels) == 0 {
		return c.listPullRequestsStandard(ctx, owner, repo, state)
	}

	// Use Issues API for label filtering (more efficient)
	// GitHub Issues API treats pull requests as issues with PR metadata
	issueOpts := &github.IssueListByRepoOptions{
		State:  state,
		Labels: labels, // Server-side AND filtering
		Sort:   "updated",
		ListOptions: github.ListOptions{
			PerPage: maxListPageSize,
		},
	}

	var allPRNumbers []int
	for {
		issues, resp, err := c.client.Issues.ListByRepo(ctx, owner, repo, issueOpts)
		if err != nil {
			return nil, fmt.Errorf("failed to list issues with labels: %w", err)
		}

		// Filter to only include pull requests (issues have IsPullRequest())
		for _, issue := range issues {
			if issue.IsPullRequest() {
				allPRNumbers = append(allPRNumbers, issue.GetNumber())
			}
		}

		if resp == nil || resp.NextPage == 0 {
			break
		}
		issueOpts.ListOptions.Page = resp.NextPage
	}

	// Fetch full PR details for each matched PR number
	// Note: This is necessary because the Issues API doesn't return full PR details
	var prs []*github.PullRequest
	for _, number := range allPRNumbers {
		pr, _, err := c.client.PullRequests.Get(ctx, owner, repo, number)
		if err != nil {
			// Log warning but continue with other PRs
			continue
		}
		prs = append(prs, pr)
	}

	return prs, nil
}

// listPullRequestsStandard lists all pull requests without label filtering.
func (c *Client) listPullRequestsStandard(ctx context.Context, owner, repo, state string) ([]*github.PullRequest, error) {
	opts := &github.PullRequestListOptions{
		State:     state,
		Sort:      "updated",
		Direction: "desc",
		ListOptions: github.ListOptions{
			PerPage: maxListPageSize,
		},
	}

	var allPRs []*github.PullRequest
	for {
		prs, resp, err := c.client.PullRequests.List(ctx, owner, repo, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to list pull requests: %w", err)
		}
		allPRs = append(allPRs, prs...)
		if resp == nil || resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	return allPRs, nil
}
