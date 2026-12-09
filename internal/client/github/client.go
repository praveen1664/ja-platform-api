package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/bradleyfalzon/ghinstallation/v2"
	"github.com/google/go-github/v79/github"
	"github.com/shurcooL/githubv4"
	"golang.org/x/oauth2"
)

// Client wraps both REST and GraphQL GitHub API clients.
type Client struct {
	client  *github.Client
	graphql *githubv4.Client
}

// NewClient creates a new GitHub client with the provided OAuth token.
func NewClient(ctx context.Context, token string) *Client {
	ts := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: token},
	)
	tc := oauth2.NewClient(ctx, ts)
	return &Client{
		client:  github.NewClient(tc),
		graphql: githubv4.NewClient(tc),
	}
}

// NewClientFromAppKey creates a new GitHub client authenticated as a GitHub App installation.
// privateKey is the PEM-encoded private key content (not a file path).
func NewClientFromAppKey(appID, installationID int64, privateKey []byte) (*Client, error) {
	itr, err := ghinstallation.New(http.DefaultTransport, appID, installationID, privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create installation transport from key: %w", err)
	}

	httpClient := &http.Client{Transport: itr}
	return &Client{
		client:  github.NewClient(httpClient),
		graphql: githubv4.NewClient(httpClient),
	}, nil
}

// CheckRateLimit checks the current rate limit status.
func (c *Client) CheckRateLimit(ctx context.Context) (*github.Rate, error) {
	limits, _, err := c.client.RateLimit.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get rate limits: %w", err)
	}
	return limits.Core, nil
}

// GetRepository retrieves repository information.
func (c *Client) GetRepository(ctx context.Context, owner, repo string) (*github.Repository, error) {
	r, _, err := c.client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return nil, fmt.Errorf("failed to get repository: %w", err)
	}
	return r, nil
}
