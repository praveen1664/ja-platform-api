package service

// K8sAppFile represents a single file in the k8s app directory (service layer).
type K8sAppFile struct {
	Path    string // Relative path from the app directory
	Content string // File content
}

// K8sAppFileUpdate represents a file update request (service layer).
type K8sAppFileUpdate struct {
	FilePath  string // Relative file path from app directory (e.g., valuesFileName)
	Content   string // File content to write
	IsAppFile bool   // If true, this is the ArgoCD Application definition file (outside the app directory)
}

// GetAppConfigInput is the input for GetAppConfig operation.
type GetAppConfigInput struct {
	Provider  string // Cloud provider (e.g., "aws", "ovh") - defaults to "aws" if empty
	Cluster   string
	ProjectID string // Project ID in format "group-name" (e.g., "ja-testing")
	AppName   string
}

// GetAppConfigOutput is the output from GetAppConfig operation.
type GetAppConfigOutput struct {
	Provider       string       // Cloud provider (e.g., "aws")
	Cluster        string       // Cluster name (e.g., "apps-dev-1")
	Group          string       // Business group (e.g., "ja")
	Project        string       // Project name (e.g., "testing")
	ProjectID      string       // Project ID (e.g., "ja-testing")
	AppName        string       // Application name (e.g., "echo")
	Files          []K8sAppFile // All files in the app directory
	DirectoryPath  string       // Base directory path in the repository
	AppFilePath    string       // Path to the ArgoCD Application definition file (e.g., "aws/clusters/apps-dev-1/ja-platform/app-cert-manager.yaml")
	AppFileContent string       // Content of the ArgoCD Application definition file (empty if file doesn't exist)
}

// UpdateAppConfigInput is the input for UpdateAppConfig operation.
type UpdateAppConfigInput struct {
	Provider    string             // Cloud provider (e.g., "aws", "ovh") - defaults to "aws" if empty
	Cluster     string             // Cluster name (e.g., "apps-dev-1")
	ProjectID   string             // Project ID in format "group-name" (e.g., "ja-testing")
	AppName     string             // Application name (e.g., "echo")
	Files       []K8sAppFileUpdate // Files to update
	Title       string             // PR title
	Description string             // PR description
	AutoMerge   bool               // Auto-merge when checks pass
	Labels      []string           // Labels to add to the PR
}

// UpdateAppConfigOutput is the output from UpdateAppConfig operation.
type UpdateAppConfigOutput struct {
	PRNumber     int
	PRURL        string
	BranchName   string
	BaseBranch   string
	FilesUpdated []string // List of file paths that were updated
}

// ListAppPullRequestsInput is the input for ListAppPullRequests operation.
type ListAppPullRequestsInput struct {
	Provider  string // Cloud provider (e.g., "aws", "ovh") - defaults to "aws" if empty
	Cluster   string
	ProjectID string // Project ID in format "group-name" (e.g., "ja-testing")
	AppName   string
}

// ListAppPullRequestsOutput is the output from ListAppPullRequests operation.
type ListAppPullRequestsOutput struct {
	PullRequests []PullRequestRef
	Total        int
}
