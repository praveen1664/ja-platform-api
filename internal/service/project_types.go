package service

// UpdateProjectConfigInput is the input for UpdateConfig.
type UpdateProjectConfigInput struct {
	ID          string
	FilePath    string
	Content     string
	Set         []string
	Delete      []string
	Title       string
	Description string
	PRNumber    int
	Draft       bool
}

// GetProjectConfigInput is the input for GetConfig.
type GetProjectConfigInput struct {
	ID       string
	PRNumber int
}

// ListProjectPullRequestsInput is the input for ListProjectPullRequests operation.
type ListProjectPullRequestsInput struct {
	ProjectID string // Project ID
}

// ListProjectPullRequestsOutput is the output from ListProjectPullRequests operation.
type ListProjectPullRequestsOutput struct {
	PullRequests []PullRequestRef
	Total        int
}
