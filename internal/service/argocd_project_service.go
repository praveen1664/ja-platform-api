// Package service implements the business logic between the handlers and the GitOps
// repositories: deployments, projects, secrets, releases and diagnostics.
package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// Project codes are grouped in threes: ABC, ABC-DEF, ABC-DEF-GHI.
const (
	codeGroupSize = 3
	twoCodeGroups = 6
)

// ArgoCDProjectServiceInterface defines operations for creating ArgoCD projects.
type ArgoCDProjectServiceInterface interface {
	CreateProject(ctx context.Context, input CreateArgoCDProjectInput) (*CreateArgoCDProjectOutput, error)
}

// ArgoCDProjectService handles ArgoCD project creation.
type ArgoCDProjectService struct {
	github     GitHubServiceInterface
	gitOpsRepo types.RepoRef
	validator  *util.SchemaValidator
	logger     zerolog.Logger
}

// NewArgoCDProjectService creates a new ArgoCD project service.
// schemaContent is the raw JSON Schema used for request validation.
func NewArgoCDProjectService(gh GitHubServiceInterface, gitOpsRepo types.RepoRef, schemaContent []byte) (ArgoCDProjectServiceInterface, error) {
	validator, err := util.NewSchemaValidatorFromContent(schemaContent)
	if err != nil {
		return nil, fmt.Errorf("failed to create schema validator: %w", err)
	}
	return &ArgoCDProjectService{
		github:     gh,
		gitOpsRepo: gitOpsRepo,
		validator:  validator,
		logger:     log.With().Str("service", "argocd_project").Logger(),
	}, nil
}

// ValidProviderClusters defines which clusters are valid for each provider.
var ValidProviderClusters = map[string]map[string]bool{
	"aws": {
		"apps-dev-1":     true,
		"apps-staging-1": true,
		"apps-prod-1":    true,
		"tools-prod-1":   true,
	},
	"ovh": {
		"apps-dev-1":     true,
		"apps-staging-1": true,
		"apps-prod-1":    true,
		"tools-prod-1":   true,
	},
}

// parseProviderClusters converts flat "provider_cluster" strings (e.g. "aws_apps-dev-1")
// into a map[string][]string grouped by provider. It validates each entry against
// ValidProviderClusters.
func parseProviderClusters(pairs []string) (map[string][]string, error) {
	result := make(map[string][]string)
	for _, pair := range pairs {
		idx := strings.Index(pair, "_")
		if idx < 0 {
			return nil, fmt.Errorf("invalid provider_cluster format %q: expected provider_cluster (e.g. aws_apps-dev-1)", pair)
		}
		provider := pair[:idx]
		cluster := pair[idx+1:]

		clusters, ok := ValidProviderClusters[provider]
		if !ok {
			return nil, fmt.Errorf("unknown provider %q in %q", provider, pair)
		}
		if !clusters[cluster] {
			return nil, fmt.Errorf("unknown cluster %q for provider %q in %q", cluster, provider, pair)
		}
		result[provider] = append(result[provider], cluster)
	}
	return result, nil
}

// deriveGroupFromProject extracts the group (first underscore-separated component)
// e.g., "ja_platform" → "ja", "ja" → "ja".
func deriveGroupFromProject(project string) string {
	if idx := strings.Index(project, "_"); idx > 0 {
		return project[:idx]
	}
	return project
}

// projectToNamespacePrefix converts project ID to namespace-safe prefix
// e.g., "ja_platform" → "ja-platform", "ja" → "ja".
func projectToNamespacePrefix(project string) string {
	return strings.ReplaceAll(project, "_", "-")
}

func (svc *ArgoCDProjectService) validateInput(input CreateArgoCDProjectInput) error {
	// Convert to a map for JSON Schema validation
	data := map[string]interface{}{
		"provider_clusters": input.ProviderClusters,
		"project":           input.Project,
		"app":               input.App,
		"project_code":      input.ProjectCode,
	}
	return svc.validator.Validate(data)
}

// normalizeProjectCode converts project code to lowercase and removes dashes
// e.g. "JATPROJ111" -> "jatproj111", "JAT-PROJ-111" -> "jatproj111".
func normalizeProjectCode(code string) string {
	return strings.ToLower(strings.ReplaceAll(code, "-", ""))
}

