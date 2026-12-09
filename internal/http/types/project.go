package types

import "github.com/justadvancetechnology/ja-platform-api/internal/service"

// ListProjectPullRequestsResponse is the response for listing project pull requests.
type ListProjectPullRequestsResponse struct {
	PullRequests []service.PullRequestRef `json:"pull_requests"`
	Total        int                      `json:"total"`
}
