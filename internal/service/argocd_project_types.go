package service

// CreateArgoCDProjectInput contains the input for creating a new ArgoCD project.
type CreateArgoCDProjectInput struct {
	ProviderClusters []string `json:"provider_clusters"`
	Project          string   `json:"project"`
	App              string   `json:"app"`
	ProjectCode      string   `json:"project_code"`
	PRNumber         int      `json:"pr_number,omitempty"`
	Draft            bool     `json:"draft,omitempty"`
}

// CreateArgoCDProjectOutput contains the result of creating a new ArgoCD project.
type CreateArgoCDProjectOutput struct {
	PRNumber     int      `json:"pr_number"`
	PRURL        string   `json:"pr_url"`
	BranchName   string   `json:"branch_name"`
	BaseBranch   string   `json:"base_branch"`
	FilesCreated []string `json:"files_created"`
}
