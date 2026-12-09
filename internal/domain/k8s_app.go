// Package domain holds the core entities shared across the handler, service and
// repository layers.
package domain

// K8sApp represents a Kubernetes application deployment.
// Each app is deployed to a specific cluster on a cloud provider.
type K8sApp struct {
	Name        string `json:"name"`          // Application name (e.g., "echo")
	Cluster     string `json:"cluster"`       // Cluster name (e.g., "apps-dev-1")
	Provider    string `json:"provider"`      // Cloud provider (e.g., "aws", "gcp")
	AppFilePath string `json:"app_file_path"` // Path to the ArgoCD Application definition file (e.g., "aws/clusters/apps-dev-1/ja-platform/app-cert-manager.yaml")
}
