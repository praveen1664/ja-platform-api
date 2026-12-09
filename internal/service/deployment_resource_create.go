package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// ResourceCreateInput is the input for the ResourceCreate operation.
type ResourceCreateInput struct {
	Provider      string
	Cluster       string
	ProjectID     string
	AppName       string
	File          string // relative path for the new file
	Type          string // "resource" or "configmap"
	ConfigmapName string // required for type=configmap
	Content       string // file content
	Title         string
	AutoMerge     bool
	PRNumber      int  // Append to existing PR (0 = create new)
	Draft         bool // Create PR as draft
}

// ResourceCreateOutput is the output from the ResourceCreate operation.
type ResourceCreateOutput struct {
	PRNumber     int      `json:"pr_number"`
	PRURL        string   `json:"pr_url"`
	BranchName   string   `json:"branch_name"`
	BaseBranch   string   `json:"base_branch"`
	FilesCreated []string `json:"files_created"`
}

// ResourceCreate adds a new resource file and updates kustomization.yaml to reference it.
func (svc *DeploymentService) ResourceCreate(ctx context.Context, input ResourceCreateInput) (output *ResourceCreateOutput, err error) {
	if flagsErr := prutil.ValidatePRFlags(input.PRNumber, input.Draft); flagsErr != nil {
		return nil, flagsErr
	}

	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
	}

	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)
	if pathErr := validateResourcePath(appDir, input.File); pathErr != nil {
		return nil, pathErr
	}

	if input.Type != "resource" && input.Type != "configmap" {
		return nil, errors.New("--type must be 'resource' or 'configmap'")
	}
	if input.Type == "configmap" && input.ConfigmapName == "" {
		return nil, errors.New("--configmap-name is required for type=configmap")
	}
	if input.Content == "" {
		return nil, errors.New("--content is required")
	}

	if !svc.github.IsRepoAllowed(svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo) {
		return nil, types.ErrRepoNotAllowed
	}

	// Resolve branch (existing PR or new branch)
	branch, baseBranch, cleanup, err := svc.resolveBranchForPR(ctx, input.PRNumber, input.ProjectID, input.AppName)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			cleanup()
		}
	}()

	// Read current kustomization.yaml from the target branch
	kustPath := appDir + "/kustomization.yaml"
	kustContent, kustSHA, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustPath, branch)
	if err != nil {
		return nil, fmt.Errorf("failed to read kustomization.yaml: %w", err)
	}

	// Update kustomization.yaml to reference the new file
	updatedKust := addResourceToKustomization(kustContent, input.File, input.Type, input.ConfigmapName)

	// Create the new file and update kustomization.yaml atomically
	filePath := appDir + "/" + input.File
	commitMsg := commit.Message("feat", input.AppName, "add resource "+input.File)
	if input.Title != "" {
		commitMsg = input.Title
	}

	files := []github.NewFileEntry{
		{Path: filePath, Content: input.Content},
	}

	// First create the new file
	if err = svc.github.CreateFilesAsCommit(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, branch, commitMsg, files); err != nil {
		return nil, fmt.Errorf("failed to create file: %w", err)
	}

	// Then update kustomization.yaml in a second commit
	kustCommitMsg := commit.Message("chore", input.AppName, "update kustomization.yaml for "+input.File)
	if err = svc.github.UpdateFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustPath, updatedKust, kustSHA, kustCommitMsg, branch); err != nil {
		return nil, fmt.Errorf("failed to update kustomization.yaml: %w", err)
	}

	// Finalize PR (create or append)
	prTitle := input.Title
	if prTitle == "" {
		prTitle = fmt.Sprintf("Add resource %s to %s", input.File, input.AppName)
	}

	summaryLine := fmt.Sprintf("Created resource `%s` for app `%s`", input.File, input.AppName)

	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	labels := []string{
		apiCreatedLabel,
		"type:resource-create",
		"app:" + input.AppName,
		"group:" + group,
	}

	prNumber, prURL, err := svc.finalizePR(ctx, input.PRNumber, input.Draft, prTitle, summaryLine, branch, baseBranch, labels, input.AutoMerge)
	if err != nil {
		return nil, err
	}

	return &ResourceCreateOutput{
		PRNumber:     prNumber,
		PRURL:        prURL,
		BranchName:   branch,
		BaseBranch:   baseBranch,
		FilesCreated: []string{filePath, kustPath},
	}, nil
}

// addResourceToKustomization appends a resource or configMapGenerator entry to kustomization.yaml.
func addResourceToKustomization(content, filePath, resourceType, configmapName string) string {
	switch resourceType {
	case "resource":
		// Add to resources: section
		if strings.Contains(content, "resources:") {
			// Insert after existing resources: line
			return strings.Replace(content, "resources:", "resources:\n  - "+filePath, 1)
		}
		// Add new resources section at the end
		return content + "\nresources:\n  - " + filePath + "\n"

	case "configmap":
		// Add to configMapGenerator: section
		entry := fmt.Sprintf("\n  - name: %s\n    files:\n      - %s\n", configmapName, filePath)
		if strings.Contains(content, "configMapGenerator:") {
			return content + entry
		}
		return content + "\nconfigMapGenerator:" + entry
	}

	return content
}
