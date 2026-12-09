// Package github wraps the GitHub App client used for all GitOps repository access:
// files, branches, trees and pull requests.
package github

import (
	"context"
	"fmt"

	"github.com/google/go-github/v79/github"
)

// 100 is the GitHub API maximum page size.
const branchListPageSize = 100

// ListBranches lists all branches in a repository.
func (c *Client) ListBranches(ctx context.Context, owner, repo string) ([]*github.Branch, error) {
	opts := &github.BranchListOptions{
		ListOptions: github.ListOptions{PerPage: branchListPageSize},
	}

	var allBranches []*github.Branch
	for {
		branches, resp, err := c.client.Repositories.ListBranches(ctx, owner, repo, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to list branches: %w", err)
		}
		allBranches = append(allBranches, branches...)
		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}
	return allBranches, nil
}

// GetBranch retrieves information about a specific branch.
func (c *Client) GetBranch(ctx context.Context, owner, repo, branch string) (*github.Branch, error) {
	b, _, err := c.client.Repositories.GetBranch(ctx, owner, repo, branch, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to get branch: %w", err)
	}
	return b, nil
}

// CreateBranch creates a new branch from a base branch.
func (c *Client) CreateBranch(ctx context.Context, owner, repo, baseBranch, newBranch string) error {
	// 1. Get the reference of the base branch
	baseRef, _, err := c.client.Git.GetRef(ctx, owner, repo, "refs/heads/"+baseBranch)
	if err != nil {
		return fmt.Errorf("failed to get base branch ref: %w", err)
	}

	// 2. Create a new reference for the new branch
	newRef := github.CreateRef{
		Ref: "refs/heads/" + newBranch,
		SHA: baseRef.Object.GetSHA(),
	}

	_, _, err = c.client.Git.CreateRef(ctx, owner, repo, newRef)
	if err != nil {
		return fmt.Errorf("failed to create branch: %w", err)
	}

	return nil
}
