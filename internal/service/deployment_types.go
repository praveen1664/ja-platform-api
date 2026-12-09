package service

import "github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"

// --- List Apps ---

// ListAppsInput is the input for the ListApps operation.
type ListAppsInput struct {
	Provider  string // Cloud provider filter (e.g., "aws", "ovh") - optional
	Cluster   string // Cluster filter - optional
	ProjectID string // Project ID filter (format: "group-name") - optional
	Group     string // Business group filter - optional
	Page      int    // Page number (1-based), 0 = no pagination
	PerPage   int    // Items per page, 0 = no pagination
}

// ReleaseInfo represents a Helm release within an application.
// Maps to a helmCharts entry in kustomization.yaml.
type ReleaseInfo struct {
	Name         string `json:"name"`          // releaseName
	ChartName    string `json:"chart_name"`    // chart name
	ChartRepo    string `json:"chart_repo"`    // chart repository URL
	ChartVersion string `json:"chart_version"` // chart version
	ValuesFile   string `json:"values_file"`   // values file for this release
}

// AppSummary represents a single application in the list response.
type AppSummary struct {
	Name      string        `json:"name"`
	Cluster   string        `json:"cluster"`
	Provider  string        `json:"provider"`
	ProjectID string        `json:"project_id"`
	Group     string        `json:"group"`
	Releases  []ReleaseInfo `json:"releases,omitempty"`
}

// ListAppsOutput is the output from the ListApps operation.
type ListAppsOutput struct {
	Apps    []AppSummary `json:"apps"`
	Total   int          `json:"total"`
	Page    int          `json:"page,omitempty"`
	PerPage int          `json:"per_page,omitempty"`
}

// --- Get App ---

// GetAppDetailInput is the input for the GetAppDetail operation.
type GetAppDetailInput struct {
	Provider  string // Cloud provider (e.g., "aws", "ovh") - defaults to "aws"
	Cluster   string // Cluster name
	ProjectID string // Project ID (format: "group-name")
	AppName   string // Application name
	PRNumber  int    // Read from PR branch (0 = default branch)
}

// GetAppDetailOutput is the output from the GetAppDetail operation.
type GetAppDetailOutput struct {
	Name      string         `json:"name"`
	Cluster   string         `json:"cluster"`
	Provider  string         `json:"provider"`
	ProjectID string         `json:"project_id"`
	Group     string         `json:"group"`
	Releases  []ReleaseInfo  `json:"releases"`
	Resources []ResourceInfo `json:"resources,omitempty"`
}

// --- Create App ---

// CreateReleaseInput represents a single release in a multi-release app create.
// Format from CLI: "releaseName:chartName:chartRepo:chartVersion".
type CreateReleaseInput struct {
	ReleaseName  string
	ChartName    string
	ChartRepo    string
	ChartVersion string
}

// CreateAppInput is the input for the CreateApp operation.
// Either single-release mode (ChartRepo/ChartName/ChartVersion) or
// multi-release mode (Releases) must be used, not both.
type CreateAppInput struct {
	Provider     string               // Cloud provider (e.g., "aws", "ovh") - defaults to "aws"
	Cluster      string               // Cluster name (e.g., "apps-dev-1")
	ProjectID    string               // Project ID (format: "group-name")
	AppName      string               // Application name
	ChartRepo    string               // Helm chart repository URL (single-release mode)
	ChartName    string               // Helm chart name (single-release mode)
	ChartVersion string               // Helm chart version (single-release mode)
	Releases     []CreateReleaseInput // Parsed releases (populated by service from RawReleases)
	RawReleases  []string             // Raw "releaseName:chartName:chartRepo:chartVersion" strings from CLI/API
	Set          []string             // --set key=value pairs. For multi-release, prefix with release name: "web.replicaCount=5"
	Values       string               // Initial values.yaml content (single-release mode only)
	AutoMerge    bool                 // Auto-merge the PR when checks pass
	PRNumber     int                  // Append to existing PR (0 = create new)
	Draft        bool                 // Create PR as draft
}

// CreateAppOutput is the output from the CreateApp operation.
type CreateAppOutput struct {
	PRNumber     int      `json:"pr_number"`
	PRURL        string   `json:"pr_url"`
	BranchName   string   `json:"branch_name"`
	BaseBranch   string   `json:"base_branch"`
	FilesCreated []string `json:"files_created"`
}

// --- Update App ---

// UpdateAppInput is the input for the UpdateApp operation.
type UpdateAppInput struct {
	Provider       string   // Cloud provider (e.g., "aws", "ovh") - defaults to "aws"
	Cluster        string   // Cluster name
	ProjectID      string   // Project ID (format: "group-name")
	AppName        string   // Application name
	Release        string   // Release name (optional — required for multi-release apps)
	Set            []string // --set key=value pairs
	Delete         []string // --delete paths
	Title          string   // Custom PR title (optional)
	SkipValidation bool     // Skip Helm chart schema validation
	AutoMerge      bool     // Auto-merge the PR when checks pass
	PRNumber       int      // Append to existing PR (0 = create new)
	Draft          bool     // Create PR as draft
}

// UpdateAppOutput is the output from the UpdateApp operation.
type UpdateAppOutput struct {
	PRNumber   int                      `json:"pr_number"`
	PRURL      string                   `json:"pr_url"`
	BranchName string                   `json:"branch_name"`
	BaseBranch string                   `json:"base_branch"`
	ValuesFile string                   `json:"values_file"`
	Changes    []fileformat.ValueChange `json:"changes"`
}

// --- Sync App ---

// SyncAppInput is the input for the SyncApp operation.
type SyncAppInput struct {
	Provider    string // Cloud provider (e.g., "aws", "ovh") - defaults to "aws"
	Cluster     string // Cluster name
	ProjectID   string // Project ID (format: "group-name")
	AppName     string // Application name
	ArgoAppName string // Optional: explicit ArgoCD application name (if empty, discovered via ArgoCD API)
	Prune       bool   // Remove resources not defined in Git
	DryRun      bool   // Preview changes without applying
}

// SyncAppOutput is the output from the SyncApp operation.
type SyncAppOutput struct {
	Status   string `json:"status"`   // "syncing", "synced", "failed"
	Message  string `json:"message"`  // Human-readable status message
	Revision string `json:"revision"` // Git revision being synced to
}
