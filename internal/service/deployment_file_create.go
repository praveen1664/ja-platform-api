package service

import (
	"context"
	"fmt"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// FileCreate implements the unified file create operation.
// Creates the file and updates kustomization.yaml atomically.
// If kustomization.yaml doesn't exist (pattern 3 apps), auto-creates it.
func (svc *DeploymentService) FileCreate(ctx context.Context, input FileCreateInput) (output *FileCreateOutput, err error) {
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
	if input.Content == "" {
		return nil, types.NewValidationError("content is required")
	}
	if input.Type != "resource" && input.Type != "configmap" {
		return nil, types.NewValidationError("type must be 'resource' or 'configmap'")
	}
	if input.Type == "configmap" && input.ConfigmapName == "" {
		return nil, types.NewValidationError("configmap-name is required for type=configmap")
	}

	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)
	if pathErr := validateResourcePath(appDir, input.File); pathErr != nil {
		return nil, pathErr
	}

	if !svc.github.IsRepoAllowed(svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo) {
		return nil, types.ErrRepoNotAllowed
	}

	// Resolve branch
	branch, baseBranch, cleanup, err := svc.resolveBranchForPR(ctx, input.PRNumber, input.ProjectID, input.AppName)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			cleanup()
		}
	}()

	// Read or auto-create kustomization.yaml
	kustPath := appDir + "/kustomization.yaml"
	kustContent, _, kustErr := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustPath, branch)

	if kustErr != nil {
		// Auto-create for pattern 3 apps
		kustContent = "---\napiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\n"
	}

	// Update kustomization.yaml to reference the new file
	updatedKust := addResourceToKustomization(kustContent, input.File, input.Type, input.ConfigmapName)

	// Create the new file + update kustomization.yaml in a single atomic commit
	filePath := appDir + "/" + input.File
	commitMsg := commit.Message("feat", input.AppName, "add "+input.File)
	if input.Title != "" {
		commitMsg = input.Title
	}

	files := []github.NewFileEntry{
		{Path: filePath, Content: input.Content},
		{Path: kustPath, Content: updatedKust},
	}
	if err = svc.github.CreateFilesAsCommit(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, branch, commitMsg, files); err != nil {
		return nil, fmt.Errorf("failed to create file: %w", err)
	}

	// Finalize PR
	prTitle := input.Title
	if prTitle == "" {
		prTitle = fmt.Sprintf("Add %s to %s", input.File, input.AppName)
	}
	summaryLine := fmt.Sprintf("Created `%s` for app `%s`", input.File, input.AppName)

	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	labels := []string{
		apiCreatedLabel,
		"type:file-create",
		"app:" + input.AppName,
		"group:" + group,
	}

	prNumber, prURL, err := svc.finalizePR(ctx, input.PRNumber, input.Draft, prTitle, summaryLine, branch, baseBranch, labels, input.AutoMerge)
	if err != nil {
		return nil, err
	}

	return &FileCreateOutput{
		PRNumber:     prNumber,
		PRURL:        prURL,
		BranchName:   branch,
		BaseBranch:   baseBranch,
		FilesCreated: []string{input.File},
	}, nil
}