// formatProjectCodeLabel inserts dashes at positions 3 and 6 and uppercases
// e.g. "jatproj81" -> "JAT-PRO-J81".
func formatProjectCodeLabel(code string) string {
	var result string
	switch {
	case len(code) <= codeGroupSize:
		result = code
	case len(code) <= twoCodeGroups:
		result = code[:codeGroupSize] + "-" + code[codeGroupSize:]
	default:
		result = code[:codeGroupSize] + "-" + code[codeGroupSize:twoCodeGroups] + "-" + code[twoCodeGroups:]
	}
	return strings.ToUpper(result)
}

type clusterNames struct {
	Dev     string
	Staging string
	Prod    string
}

func getClusterNames(provider string) clusterNames {
	switch provider {
	case "aws":
		return clusterNames{
			Dev:     "eks-jatproj81-apps-dev-euwe1-1",
			Staging: "eks-jatproj81-apps-staging-euwe1-1",
			Prod:    "eks-jatproj81-apps-prod-euwe1-1",
		}
	case "ovh":
		return clusterNames{
			Dev:     "ovh-jatproj81-apps-dev-fr-1",
			Staging: "ovh-jatproj81-apps-staging-fr-1",
			Prod:    "ovh-jatproj81-apps-prod-fr-1",
		}
	default:
		return clusterNames{}
	}
}

// ArgoDestinationName translates a public cluster name (e.g. "apps-staging-1") and
// provider into the ArgoCD spec.destination.name used internally (e.g. "eks-jatproj81-apps-staging-euwe1-1").
// Returns the input cluster unchanged if no mapping is found.
func ArgoDestinationName(provider, cluster string) string {
	cn := getClusterNames(provider)
	switch cluster {
	case "apps-dev-1":
		return cn.Dev
	case "apps-staging-1":
		return cn.Staging
	case "apps-prod-1":
		return cn.Prod
	case "tools-prod-1":
		return "in-cluster"
	}
	return cluster
}

func getIdentityIDAndEnvSlug(cluster string) (identityID, envSlug string) {
	switch cluster {
	case "apps-dev-1":
		return "47f1be64-7f5d-4360-bbaf-2ffbbfe2ac78", "dev"
	case "apps-staging-1":
		return "2ee5b5fb-fcb6-4b41-a97d-8e63f62ea506", "staging"
	case "apps-prod-1", "tools-prod-1":
		return "bba27dda-14f8-4287-a5e4-8179b21e6553", "prod"
	default:
		return "", ""
	}
}

func generateAppProject(ns, group string) string {
	return fmt.Sprintf(`---
apiVersion: argoproj.io/v1alpha1
kind: AppProject
metadata:
  annotations:
    argocd.argoproj.io/sync-options: PruneLast=true
    argocd.argoproj.io/sync-wave: "-2"
  name: %[1]s
  namespace: argocd
spec:
  clusterResourceWhitelist:
  - group: '*'
    kind: '*'
  description: %[1]s project
  destinations:
  - namespace: '%[1]s'
    server: '*'
  namespaceResourceWhitelist:
  - group: '*'
    kind: '*'
  sourceRepos:
  - '*'
  roles:
    - name: admin
      description: Admin privileges to manage applications
      policies:
        - p, proj:%[1]s:admin, applications, *, %[1]s/*, allow
        - p, proj:%[1]s:admin, logs, get, %[1]s/*, allow
        - p, proj:%[1]s:admin, exec, create, %[1]s/*, allow
      groups:
        - role_%[2]s_devops
        - role_ja_bros
    - name: developer
      description: Developer privileges to manage dev applications
      policies:
        - p, proj:%[1]s:developer, applications, get, %[1]s/*-dev-*, allow
        - p, proj:%[1]s:developer, logs, get, %[1]s/*-dev-*, allow
        - p, proj:%[1]s:developer, exec, create, %[1]s/*-dev-*, allow
      groups:
        - role_%[2]s_developer
`, ns, group)
}

