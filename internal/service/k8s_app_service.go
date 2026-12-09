package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// K8sAppServiceInterface defines the operations exposed by K8sAppService for handlers.
type K8sAppServiceInterface interface {
	GetAppConfig(ctx context.Context, input GetAppConfigInput) (*GetAppConfigOutput, error)
	UpdateAppConfig(ctx context.Context, input UpdateAppConfigInput) (*UpdateAppConfigOutput, error)
	ListAppPullRequests(ctx context.Context, input ListAppPullRequestsInput) (*ListAppPullRequestsOutput, error)
}

// K8sAppService handles Kubernetes application configuration operations.
type K8sAppService struct {
	github           GitHubServiceInterface
	gitOpsRepo       types.RepoRef
	validator        *util.SchemaValidator
	helmChartService HelmChartServiceInterface
	logger           zerolog.Logger
}

// buildBranchName creates a branch name in the format: platform/{project-id}/{app}/{random-id}.
func (svc *K8sAppService) buildBranchName(projectID, appName string) string {
	randomID := util.GenerateRandomID()
	return fmt.Sprintf("platform/%s/%s/%s", projectID, appName, randomID)
}

// NewK8sAppService creates a new K8s app service.
// schemaContent is the raw JSON Schema used for request validation.
// helmChartService is optional — if provided, values files are validated against the chart's schema.
func NewK8sAppService(github GitHubServiceInterface, gitOpsRepo types.RepoRef, schemaContent []byte, helmChartService HelmChartServiceInterface) K8sAppServiceInterface {
	validator, err := util.NewSchemaValidatorFromContent(schemaContent)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create K8s app schema validator")
	}
	return &K8sAppService{
		github:           github,
		gitOpsRepo:       gitOpsRepo,
		validator:        validator,
		helmChartService: helmChartService,
		logger:           log.With().Str("service", "k8s_app").Logger(),
	}
}

// buildFilePath constructs the path to the app directory based on provider, cluster, project ID, and app name
// Format: /{provider}/clusters/{cluster}/{project-id}/{appName}.
func (svc *K8sAppService) buildFilePath(provider, cluster, projectID, appName string) string {
	if provider == "" {
		provider = "aws" // default provider
	}
	return fmt.Sprintf("%s/clusters/%s/%s/%s", provider, cluster, projectID, appName)
}

// buildAppFilePath constructs the path to the ArgoCD Application definition file
// Format: {provider}/clusters/{cluster}/{project-id}/app-{appName}.yaml.
func (svc *K8sAppService) buildAppFilePath(provider, cluster, projectID, appName string) string {
	if provider == "" {
		provider = "aws" // default provider
	}
	return fmt.Sprintf("%s/clusters/%s/%s/app-%s.yaml", provider, cluster, projectID, appName)
}

// GetAppConfig reads all files in the k8s app directory from the main branch.
func (svc *K8sAppService) GetAppConfig(ctx context.Context, input GetAppConfigInput) (*GetAppConfigOutput, error) {
	if !svc.github.IsRepoAllowed(svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo) {
		return nil, types.ErrRepoNotAllowed
	}

	// Get repository to determine default branch
	r, err := svc.github.GetRepository(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo)
	if err != nil {
		return nil, fmt.Errorf("failed to get repository: %w", err)
	}
	mainBranch := r.GetDefaultBranch()
	if mainBranch == "" {
		return nil, errors.New("repository default branch is empty")
	}

	dirPath := svc.buildFilePath(input.Provider, input.Cluster, input.ProjectID, input.AppName)

	// List all files in the directory
	fileInfos, err := svc.github.ListDirectoryFiles(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, dirPath, mainBranch)
	if err != nil {
		return nil, fmt.Errorf("failed to list directory %s: %w", dirPath, err)
	}

	// Convert to service layer format and extract relative paths
	files := make([]K8sAppFile, 0, len(fileInfos))
	for _, fileInfo := range fileInfos {
		// Make path relative to the app directory
		relativePath := strings.TrimPrefix(fileInfo.Path, dirPath+"/")

		files = append(files, K8sAppFile{
			Path:    relativePath,
			Content: fileInfo.Content,
		})
	}

	svc.logger.Info().
		Str("owner", svc.gitOpsRepo.Owner).
		Str("repo", svc.gitOpsRepo.Repo).
		Str("dir_path", dirPath).
		Str("branch", mainBranch).
		Int("file_count", len(files)).
		Msg("Successfully read k8s app config")

	// Extract metadata from path and project ID using ArgoCD path utilities
	provider := util.ArgoCD.ExtractProvider(dirPath)
	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	project := util.ArgoCD.ExtractProject(input.ProjectID)

	// Build the app file path (ArgoCD Application definition) and fetch its content
	appFilePath := svc.buildAppFilePath(input.Provider, input.Cluster, input.ProjectID, input.AppName)
	var appFileContent string

	// Try to get the app file content
	content, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, appFilePath, mainBranch)
	if err != nil {
		// File doesn't exist, clear the path and content
		svc.logger.Debug().
			Str("app_file_path", appFilePath).
			Msg("App definition file not found, returning empty path")
		appFilePath = ""
		appFileContent = ""
	} else {
		appFileContent = content
		svc.logger.Debug().
			Str("app_file_path", appFilePath).
			Int("content_length", len(content)).
			Msg("App definition file found")
	}

	return &GetAppConfigOutput{
		Provider:       provider,
		Cluster:        input.Cluster,
		Group:          group,
		Project:        project,
		ProjectID:      input.ProjectID,
		AppName:        input.AppName,
		Files:          files,
		DirectoryPath:  dirPath,
		AppFilePath:    appFilePath,
		AppFileContent: appFileContent,
	}, nil
}

