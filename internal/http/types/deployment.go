package types

import "github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"

// CreateAppRequest is the HTTP request for creating an application.
type CreateAppRequest struct {
	Provider     string   `json:"provider,omitempty"`
	Cluster      string   `json:"cluster"`
	ProjectID    string   `json:"project_id"`
	AppName      string   `json:"app_name"`
	ChartRepo    string   `json:"chart_repo,omitempty"`
	ChartName    string   `json:"chart_name,omitempty"`
	ChartVersion string   `json:"chart_version,omitempty"`
	Releases     []string `json:"releases,omitempty"`
	Set          []string `json:"set,omitempty"`
	Values       string   `json:"values,omitempty"`
	AutoMerge    bool     `json:"auto_merge,omitempty"`
	PRNumber     int      `json:"pr_number,omitempty"`
	Draft        bool     `json:"draft,omitempty"`
}

// CreateAppResponse is the HTTP response after creating an application.
type CreateAppResponse struct {
	PRNumber     int      `json:"pr_number"`
	PRURL        string   `json:"pr_url"`
	BranchName   string   `json:"branch_name"`
	BaseBranch   string   `json:"base_branch"`
	FilesCreated []string `json:"files_created"`
}

// UpdateAppRequest is the HTTP request for updating application values.
type UpdateAppRequest struct {
	Provider       string   `json:"provider,omitempty"`
	Cluster        string   `json:"cluster"`
	ProjectID      string   `json:"project_id"`
	AppName        string   `json:"app_name"`
	Release        string   `json:"release,omitempty"`
	Set            []string `json:"set,omitempty"`
	Delete         []string `json:"delete,omitempty"`
	Title          string   `json:"title,omitempty"`
	SkipValidation bool     `json:"skip_validation,omitempty"`
	AutoMerge      bool     `json:"auto_merge,omitempty"`
	PRNumber       int      `json:"pr_number,omitempty"`
	Draft          bool     `json:"draft,omitempty"`
}

// ValueChangeResponse records a single file operation result.
type ValueChangeResponse struct {
	Kind     fileformat.OpKind `json:"kind"`
	Path     string            `json:"path"`
	Previous interface{}       `json:"previous"`
	New      interface{}       `json:"new"`
}

// UpdateAppResponse is the HTTP response after updating application values.
type UpdateAppResponse struct {
	PRNumber   int                   `json:"pr_number"`
	PRURL      string                `json:"pr_url"`
	BranchName string                `json:"branch_name"`
	BaseBranch string                `json:"base_branch"`
	ValuesFile string                `json:"values_file"`
	Changes    []ValueChangeResponse `json:"changes"`
}

// SyncAppRequest is the HTTP request for syncing an application.
type SyncAppRequest struct {
	Provider    string `json:"provider,omitempty"`
	Cluster     string `json:"cluster"`
	ProjectID   string `json:"project_id"`
	AppName     string `json:"app_name"`
	ArgoAppName string `json:"argo_app_name,omitempty"`
	Prune       bool   `json:"prune,omitempty"`
	DryRun      bool   `json:"dry_run,omitempty"`
}

// SyncAppResponse is the HTTP response after syncing an application.
type SyncAppResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Revision string `json:"revision"`
}

// ReleaseInfoResponse represents a Helm release within an application.
type ReleaseInfoResponse struct {
	Name         string `json:"name"`
	ChartName    string `json:"chart_name"`
	ChartRepo    string `json:"chart_repo"`
	ChartVersion string `json:"chart_version"`
	ValuesFile   string `json:"values_file"`
}

// AppSummaryResponse is a single app in the list response.
type AppSummaryResponse struct {
	Name      string                `json:"name"`
	Cluster   string                `json:"cluster"`
	Provider  string                `json:"provider"`
	ProjectID string                `json:"project_id"`
	Group     string                `json:"group"`
	Releases  []ReleaseInfoResponse `json:"releases,omitempty"`
}

// ResourceInfoResponse represents a resource file in the app directory.
type ResourceInfoResponse struct {
	Path   string `json:"path"`
	Type   string `json:"type"`
	Source string `json:"source"`
}

// GetAppDetailResponse is the HTTP response for getting application details.
type GetAppDetailResponse struct {
	Name      string                 `json:"name"`
	Cluster   string                 `json:"cluster"`
	Provider  string                 `json:"provider"`
	ProjectID string                 `json:"project_id"`
	Group     string                 `json:"group"`
	Releases  []ReleaseInfoResponse  `json:"releases"`
	Resources []ResourceInfoResponse `json:"resources,omitempty"`
}

// ListAppsResponse is the HTTP response for listing applications.
type ListAppsResponse struct {
	Apps    []AppSummaryResponse `json:"apps"`
	Total   int                  `json:"total"`
	Page    int                  `json:"page,omitempty"`
	PerPage int                  `json:"per_page,omitempty"`
}
