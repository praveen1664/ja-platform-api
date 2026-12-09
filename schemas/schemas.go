// Package schemas provides embedded JSON schema files for API validation and documentation.
package schemas

import _ "embed"

// Write operation schemas (request body validation)

// CreateArgoCDProject is the embedded JSON schema create-argocd-project.request.schema.json.
//
//go:embed create-argocd-project.request.schema.json
var CreateArgoCDProject []byte

// UpdateK8sApp is the embedded JSON schema update-k8s-app.request.schema.json.
//
//go:embed update-k8s-app.request.schema.json
var UpdateK8sApp []byte

// UpdateProjectConfig is the embedded JSON schema update-project-config.request.schema.json.
//
//go:embed update-project-config.request.schema.json
var UpdateProjectConfig []byte

// Deployment schemas

// ListApps is the embedded JSON schema list-apps.schema.json.
//
//go:embed list-apps.schema.json
var ListApps []byte

// GetApp is the embedded JSON schema get-app.schema.json.
//
//go:embed get-app.schema.json
var GetApp []byte

// CreateApp is the embedded JSON schema create-app.request.schema.json.
//
//go:embed create-app.request.schema.json
var CreateApp []byte

// UpdateApp is the embedded JSON schema update-app.request.schema.json.
//
//go:embed update-app.request.schema.json
var UpdateApp []byte

// SyncApp is the embedded JSON schema sync-app.request.schema.json.
//
//go:embed sync-app.request.schema.json
var SyncApp []byte

// ReleaseList is the embedded JSON schema release-list.schema.json.
//
//go:embed release-list.schema.json
var ReleaseList []byte

// ReleaseGet is the embedded JSON schema release-get.schema.json.
//
//go:embed release-get.schema.json
var ReleaseGet []byte

// AppInspect is the embedded JSON schema app-inspect.schema.json.
//
//go:embed app-inspect.schema.json
var AppInspect []byte

// AppStatus is the embedded JSON schema app-status.schema.json.
//
//go:embed app-status.schema.json
var AppStatus []byte

// Diagnostics schemas

// AppPods is the embedded JSON schema app-pods.schema.json.
//
//go:embed app-pods.schema.json
var AppPods []byte

// AppEvents is the embedded JSON schema app-events.schema.json.
//
//go:embed app-events.schema.json
var AppEvents []byte

// AppDescribe is the embedded JSON schema app-describe.schema.json.
//
//go:embed app-describe.schema.json
var AppDescribe []byte

// AppLogs is the embedded JSON schema app-logs.schema.json.
//
//go:embed app-logs.schema.json
var AppLogs []byte

// ResourceList is the embedded JSON schema resource-list.schema.json.
//
//go:embed resource-list.schema.json
var ResourceList []byte

// ResourceGet is the embedded JSON schema resource-get.schema.json.
//
//go:embed resource-get.schema.json
var ResourceGet []byte

// ResourceUpdate is the embedded JSON schema resource-update.request.schema.json.
//
//go:embed resource-update.request.schema.json
var ResourceUpdate []byte

// ResourceCreate is the embedded JSON schema resource-create.request.schema.json.
//
//go:embed resource-create.request.schema.json
var ResourceCreate []byte

// PRReady is the embedded JSON schema pr-ready.request.schema.json.
//
//go:embed pr-ready.request.schema.json
var PRReady []byte

// Secrets schemas

// SecretsList is the embedded JSON schema secrets-list.schema.json.
//
//go:embed secrets-list.schema.json
var SecretsList []byte

// SecretsGet is the embedded JSON schema secrets-get.schema.json.
//
//go:embed secrets-get.schema.json
var SecretsGet []byte

// SecretsCreate is the embedded JSON schema secrets-create.request.schema.json.
//
//go:embed secrets-create.request.schema.json
var SecretsCreate []byte

// SecretsUpdate is the embedded JSON schema secrets-update.request.schema.json.
//
//go:embed secrets-update.request.schema.json
var SecretsUpdate []byte

// SecretsDelete is the embedded JSON schema secrets-delete.request.schema.json.
//
//go:embed secrets-delete.request.schema.json
var SecretsDelete []byte

// SecretsProjects is the embedded JSON schema secrets-projects.schema.json.
//
//go:embed secrets-projects.schema.json
var SecretsProjects []byte

// SecretsFolders is the embedded JSON schema secrets-folders.schema.json.
//
//go:embed secrets-folders.schema.json
var SecretsFolders []byte

// SecretsCreateFolder is the embedded JSON schema secrets-create-folder.request.schema.json.
//
//go:embed secrets-create-folder.request.schema.json
var SecretsCreateFolder []byte

// SecretsDeleteFolder is the embedded JSON schema secrets-delete-folder.request.schema.json.
//
//go:embed secrets-delete-folder.request.schema.json
var SecretsDeleteFolder []byte

// Unified file management schemas

// FileGet is the embedded JSON schema file-get.schema.json.
//
//go:embed file-get.schema.json
var FileGet []byte

// FileUpdate is the embedded JSON schema file-update.request.schema.json.
//
//go:embed file-update.request.schema.json
var FileUpdate []byte

// FileCreate is the embedded JSON schema file-create.request.schema.json.
//
//go:embed file-create.request.schema.json
var FileCreate []byte

// FileDelete is the embedded JSON schema file-delete.request.schema.json.
//
//go:embed file-delete.request.schema.json
var FileDelete []byte

// AppFind is the embedded JSON schema app-find.schema.json.
//
//go:embed app-find.schema.json
var AppFind []byte