// UpdateAppConfig updates k8s app configuration files by creating a branch and PR.
func (svc *K8sAppService) UpdateAppConfig(ctx context.Context, input UpdateAppConfigInput) (*UpdateAppConfigOutput, error) {
	if !svc.github.IsRepoAllowed(svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo) {
		return nil, types.ErrRepoNotAllowed
	}

	// Validate input
	if err := svc.validateUpdateInput(input); err != nil {
		return nil, err
	}

	// Validate values files against Helm chart schema (best-effort)
	if svc.helmChartService != nil {
		if err := svc.validateValuesAgainstChartSchema(ctx, input); err != nil {
			return nil, err
		}
	}

	// Generate branch name in format: platform/{project-id}/{app}/{random-id}
	branch := svc.buildBranchName(input.ProjectID, input.AppName)

	// Get repository to determine default branch
	r, err := svc.github.GetRepository(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo)
	if err != nil {
		return nil, fmt.Errorf("failed to get repository: %w", err)
	}
	baseBranch := r.GetDefaultBranch()
	if baseBranch == "" {
		return nil, errors.New("repository default branch is empty")
	}

	// Build the app directory path
	appDir := svc.buildFilePath(input.Provider, input.Cluster, input.ProjectID, input.AppName)

	svc.logger.Info().
		Str("owner", svc.gitOpsRepo.Owner).
		Str("repo", svc.gitOpsRepo.Repo).
		Str("branch", branch).
		Str("base_branch", baseBranch).
		Str("app_dir", appDir).
		Int("file_count", len(input.Files)).
		Msg("Starting k8s app config update")

	// Create branch from main
	if branchErr := svc.github.CreateBranch(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, baseBranch, branch); branchErr != nil {
		return nil, fmt.Errorf("failed to create branch: %w", branchErr)
	}
	branchCreated := true

	// Best-effort cleanup if we fail before PR creation
	cleanupBranch := func() { //nolint:contextcheck // detached cleanup: must run even when the request context is already cancelled
		if branchCreated {
			// Background on purpose: cleanup must run even when the request context that
			// triggered the failure is already cancelled.
			if cleanupErr := svc.github.DeleteBranch(context.Background(), svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, branch); cleanupErr != nil { //nolint:contextcheck // detached cleanup, see comment above
				svc.logger.Warn().
					Err(cleanupErr).
					Str("branch", branch).
					Str("owner", svc.gitOpsRepo.Owner).
					Str("repo", svc.gitOpsRepo.Repo).
					Msg("Failed to cleanup branch")
			}
		}
	}

	// Update all files (each file creates its own commit)
	var updatedFiles []string
	for _, fileUpdate := range input.Files {
		var fullFilePath string
		var commitMsg string

		if fileUpdate.IsAppFile {
			// App file is outside the app directory, use buildAppFilePath
			fullFilePath = svc.buildAppFilePath(input.Provider, input.Cluster, input.ProjectID, input.AppName)
			commitMsg = commit.Message("chore", input.AppName, "update app definition")
		} else {
			// Regular file inside the app directory
			fullFilePath = fmt.Sprintf("%s/%s", appDir, fileUpdate.FilePath)
			commitMsg = commit.Message("chore", input.AppName, "update "+fileUpdate.FilePath)
		}

		// Get current file SHA to update it
		_, sha, fileErr := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, fullFilePath, branch)
		if fileErr != nil {
			cleanupBranch()
			return nil, fmt.Errorf("failed to get file %s: %w", fullFilePath, fileErr)
		}

		// Update the file with new content
		if fileErr := svc.github.UpdateFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, fullFilePath, fileUpdate.Content, sha, commitMsg, branch); fileErr != nil {
			cleanupBranch()
			return nil, fmt.Errorf("failed to update file %s: %w", fullFilePath, fileErr)
		}

		updatedFiles = append(updatedFiles, fullFilePath)

		svc.logger.Info().
			Str("owner", svc.gitOpsRepo.Owner).
			Str("repo", svc.gitOpsRepo.Repo).
			Str("file_path", fullFilePath).
			Str("branch", branch).
			Bool("is_app_file", fileUpdate.IsAppFile).
			Msg("File updated successfully")
	}

	// Create PR
	pr, err := svc.github.CreatePullRequest(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, input.Title, input.Description, branch, baseBranch)
	if err != nil {
		cleanupBranch()
		return nil, fmt.Errorf("failed to create pull request: %w", err)
	}
	branchCreated = false // don't delete the branch after PR creation

	svc.logger.Info().
		Str("owner", svc.gitOpsRepo.Owner).
		Str("repo", svc.gitOpsRepo.Repo).
		Int("pr_number", pr.GetNumber()).
		Str("pr_url", pr.GetHTMLURL()).
		Int("files_updated", len(updatedFiles)).
		Msg("Pull request created successfully")

	// Extract metadata from project ID and path for automatic labeling
	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	project := util.ArgoCD.ExtractProject(input.ProjectID)
	provider := util.ArgoCD.ExtractProvider(appDir)

	// Build labels list: automatic metadata labels + user-provided labels
	allLabels := []string{
		apiCreatedLabel,
		"provider:" + provider,
		"cluster:" + input.Cluster,
		"group:" + group,
		"project:" + project,
		"app:" + input.AppName,
	}
	// Append user-provided labels
	if len(input.Labels) > 0 {
		allLabels = append(allLabels, input.Labels...)
	}

	// Add all labels (best-effort)
	if len(allLabels) > 0 {
		if err := svc.github.AddLabelsToPullRequest(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, pr.GetNumber(), allLabels); err != nil {
			svc.logger.Warn().
				Err(err).
				Str("owner", svc.gitOpsRepo.Owner).
				Str("repo", svc.gitOpsRepo.Repo).
				Int("pr_number", pr.GetNumber()).
				Strs("labels", allLabels).
				Msg("Failed to add labels")
		} else {
			svc.logger.Info().
				Str("owner", svc.gitOpsRepo.Owner).
				Str("repo", svc.gitOpsRepo.Repo).
				Int("pr_number", pr.GetNumber()).
				Strs("labels", allLabels).
				Msg("Labels added successfully")
		}
	}

	// Auto-merge is best-effort
	if input.AutoMerge {
		mergeMethod := "squash"
		if err := svc.github.EnableAutoMerge(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, pr.GetNumber(), mergeMethod); err != nil {
			svc.logger.Warn().
				Err(err).
				Str("owner", svc.gitOpsRepo.Owner).
				Str("repo", svc.gitOpsRepo.Repo).
				Int("pr_number", pr.GetNumber()).
				Msg("Failed to enable auto-merge")
		}
	}

	return &UpdateAppConfigOutput{
		PRNumber:     pr.GetNumber(),
		PRURL:        pr.GetHTMLURL(),
		BranchName:   branch,
		BaseBranch:   baseBranch,
		FilesUpdated: updatedFiles,
	}, nil
}

