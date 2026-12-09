package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// ResourceUpdateInput is the input for the ResourceUpdate operation.
type ResourceUpdateInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
	File      string   // relative path within app directory
	Set       []string // --set key=value pairs (for structured files)
	Content   string   // raw content replacement (for raw files)
	Title     string   // custom PR title
	AutoMerge bool
	PRNumber  int  // Append to existing PR (0 = create new)
	Draft     bool // Create PR as draft
}

// ResourceUpdateOutput is the output from the ResourceUpdate operation.
type ResourceUpdateOutput struct {
	PRNumber   int                      `json:"pr_number"`
	PRURL      string                   `json:"pr_url"`
	BranchName string                   `json:"branch_name"`
	BaseBranch string                   `json:"base_branch"`
	Changes    []fileformat.ValueChange `json:"changes,omitempty"`
}

// ResourceUpdate modifies a resource file. Uses --set for structured files, --content for raw files.
func (svc *DeploymentService) ResourceUpdate(ctx context.Context, input ResourceUpdateInput) (output *ResourceUpdateOutput, err error) {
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

	// Validation: --set and --content are mutually exclusive
	if len(input.Set) > 0 && input.Content != "" {
		return nil, errors.New("--set and --content are mutually exclusive")
	}
	if len(input.Set) == 0 && input.Content == "" {
		return nil, errors.New("either --set or --content must be provided")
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

	// Read file from the target branch
	filePath := appDir + "/" + input.File
	currentContent, sha, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, filePath, branch)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", input.File, err)
	}

	var updatedContent string
	var changes []fileformat.ValueChange

	if len(input.Set) > 0 {
		// Structured editing
		format := fileformat.DetectFormat(input.File)
		if _, isRaw := format.(*fileformat.RawFormat); isRaw {
			ext := strings.ToLower(filepath.Ext(input.File))
			return nil, fmt.Errorf("structured editing not supported for %s files; use --content instead", ext)
		}

		setOps, buildErr := fileformat.BuildSetOperations(input.Set)
		if buildErr != nil {
			return nil, fmt.Errorf("failed to parse --set flags: %w", buildErr)
		}

		updatedBytes, setChanges, applyErr := format.Apply([]byte(currentContent), setOps)
		if applyErr != nil {
			return nil, fmt.Errorf("failed to apply --set: %w", applyErr)
		}
		updatedContent = string(updatedBytes)
		changes = setChanges
	} else {
		// Raw content replacement
		updatedContent = input.Content
	}

	commitMsg := commit.Message("chore", input.AppName, "update "+input.File)
	if err = svc.github.UpdateFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, filePath, updatedContent, sha, commitMsg, branch); err != nil {
		return nil, fmt.Errorf("failed to update %s: %w", input.File, err)
	}

	// Finalize PR (create or append)
	prTitle := input.Title
	if prTitle == "" {
		prTitle = fmt.Sprintf("Update %s/%s: %s", input.AppName, input.File, summarizeSets(input.Set))
	}

	summaryLine := fmt.Sprintf("Updated resource `%s` for app `%s`", input.File, input.AppName)

	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	labels := []string{
		apiCreatedLabel,
		"type:resource-update",
		"app:" + input.AppName,
		"group:" + group,
	}

	prNumber, prURL, err := svc.finalizePR(ctx, input.PRNumber, input.Draft, prTitle, summaryLine, branch, baseBranch, labels, input.AutoMerge)
	if err != nil {
		return nil, err
	}

	// Redact secret values in the response; the real values were already committed.
	return &ResourceUpdateOutput{
		PRNumber:   prNumber,
		PRURL:      prURL,
		BranchName: branch,
		BaseBranch: baseBranch,
		Changes:    fileformat.RedactValueChanges(changes),
	}, nil
}

func summarizeSets(sets []string) string {
	if len(sets) == 0 {
		return "content update"
	}
	if len(sets) == 1 {
		return sets[0]
	}
	return fmt.Sprintf("%d value changes", len(sets))
}