// Read operation schemas (query + response documentation)

// ListK8sConfigurations is the embedded JSON schema list-k8s-configurations.schema.json.
//
//go:embed list-k8s-configurations.schema.json
var ListK8sConfigurations []byte

// GetK8sConfiguration is the embedded JSON schema get-k8s-configuration.schema.json.
//
//go:embed get-k8s-configuration.schema.json
var GetK8sConfiguration []byte

// ListProjects is the embedded JSON schema list-projects.schema.json.
//
//go:embed list-projects.schema.json
var ListProjects []byte

// GetProject is the embedded JSON schema get-project.schema.json.
//
//go:embed get-project.schema.json
var GetProject []byte

// GetProjectConfig is the embedded JSON schema get-project-config.schema.json.
//
//go:embed get-project-config.schema.json
var GetProjectConfig []byte

// ListProjectPullRequests is the embedded JSON schema list-project-pull-requests.schema.json.
//
//go:embed list-project-pull-requests.schema.json
var ListProjectPullRequests []byte

// GetK8sApp is the embedded JSON schema get-k8s-app.schema.json.
//
//go:embed get-k8s-app.schema.json
var GetK8sApp []byte

// ListK8sAppPullRequests is the embedded JSON schema list-k8s-app-pull-requests.schema.json.
//
//go:embed list-k8s-app-pull-requests.schema.json
var ListK8sAppPullRequests []byte

// ListPullRequests is the embedded JSON schema list-pull-requests.schema.json.
//
//go:embed list-pull-requests.schema.json
var ListPullRequests []byte

// GetPullRequest is the embedded JSON schema get-pull-request.schema.json.
//
//go:embed get-pull-request.schema.json
var GetPullRequest []byte

// GetProviderClusters is the embedded JSON schema get-provider-clusters.schema.json.
//
//go:embed get-provider-clusters.schema.json
var GetProviderClusters []byte

// GetHelmChartSchema is the embedded JSON schema get-helm-chart-schema.schema.json.
//
//go:embed get-helm-chart-schema.schema.json
var GetHelmChartSchema []byte

// RBAC schemas

// RBACPolicy is the embedded JSON schema rbac-policy.schema.json.
//
//go:embed rbac-policy.schema.json
var RBACPolicy []byte

// Skills schemas

// ListSkills is the embedded JSON schema list-skills.schema.json.
//
//go:embed list-skills.schema.json
var ListSkills []byte

// GetSkill is the embedded JSON schema get-skill.schema.json.
//
//go:embed get-skill.schema.json
var GetSkill []byte

// Identity schemas

// Me is the embedded JSON schema me.schema.json.
//
//go:embed me.schema.json
var Me []byte

// Notion schemas

// GetNotionPage is the embedded JSON schema get-notion-page.schema.json.
//
//go:embed get-notion-page.schema.json
var GetNotionPage []byte

// All returns all schema files keyed by their $id.
func All() map[string][]byte {
	return map[string][]byte{
		// Write schemas
		"create-argocd-project": CreateArgoCDProject,
		"argocd-project":        CreateArgoCDProject, // backward-compatible alias used by frontend
		"update-k8s-app":        UpdateK8sApp,
		"update-project-config": UpdateProjectConfig,
		// Read schemas
		"list-k8s-configurations":    ListK8sConfigurations,
		"get-k8s-configuration":      GetK8sConfiguration,
		"list-projects":              ListProjects,
		"get-project":                GetProject,
		"get-project-config":         GetProjectConfig,
		"list-project-pull-requests": ListProjectPullRequests,
		"get-k8s-app":                GetK8sApp,
		"list-k8s-app-pull-requests": ListK8sAppPullRequests,
		"list-pull-requests":         ListPullRequests,
		"get-pull-request":           GetPullRequest,
		"get-provider-clusters":      GetProviderClusters,
		"get-helm-chart-schema":      GetHelmChartSchema,
		// Deployment schemas
		"list-apps":       ListApps,
		"get-app":         GetApp,
		"create-app":      CreateApp,
		"update-app":      UpdateApp,
		"sync-app":        SyncApp,
		"release-list":    ReleaseList,
		"release-get":     ReleaseGet,
		"app-inspect":     AppInspect,
		"app-status":      AppStatus,
		"resource-list":   ResourceList,
		"resource-get":    ResourceGet,
		"resource-update": ResourceUpdate,
		"resource-create": ResourceCreate,
		"pr-ready":        PRReady,
		"file-get":        FileGet,
		"file-update":     FileUpdate,
		"file-create":     FileCreate,
		"file-delete":     FileDelete,
		"app-find":        AppFind,
		// Diagnostics schemas
		"app-pods":     AppPods,
		"app-events":   AppEvents,
		"app-describe": AppDescribe,
		"app-logs":     AppLogs,
		// Secrets schemas
		"secrets-list":          SecretsList,
		"secrets-get":           SecretsGet,
		"secrets-create":        SecretsCreate,
		"secrets-update":        SecretsUpdate,
		"secrets-delete":        SecretsDelete,
		"secrets-projects":      SecretsProjects,
		"secrets-folders":       SecretsFolders,
		"secrets-create-folder": SecretsCreateFolder,
		"secrets-delete-folder": SecretsDeleteFolder,
		// RBAC schemas
		"rbac-policy": RBACPolicy,
		// Skills schemas
		"list-skills": ListSkills,
		"get-skill":   GetSkill,
		// Identity schemas
		"me": Me,
		// Notion schemas
		"get-notion-page": GetNotionPage,
	}
}
