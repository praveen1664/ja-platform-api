package domain

// K8sConfiguration represents a Kubernetes configuration in the GitOps repository.
// Configurations are organized by group and contain multiple K8s applications.
type K8sConfiguration struct {
	ID    string   `json:"id"`    // Unique configuration ID (format: "group-name", e.g., "ja-testing")
	Name  string   `json:"name"`  // Configuration name without group prefix (e.g., "testing")
	Group string   `json:"group"` // Business group (e.g., "ja")
	Apps  []K8sApp `json:"apps"`  // Applications in this configuration
}
