// Package prutil finalizes pull requests: open a new one or append to an existing
// one, then label and optionally enable auto-merge.
package prutil

import (
	"context"
	"errors"
	"fmt"
	"strings"

	gogithub "github.com/google/go-github/v79/github"
)

// GitHub defines the GitHub operations needed by PR resolution helpers.
// service.GitHubServiceInterface satisfies this interface (avoids import cycle).
type GitHub interface {
	GetRepository(ctx context.Context, owner, repo string) (*gogithub.Repository, error)
	GetPullRequestBranch(ctx context.Context, owner, repo string, number int) (string, string, error)
	CreateBranch(ctx context.Context, owner, repo, baseBranch, newBranch string) error
	DeleteBranch(ctx context.Context, owner, repo, branch string) error
	GetPullRequest(ctx context.Context, owner, repo string, number int) (*gogithub.PullRequest, error)
	CreatePullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error)
	CreateDraftPullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error)
	UpdatePullRequestBody(ctx context.Context, owner, repo string, number int, body string) error
	AddLabelsToPullRequest(ctx context.Context, owner, repo string, number int, labels []string) error
	EnableAutoMerge(ctx context.Context, owner, repo string, number int, mergeMethod string) error
}

// ResolveBranch resolves the target branch for a write operation.
// If prNumber > 0: returns existing PR's head/base branches. cleanup is a no-op.
// If prNumber == 0: creates a new branch from the repo default. cleanup deletes it.
func ResolveBranch(
	ctx context.Context, gh GitHub,
	owner, repo string, prNumber int, newBranchName string,
) (branch, baseBranch string, cleanup func(), err error) {
	noop := func() {}

	if prNumber > 0 {
		headBranch, base, branchErr := gh.GetPullRequestBranch(ctx, owner, repo, prNumber)
		if branchErr != nil {
			return "", "", noop, fmt.Errorf("failed to resolve PR #%d: %w", prNumber, branchErr)
		}
		return headBranch, base, noop, nil
	}

	// Create new branch from default
	r, err := gh.GetRepository(ctx, owner, repo)
	if err != nil {
		return "", "", noop, fmt.Errorf("failed to get repository: %w", err)
	}
	base := r.GetDefaultBranch()
	if base == "" {
		return "", "", noop, errors.New("repository default branch is empty")
	}

	if err := gh.CreateBranch(ctx, owner, repo, base, newBranchName); err != nil {
		return "", "", noop, fmt.Errorf("failed to create branch: %w", err)
	}

	// Background on purpose: this cleanup runs when the operation failed, and the request
	// context is often already cancelled by then. Inheriting it would skip the delete and
	// leave an orphan branch behind.
	cleanup = func() { //nolint:contextcheck // detached cleanup: must run even when the request context is already cancelled
		_ = gh.DeleteBranch(context.Background(), owner, repo, newBranchName) //nolint:contextcheck // detached cleanup, see comment above
	}

	return newBranchName, base, cleanup, nil
}

// Finalize creates a new PR or appends a summary to an existing one.
// When prNumber > 0: appends summaryLine to PR body, adds labels, optionally enables auto-merge.
// When prNumber == 0: creates a new PR (draft if draft==true).
func Finalize(
	ctx context.Context, gh GitHub,
	owner, repo string, prNumber int, draft bool,
	title, summaryLine, branch, baseBranch string,
	labels []string, autoMerge bool,
) (resultPRNumber int, prURL string, err error) {
	if prNumber > 0 {
		// Append to existing PR
		pr, prErr := gh.GetPullRequest(ctx, owner, repo, prNumber)
		if prErr != nil {
			return 0, "", fmt.Errorf("failed to get PR #%d: %w", prNumber, prErr)
		}

		// Append summary line to body
		body := pr.GetBody()
		body = AppendChangeLine(body, summaryLine)
		if prErr := gh.UpdatePullRequestBody(ctx, owner, repo, prNumber, body); prErr != nil {
			return 0, "", fmt.Errorf("failed to update PR body: %w", prErr)
		}

		// Labels (idempotent)
		if len(labels) > 0 {
			_ = gh.AddLabelsToPullRequest(ctx, owner, repo, prNumber, labels)
		}

		if autoMerge {
			_ = gh.EnableAutoMerge(ctx, owner, repo, prNumber, "squash")
		}

		return prNumber, pr.GetHTMLURL(), nil
	}

	// Create new PR
	body := ""
	if summaryLine != "" {
		body = "## Changes\n- " + summaryLine
	}
	var pr *gogithub.PullRequest
	if draft {
		pr, err = gh.CreateDraftPullRequest(ctx, owner, repo, title, body, branch, baseBranch)
	} else {
		pr, err = gh.CreatePullRequest(ctx, owner, repo, title, body, branch, baseBranch)
	}
	if err != nil {
		return 0, "", fmt.Errorf("failed to create pull request: %w", err)
	}

	// Labels
	if len(labels) > 0 {
		_ = gh.AddLabelsToPullRequest(ctx, owner, repo, pr.GetNumber(), labels)
	}

	if autoMerge {
		_ = gh.EnableAutoMerge(ctx, owner, repo, pr.GetNumber(), "squash")
	}

	return pr.GetNumber(), pr.GetHTMLURL(), nil
}

// ResolveReadBranch returns the PR's head branch if prNumber > 0, else "" (empty string).
// The GitHub API interprets "" as the repo's default branch, so returning "" avoids
// an unnecessary GetRepository API call on every read operation when no --pr flag is used.
func ResolveReadBranch(
	ctx context.Context, gh GitHub,
	owner, repo string, prNumber int,
) (string, error) {
	if prNumber > 0 {
		headBranch, _, err := gh.GetPullRequestBranch(ctx, owner, repo, prNumber)
		if err != nil {
			return "", fmt.Errorf("failed to resolve PR #%d branch: %w", prNumber, err)
		}
		return headBranch, nil
	}

	// Return "" — GitHub API treats empty ref as the default branch.
	return "", nil
}

// AppendChangeLine appends a bullet point to the ## Changes section of a PR body.
// If no ## Changes section exists, one is prepended.
func AppendChangeLine(body, line string) string {
	if line == "" {
		return body
	}
	bullet := "- " + line

	idx := findChangesSection(body)
	if idx >= 0 {
		// Find the end of the Changes section (next ## or end of body)
		afterHeader := body[idx+len("## Changes"):]

		// Find next section header
		nextSection := strings.Index(afterHeader[1:], "\n## ")
		if nextSection == -1 {
			// No next section — append at end
			return strings.TrimRight(body, "\n") + "\n" + bullet
		}
		// Insert before next section
		insertAt := idx + len("## Changes") + 1 + nextSection
		return body[:insertAt] + "\n" + bullet + body[insertAt:]
	}

	// No Changes section — prepend one
	if body == "" {
		return "## Changes\n" + bullet
	}
	return "## Changes\n" + bullet + "\n\n" + body
}

// findChangesSection returns the index of "## Changes" when it appears at the
// start of the body or at the start of a line. Returns -1 if not found.
func findChangesSection(body string) int {
	if strings.HasPrefix(body, "## Changes") {
		return 0
	}
	idx := strings.Index(body, "\n## Changes")
	if idx >= 0 {
		return idx + 1 // point to the '#', not the '\n'
	}
	return -1
}

// ValidatePRFlags checks mutual exclusivity of pr_number and draft.
func ValidatePRFlags(prNumber int, draft bool) error {
	if prNumber > 0 && draft {
		return errors.New("--pr and --draft are mutually exclusive: --draft creates a new PR, --pr appends to an existing one")
	}
	return nil
}