func (svc *K8sAppService) validateUpdateInput(input UpdateAppConfigInput) error {
	// Convert to a map for JSON Schema validation
	files := make([]map[string]interface{}, 0, len(input.Files))
	for _, f := range input.Files {
		fileMap := map[string]interface{}{
			"file_path": f.FilePath,
			"content":   f.Content,
		}
		if f.IsAppFile {
			fileMap["is_app_file"] = true
		}
		files = append(files, fileMap)
	}

	data := map[string]interface{}{
		"cluster":    input.Cluster,
		"project_id": input.ProjectID,
		"app_name":   input.AppName,
		"files":      files,
		"title":      input.Title,
	}
	if input.Provider != "" {
		data["provider"] = input.Provider
	}
	if input.Description != "" {
		data["description"] = input.Description
	}
	if input.AutoMerge {
		data["auto_merge"] = true
	}
	if len(input.Labels) > 0 {
		data["labels"] = input.Labels
	}

	if err := svc.validator.Validate(data); err != nil {
		return err
	}

	// Defense-in-depth: path traversal checks beyond what the schema regex validates
	for i, file := range input.Files {
		if strings.Contains(file.FilePath, "..") {
			return fmt.Errorf("files[%d].file_path cannot contain '..' (path traversal not allowed)", i)
		}
		if strings.HasPrefix(file.FilePath, "/") {
			return fmt.Errorf("files[%d].file_path must be relative (cannot start with '/')", i)
		}
	}

	return nil
}

