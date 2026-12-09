package service

import "github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"

// --- File Get (unified read) ---

// FileGetInput is the input for unified file operations (list, get-file, get-all).
type FileGetInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
	Files     []string // specific files to get content for (empty = list mode)
	All       bool     // get all files with content
	Raw       bool     // return raw file text in Content instead of flattened Values
	PRNumber  int      // read from PR branch (0 = default branch)
}

// FileGetOutput is the unified response for file operations.
type FileGetOutput struct {
	Name      string        `json:"name"`
	Cluster   string        `json:"cluster"`
	Provider  string        `json:"provider"`
	ProjectID string        `json:"project_id"`
	Group     string        `json:"group"`
	Releases  []FileRelease `json:"releases"`
	Files     []FileEntry   `json:"files"`
}

// FileRelease represents a Helm release discovered from the app.
type FileRelease struct {
	Name         string  `json:"name"`
	ChartName    string  `json:"chart_name"`
	ChartRepo    string  `json:"chart_repo"`
	ChartVersion string  `json:"chart_version"`
	ValuesFile   *string `json:"values_file"` // nullable — nil means no values file
}

// FileValue extends FlatValue with an optional source tag for Helm defaults merging.
type FileValue struct {
	Path   string      `json:"path"`
	Value  interface{} `json:"value"`
	Source string      `json:"source,omitempty"` // "override" or "default" (only for release files)
}

// FileEntry represents a file in the app directory.
type FileEntry struct {
	Path              *string     `json:"path"`                         // null for virtual release-only entries
	Type              string      `json:"type"`                         // yaml, json, toml, raw
	Source            string      `json:"source"`                       // release, resource, configmap_generator, patch, unreferenced
	Release           string      `json:"release,omitempty"`            // release name (only when source=release)
	Values            []FileValue `json:"values,omitempty"`             // flattened values (structured files)
	Content           string      `json:"content,omitempty"`            // raw content (raw files)
	DefaultsAvailable *bool       `json:"defaults_available,omitempty"` // only for release files
}

// --- File Update ---

// FileUpdateInput is the input for the unified update operation.
type FileUpdateInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
	File      string   // file to update (required)
	Set       []string // --set key=value pairs (structured files)
	Delete    []string // --delete keys (structured files)
	Content   string   // raw content replacement (raw files, mutually exclusive with Set/Delete)
	Title     string   // custom PR title
	AutoMerge bool
	PRNumber  int
	Draft     bool
}

// FileUpdateOutput is the output from the unified update operation.
type FileUpdateOutput struct {
	PRNumber   int                      `json:"pr_number"`
	PRURL      string                   `json:"pr_url"`
	BranchName string                   `json:"branch_name"`
	BaseBranch string                   `json:"base_branch"`
	Changes    []fileformat.ValueChange `json:"changes,omitempty"`
}

// --- File Create ---

// FileCreateInput is the input for the unified create operation.
type FileCreateInput struct {
	Provider      string
	Cluster       string
	ProjectID     string
	AppName       string
	File          string // file to create (required)
	Content       string // file content
	Type          string // "resource" or "configmap"
	ConfigmapName string // required if Type=configmap
	Title         string
	AutoMerge     bool
	PRNumber      int
	Draft         bool
}

// FileCreateOutput is the output from the unified create operation.
type FileCreateOutput struct {
	PRNumber     int      `json:"pr_number"`
	PRURL        string   `json:"pr_url"`
	BranchName   string   `json:"branch_name"`
	BaseBranch   string   `json:"base_branch"`
	FilesCreated []string `json:"files_created"`
}

// --- File Delete ---

// FileDeleteInput is the input for the unified delete operation.
type FileDeleteInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
	Files     []string // files to delete (one or more)
	Title     string
	AutoMerge bool
	PRNumber  int
	Draft     bool
}

// FileDeleteOutput is the output from the unified delete operation.
type FileDeleteOutput struct {
	PRNumber     int      `json:"pr_number"`
	PRURL        string   `json:"pr_url"`
	BranchName   string   `json:"branch_name"`
	BaseBranch   string   `json:"base_branch"`
	FilesDeleted []string `json:"files_deleted"`
	Warnings     []string `json:"warnings,omitempty"`
}
