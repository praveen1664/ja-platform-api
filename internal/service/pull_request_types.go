package service

import "time"

// CheckResult captures a single check outcome.
type CheckResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

// PullRequestStatus represents a stateless view of a pull request.
type PullRequestStatus struct {
	Owner               string        `json:"owner"`
	Repo                string        `json:"repo"`
	Number              int           `json:"number"`
	Title               string        `json:"title"`
	Author              string        `json:"author"`
	URL                 string        `json:"url"`
	State               string        `json:"state"`
	Draft               bool          `json:"draft"`
	MergeableState      string        `json:"mergeable_state,omitempty"`
	Branch              string        `json:"branch"`
	Labels              []string      `json:"labels"`
	Reviewers           []string      `json:"reviewers"`
	OverallCheckStatus  string        `json:"overall_check_status"`
	Checks              []CheckResult `json:"checks,omitempty"`
	NeedsAssistance     bool          `json:"needs_assistance"`
	UpdatedAt           time.Time     `json:"updated_at"`
	RequiredChecksState string        `json:"required_checks_state,omitempty"`
}

// ListPullRequestsInput contains filter criteria for listing pull requests.
type ListPullRequestsInput struct {
	// Repository specification
	Owner string // Repository owner (if not specified, uses default gitOpsRepo)
	Repo  string // Repository name (if not specified, uses default gitOpsRepo)

	// Label filters
	Group    string // Filter by group label (e.g., "ja")
	Project  string // Filter by project label (e.g., "testing")
	App      string // Filter by app label (e.g., "echo")
	Provider string // Filter by provider label (e.g., "aws")
	Cluster  string // Filter by cluster label (e.g., "apps-dev-1")
	State    string // Filter by state: "open", "closed", "all" (default: "open")
}

// GetPullRequestStatusInput is the input for GetPullRequestStatus operation.
type GetPullRequestStatusInput struct {
	Owner  string // Repository owner (optional, uses default if empty)
	Repo   string // Repository name (optional, uses default if empty)
	Number int    // PR number
}

// MarkPullRequestReadyInput is the input for MarkPullRequestReady.
type MarkPullRequestReadyInput struct {
	Owner  string
	Repo   string
	Number int
}