func generateApplicationSet(provider, ns, projectCode string, clusters []string) string {
	cn := getClusterNames(provider)

	// Build generators
	var generators strings.Builder

	// Always include dev, staging, prod generators
	fmt.Fprintf(&generators, `    - git:
        repoURL: https://github.com/justadvancetechnology/argocd.git
        revision: main
        directories:
          - path: %s/clusters/apps-dev-1/%s/*
        values:
          clusterName: "%s"
          clusterAlias: "apps-dev-1"
    - git:
        repoURL: https://github.com/justadvancetechnology/argocd.git
        revision: main
        directories:
          - path: %s/clusters/apps-staging-1/%s/*
        values:
          clusterName: "%s"
          clusterAlias: "apps-stg-1"
    - git:
        repoURL: https://github.com/justadvancetechnology/argocd.git
        revision: main
        directories:
          - path: %s/clusters/apps-prod-1/%s/*
        values:
          clusterName: "%s"
          clusterAlias: "apps-prd-1"`,
		provider, ns, cn.Dev,
		provider, ns, cn.Staging,
		provider, ns, cn.Prod,
	)

	// tools-prod-1 generator — clusterName is "in-cluster" (the ArgoCD
	// server itself runs on this cluster).
	for _, c := range clusters {
		if c == "tools-prod-1" {
			fmt.Fprintf(&generators, `
    - git:
        repoURL: https://github.com/justadvancetechnology/argocd.git
        revision: main
        directories:
          - path: %s/clusters/tools-prod-1/%s/*
        values:
          clusterName: "in-cluster"
          clusterAlias: "tools-prd-1"`,
				provider, ns,
			)
			break
		}
	}

	return fmt.Sprintf(`---
apiVersion: argoproj.io/v1alpha1
kind: ApplicationSet
metadata:
  name: %[1]s
  namespace: argocd
  annotations:
    argocd.argoproj.io/sync-wave: "0"
spec:
  goTemplate: true
  goTemplateOptions: [ "missingkey=error" ]
  generators:
%[2]s

  template:
    metadata:
      name: "{{ .values.clusterAlias }}-%[3]s-{{ .path.basename }}"
      namespace: argocd
    spec:
      project: "%[1]s"
      source:
        repoURL: https://github.com/justadvancetechnology/argocd.git
        targetRevision: main
        path: "{{.path.path}}"
      destination:
        name: "{{ .values.clusterName }}"
        namespace: "%[1]s"
      syncPolicy:
        automated:
          allowEmpty: false
          selfHeal: true
          prune: true
        syncOptions:
          - CreateNamespace=true
          - ApplyOutOfSyncOnly=true
          - ServerSideApply=true
          - PruneLast=true
        retry:
          limit: 3
          backoff:
            duration: 5s
            factor: 2
            maxDuration: 3m
  syncPolicy:
    applicationsSync: create-update
    preserveResourcesOnDeletion: false
`, ns, generators.String(), projectCode)
}

func generateNamespace(ns, group, project, projectCodeLabel string) string {
	return fmt.Sprintf(`---
apiVersion: v1
kind: Namespace
metadata:
  name: %s
  labels:
    group: %s
    project: %s
    ProjectCode: %s
`, ns, group, project, projectCodeLabel)
}

func generateArtifactorySecret(provider, ns, group, cluster string) string {
	identityID, envSlug := getIdentityIDAndEnvSlug(cluster)

	base := fmt.Sprintf(`---
apiVersion: secrets.infisical.com/v1alpha1
kind: InfisicalSecret
metadata:
  name: artifactory-secret
  namespace: %s
spec:
  resyncInterval: 60
  authentication:
`, ns)

	var auth string
	if provider == "ovh" {
		auth = `    universalAuth:
      credentialsRef:
          secretName: universal-auth-credentials
          secretNamespace: infisical
`
	} else {
		auth = fmt.Sprintf(`    awsIamAuth:
      identityId: %s
`, identityID)
	}

	rest := fmt.Sprintf(`      secretsScope:
        projectSlug: %s
        envSlug: %s
        secretsPath: "/artifactory/viewer/docker"
        recursive: true
  managedKubeSecretReferences:
    - secretName: artifactory-secret
      secretNamespace: %s
      creationPolicy: Owner
      secretType: kubernetes.io/dockerconfigjson
`, group, envSlug, ns)

	return base + auth + rest
}

