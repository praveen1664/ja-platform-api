package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// FileUpdate implements the unified file update operation.
// Auto-detects Helm values files and applies schema validation.
// Uses --set/--delete for structured files, --content for raw files.
func (svc *DeploymentService) FileUpdate(ctx context.Context, input FileUpdateInput) (output *FileUpdateOutput, err error) {
	if flagsErr := prutil.ValidatePRFlags(input.PRNumber, input.Draft); flagsErr != nil {
		return nil, flagsErr
	}

	provider := input.Provider
	if provider == "" {
		return nil, types.NewValidationError("provider is required")
	}
	if input.File == "" {
		return nil, types.NewValidationError("file is required")
	}

	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)
	if pathErr := validateResourcePath(appDir, input.File); pathErr != nil {
		return nil, pathErr
	}

	// Validate mutual exclusivity
	hasStructured := len(input.Set) > 0 || len(input.Delete) > 0
	hasContent := input.Content != ""
	if hasStructured && hasContent {
		return nil, types.NewValidationError("--set/--delete and --content are mutually exclusive")
	}
	if !hasStructured && !hasContent {
		return nil, types.NewValidationError("either --set/--delete or --content must be provided")
	}

	if !svc.github.IsRepoAllowed(svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo) {
		return nil, types.ErrRepoNotAllowed
	}

	// Resolve branch for PR
	branch, baseBranch, cleanup, err := svc.resolveBranchForPR(ctx, input.PRNumber, input.ProjectID, input.AppName)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			cleanup()
		}
	}()

	// Auto-detect if target file is a Helm values file
	helmChart := svc.detectHelmChart(ctx, provider, input.Cluster, input.ProjectID, input.AppName, input.File, branch)

	// Read file from the target branch
	filePath := appDir + "/" + input.File
	currentContent, sha, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, filePath, branch)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", input.File, err)
	}

	var updatedContent string
	var changes []fileformat.ValueChange

	if hasStructured {
		// Structured editing (--set/--delete)
		format := fileformat.DetectFormat(input.File)
		if _, isRaw := format.(*fileformat.RawFormat); isRaw {
			ext := strings.ToLower(filepath.Ext(input.File))
			return nil, fmt.Errorf("structured editing not supported for %s files; use --content instead", ext)
		}

		ops, buildErr := fileformat.BuildOperations(input.Set, input.Delete)
		if buildErr != nil {
			return nil, fmt.Errorf("failed to parse flags: %w", buildErr)
		}

		updatedBytes, setChanges, applyErr := format.Apply([]byte(currentContent), ops)
		if applyErr != nil {
			return nil, fmt.Errorf("failed to apply changes: %w", applyErr)
		}
		updatedContent = string(updatedBytes)
		changes = setChanges

		// Helm schema validation (if release values file and helmChartSvc available)
		if helmChart != nil && svc.helmChartSvc != nil && !input.skipValidation() {
			schemaBytes, schemaErr := svc.helmChartSvc.GetValuesSchema(ctx, helmChart.Repo, helmChart.Name, helmChart.Version)
			if schemaErr == nil && schemaBytes != nil {
				validator, valErr := util.NewSchemaValidatorFromContent(schemaBytes)
				if valErr == nil {
					if valErr := validator.ValidateYAML([]byte(updatedContent)); valErr != nil {
						return nil, fmt.Errorf("helm schema validation failed: %w", valErr)
					}
				}
			}
		}
	} else {
		// Raw content replacement
		updatedContent = input.Content
	}

	commitMsg := commit.Message("chore", input.AppName, "update "+input.File)
	if err = svc.github.UpdateFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, filePath, updatedContent, sha, commitMsg, branch); err != nil {
		return nil, fmt.Errorf("failed to update %s: %w", input.File, err)
	}

	// Finalize PR
	prTitle := input.Title
	if prTitle == "" {
		prTitle = fmt.Sprintf("Update %s/%s: %s", input.AppName, input.File, summarizeSets(input.Set))
	}
	summaryLine := fmt.Sprintf("Updated `%s` for app `%s`", input.File, input.AppName)

	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	labels := []string{
		apiCreatedLabel,
		"type:file-update",
		"app:" + input.AppName,
		"group:" + group,
	}

	prNumber, prURL, err := svc.finalizePR(ctx, input.PRNumber, input.Draft, prTitle, summaryLine, branch, baseBranch, labels, input.AutoMerge)
	if err != nil {
		return nil, err
	}

	// Redact secret values in the response; the real values were already committed.
	return &FileUpdateOutput{
		PRNumber:   prNumber,
		PRURL:      prURL,
		BranchName: branch,
		BaseBranch: baseBranch,
		Changes:    fileformat.RedactValueChanges(changes),
	}, nil
}

// detectHelmChart checks if a file is a Helm values file by checking app-file and kustomization sources.
// Returns the chart info if found, nil otherwise.
func (svc *DeploymentService) detectHelmChart(ctx context.Context, provider, cluster, projectID, appName, file, branch string) *util.HelmChartInfo {
	appDir := svc.buildAppDir(provider, cluster, projectID, appName)

	// Check app-file charts first
	appFilePath := fmt.Sprintf("%s/clusters/%s/%s/app-%s.yaml", provider, cluster, projectID, appName)
	appFileContent, _, _ := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, appFilePath, branch)
	if appFileContent != "" {
		charts := parseArgoSourceCharts(appFileContent, appDir)
		for _, c := range charts {
			if c.ValuesFile == file {
				return &util.HelmChartInfo{
					Name:    c.ChartName,
					Repo:    c.Repo,
					Version: c.Version,
				}
			}
		}
	}

	// Check kustomization charts
	kustPath := appDir + "/kustomization.yaml"
	kustContent, _, _ := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustPath, branch)
	if kustContent != "" {
		for _, c := range util.ParseHelmCharts(kustContent) {
			vf := c.ValuesFile
			if vf == "" {
				vf = valuesFileName
			}
			if vf == file {
				return &c
			}
		}
	}

	return nil
}

// skipValidation returns true if the caller wants to skip Helm validation.
// FileUpdateInput currently doesn't have this flag — always validate.
func (input FileUpdateInput) skipValidation() bool {
	return false
}