// validateValuesAgainstChartSchema validates values file content against the Helm chart's JSON Schema.
// This is best-effort: if the app file or schema cannot be fetched, validation is skipped.
func (svc *K8sAppService) validateValuesAgainstChartSchema(ctx context.Context, input UpdateAppConfigInput) error {
	// Collect YAML sources that may contain helmCharts definitions
	var yamlSources []string

	// Fetch app file content from GitHub (ArgoCD Application definition)
	appFilePath := svc.buildAppFilePath(input.Provider, input.Cluster, input.ProjectID, input.AppName)
	appFileContent, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, appFilePath, "")
	if err == nil && appFileContent != "" {
		yamlSources = append(yamlSources, appFileContent)
	}

	// Check kustomization files in the update payload
	for _, f := range input.Files {
		if strings.HasSuffix(f.FilePath, kustomizationFileName) {
			yamlSources = append(yamlSources, f.Content)
		}
	}

	// Parse Helm charts from all sources
	var charts []util.HelmChartInfo
	var valuesFileNames []string
	for _, src := range yamlSources {
		charts = append(charts, util.ParseHelmCharts(src)...)
		valuesFileNames = append(valuesFileNames, util.ExtractValuesFileNames(src)...)
	}

	if len(charts) == 0 {
		return nil
	}

	// For each chart, try to validate its values files
	for _, chart := range charts {
		schemaBytes, err := svc.helmChartService.GetValuesSchema(ctx, chart.Repo, chart.Name, chart.Version)
		if err != nil {
			svc.logger.Debug().
				Err(err).
				Str("chart", chart.Name).
				Str("repo", chart.Repo).
				Msg("Could not fetch chart schema, skipping values validation")
			continue
		}

		validator, err := util.NewSchemaValidatorFromContent(schemaBytes)
		if err != nil {
			svc.logger.Warn().
				Err(err).
				Str("chart", chart.Name).
				Msg("Failed to create validator from chart schema")
			continue
		}

		// Validate each values file in the update
		for _, f := range input.Files {
			if f.IsAppFile {
				continue
			}
			if !svc.isValuesFileForChart(f.FilePath, valuesFileNames) {
				continue
			}
			if err := validator.ValidateYAML([]byte(f.Content)); err != nil {
				return fmt.Errorf("values file %q does not match %s chart schema: %w", f.FilePath, chart.Name, err)
			}
		}
	}

	return nil
}

// isValuesFileForChart checks if a file path matches known values file names or common patterns.
func (svc *K8sAppService) isValuesFileForChart(filePath string, valuesFileNames []string) bool {
	for _, vf := range valuesFileNames {
		if filePath == vf || strings.HasSuffix(filePath, "/"+vf) {
			return true
		}
	}
	// Fallback pattern matching
	return filePath == valuesFileName ||
		strings.HasSuffix(filePath, "/values.yaml") ||
		strings.HasSuffix(filePath, ".values.yaml")
}

// ListAppPullRequests lists open PRs for a specific K8s app by querying GitHub with label filters.
func (svc *K8sAppService) ListAppPullRequests(ctx context.Context, input ListAppPullRequestsInput) (*ListAppPullRequestsOutput, error) {
	if !svc.github.IsRepoAllowed(svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo) {
		return nil, types.ErrRepoNotAllowed
	}

	// Default provider to "aws" if not specified
	provider := input.Provider
	if provider == "" {
		provider = "aws"
	}

	// Extract group and project from project_id
	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	project := util.ArgoCD.ExtractProject(input.ProjectID)

	// Build labels for filtering (same labels used when creating PRs)
	labels := []string{
		apiCreatedLabel,
		"provider:" + provider,
		"cluster:" + input.Cluster,
		"group:" + group,
		"project:" + project,
		"app:" + input.AppName,
	}

	// Query GitHub for open PRs with these labels
	prs, err := svc.github.ListPullRequestsByLabels(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, "open", labels)
	if err != nil {
		return nil, fmt.Errorf("failed to list pull requests: %w", err)
	}

	// Map to slim output model
	result := make([]PullRequestRef, 0, len(prs))
	for _, pr := range prs {
		result = append(result, PullRequestRef{
			Number: pr.GetNumber(),
			Title:  pr.GetTitle(),
			URL:    pr.GetHTMLURL(),
		})
	}

	svc.logger.Info().
		Str("owner", svc.gitOpsRepo.Owner).
		Str("repo", svc.gitOpsRepo.Repo).
		Str("cluster", input.Cluster).
		Str("project_id", input.ProjectID).
		Str("app", input.AppName).
		Int("count", len(result)).
		Msg("Listed app pull requests")

	return &ListAppPullRequestsOutput{
		PullRequests: result,
		Total:        len(result),
	}, nil
}
