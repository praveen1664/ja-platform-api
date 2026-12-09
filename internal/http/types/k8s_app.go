package types

import "github.com/justadvancetechnology/ja-platform-api/internal/service"

// K8sAppFileUpdate represents a file update request.
type K8sAppFileUpdate struct {
	FilePath  string `json:"file_path"`             // Relative file path from app directory (e.g., "values.yaml")
	Content   string `json:"content"`               // File content to write
	IsAppFile bool   `json:"is_app_file,omitempty"` // If true, this is the ArgoCD Application definition file (outside the app directory)
}

// UpdateK8sAppRequest is the request to update k8s app configuration files.
type UpdateK8sAppRequest struct {
	Provider    string             `json:"provider,omitempty"`    // Cloud provider (e.g., "aws", "ovh") - defaults to "aws"
	Cluster     string             `json:"cluster"`               // Cluster name (e.g., "apps-dev-1")
	ProjectID   string             `json:"project_id"`            // Project ID (e.g., "ja-testing")
	AppName     string             `json:"app_name"`              // Application name (e.g., "echo")
	Files       []K8sAppFileUpdate `json:"files"`                 // Files to update
	Title       string             `json:"title"`                 // PR title
	Description string             `json:"description,omitempty"` // PR description
	AutoMerge   bool               `json:"auto_merge,omitempty"`  // Auto-merge when checks pass
	Labels      []string           `json:"labels,omitempty"`      // Labels to add to the PR
}

// K8sAppFile represents a single file in the k8s app directory.
type K8sAppFile struct {
	Path    string `json:"path"`    // Relative path from the app directory
	Content string `json:"content"` // File content
}

// GetK8sAppResponse is the response when getting a k8s app configuration.
type GetK8sAppResponse struct {
	Provider       string       `json:"provider"`         // Cloud provider (e.g., "aws")
	Cluster        string       `json:"cluster"`          // Cluster name (e.g., "apps-dev-1")
	Group          string       `json:"group"`            // Business group (e.g., "ja")
	Project        string       `json:"project"`          // Project name (e.g., "testing")
	ProjectID      string       `json:"project_id"`       // Project ID (e.g., "ja-testing")
	AppName        string       `json:"app_name"`         // Application name (e.g., "echo")
	Files          []K8sAppFile `json:"files"`            // All files in the app directory
	DirectoryPath  string       `json:"directory_path"`   // Base directory path in the repository
	AppFilePath    string       `json:"app_file_path"`    // Path to the ArgoCD Application definition file
	AppFileContent string       `json:"app_file_content"` // Content of the ArgoCD Application definition file (empty if file doesn't exist)
}

// UpdateK8sAppResponse is the response when updating a k8s app configuration.
type UpdateK8sAppResponse struct {
	PRNumber     int      `json:"pr_number"`
	PRURL        string   `json:"pr_url"`
	BranchName   string   `json:"branch_name"`
	BaseBranch   string   `json:"base_branch"`
	FilesUpdated []string `json:"files_updated"` // List of file paths that were updated
}

// ListK8sAppPullRequestsResponse is the response for listing K8s app pull requests.
type ListK8sAppPullRequestsResponse struct {
	PullRequests []service.PullRequestRef `json:"pull_requests"`
	Total        int                      `json:"total"`
}