// CreateProject creates ArgoCD project bkiloplate files, commits them to a branch, and opens a PR.
func (svc *ArgoCDProjectService) CreateProject(ctx context.Context, input CreateArgoCDProjectInput) (output *CreateArgoCDProjectOutput, err error) {
	if flagsErr := prutil.ValidatePRFlags(input.PRNumber, input.Draft); flagsErr != nil {
		return nil, flagsErr
	}

	if !svc.github.IsRepoAllowed(svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo) {
		return nil, types.ErrRepoNotAllowed
	}

	if validateErr := svc.validateInput(input); validateErr != nil {
		return nil, validateErr
	}

	// Parse flat provider_cluster pairs into a grouped map
	providerClusters, err := parseProviderClusters(input.ProviderClusters)
	if err != nil {
		return nil, fmt.Errorf("invalid provider_clusters: %w", err)
	}

	// Normalize project code
	projectCode := normalizeProjectCode(input.ProjectCode)
	projectCodeLabel := formatProjectCodeLabel(projectCode)

	// Derive group and namespace from project
	group := deriveGroupFromProject(input.Project)
	project := projectToNamespacePrefix(input.Project)
	ns := project + "-" + input.App

	// Resolve branch (existing PR or new branch)
	newBranchName := ""
	if input.PRNumber == 0 {
		randomID := util.GenerateRandomID()
		newBranchName = fmt.Sprintf("platform/create/%s/%s", ns, randomID)
	}
	branch, baseBranch, cleanup, resolveErr := prutil.ResolveBranch(
		ctx, svc.github,
		svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo,
		input.PRNumber, newBranchName,
	)
	if resolveErr != nil {
		return nil, resolveErr
	}
	defer func() {
		if err != nil {
			cleanup()
		}
	}()

	// Collect providers for logging
	providers := make([]string, 0, len(providerClusters))
	for p := range providerClusters {
		providers = append(providers, p)
	}
	sort.Strings(providers)

	svc.logger.Info().
		Str("owner", svc.gitOpsRepo.Owner).
		Str("repo", svc.gitOpsRepo.Repo).
		Str("branch", branch).
		Str("group", group).
		Str("project", input.Project).
		Str("app", input.App).
		Str("project_code", projectCode).
		Interface("provider_clusters", providerClusters).
		Msg("Creating ArgoCD project")

	// Collect all files to create in a single commit via the Git Trees API.
	// This replaces N sequential API calls with a single batch operation.
	var files []github.NewFileEntry
	var filesCreated []string

	for _, provider := range providers {
		clusters := providerClusters[provider]

		// 1. Project-level files (per provider)
		appProjectPath := fmt.Sprintf("%s/projects/%s/app-project.yaml", provider, ns)
		files = append(files, github.NewFileEntry{Path: appProjectPath, Content: generateAppProject(ns, group)})

		applicationSetPath := fmt.Sprintf("%s/projects/%s/application-set.yaml", provider, ns)
		files = append(files, github.NewFileEntry{Path: applicationSetPath, Content: generateApplicationSet(provider, ns, projectCode, clusters)})

		// 2. Per-cluster files (only for this provider's clusters)
		for _, cluster := range clusters {
			namespacePath := fmt.Sprintf("%s/clusters/%s/%s/namespaces-config/namespace.yaml", provider, cluster, ns)
			files = append(files, github.NewFileEntry{Path: namespacePath, Content: generateNamespace(ns, group, project, projectCodeLabel)})

			artifactoryPath := fmt.Sprintf("%s/clusters/%s/%s/namespaces-config/artifactory-secret.yaml", provider, cluster, ns)
			files = append(files, github.NewFileEntry{Path: artifactoryPath, Content: generateArtifactorySecret(provider, ns, group, cluster)})
		}
	}

	// Create all files in a single commit (3 API calls instead of N)
	commitMsg := commit.Message("feat", input.App, "create argocd project bkiloplate")
	if err = svc.github.CreateFilesAsCommit(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, branch, commitMsg, files); err != nil {
		return nil, fmt.Errorf("failed to create files: %w", err)
	}

	for _, f := range files {
		filesCreated = append(filesCreated, f.Path)
		svc.logger.Info().Str("path", f.Path).Msg("File created")
	}

	// Finalize: create new PR or append to existing
	prTitle := fmt.Sprintf("feat(%s): create argocd project", ns)
	summaryLine := fmt.Sprintf("Create ArgoCD project for `%s` (code: `%s`)", ns, projectCode)

	labels := []string{
		apiCreatedLabel,
		"type:project-create",
		"group:" + group,
		"project:" + project,
		"app:" + input.App,
	}
	for _, provider := range providers {
		labels = append(labels, "provider:"+provider)
	}

	var prNumber int
	var prURL string
	prNumber, prURL, err = prutil.Finalize(
		ctx, svc.github,
		svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo,
		input.PRNumber, input.Draft,
		prTitle, summaryLine, branch, baseBranch,
		labels, false,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to finalize pull request: %w", err)
	}

	svc.logger.Info().
		Int("pr_number", prNumber).
		Str("pr_url", prURL).
		Int("files_created", len(filesCreated)).
		Msg("Pull request created/updated")

	return &CreateArgoCDProjectOutput{
		PRNumber:     prNumber,
		PRURL:        prURL,
		BranchName:   branch,
		BaseBranch:   baseBranch,
		FilesCreated: filesCreated,
	}, nil
}
