package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// FileDelete implements the unified file delete operation.
// Deletes file(s) and atomically updates kustomization.yaml.
// For kustomize-managed Helm values files, removes the entire helmCharts entry.
// For app-file-managed Helm values files, warns about orphaned $values/ reference.
func (svc *DeploymentService) FileDelete(ctx context.Context, input FileDeleteInput) (output *FileDeleteOutput, err error) {
	if flagsErr := prutil.ValidatePRFlags(input.PRNumber, input.Draft); flagsErr != nil {
		return nil, flagsErr
	}

	if len(input.Files) == 0 {
		return nil, types.NewValidationError("at least one file is required")
	}

	provider := input.Provider
	if provider == "" {
		return nil, types.NewValidationError("provider is required")
	}

	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)

	// Validate all file paths
	for _, file := range input.Files {
		if pathErr := validateResourcePath(appDir, file); pathErr != nil {
			return nil, pathErr
		}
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

	// Classify files: check which are app-file Helm values
	appFilePath := fmt.Sprintf("%s/clusters/%s/%s/app-%s.yaml", provider, input.Cluster, input.ProjectID, input.AppName)
	appFileContent, _, _ := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, appFilePath, branch)
	appChartFiles := make(map[string]bool)
	if appFileContent != "" {
		charts := parseArgoSourceCharts(appFileContent, appDir)
		for _, c := range charts {
			if c.ValuesFile != "" {
				appChartFiles[c.ValuesFile] = true
			}
		}
	}

	// Read kustomization.yaml
	kustPath := appDir + "/kustomization.yaml"
	kustContent, kustSHA, _ := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustPath, branch)

	var warnings []string
	var deletedFiles []string
	updatedKust := kustContent

	// Delete each file
	for _, file := range input.Files {
		filePath := appDir + "/" + file

		// Get file SHA for deletion
		_, sha, getErr := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, filePath, branch)
		if getErr != nil {
			return nil, fmt.Errorf("file not found: %s", file)
		}

		deleteMsg := commit.Message("chore", input.AppName, "delete "+file)
		if delErr := svc.github.DeleteFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, filePath, sha, deleteMsg, branch); delErr != nil {
			return nil, fmt.Errorf("failed to delete %s: %w", file, delErr)
		}
		deletedFiles = append(deletedFiles, file)

		// Classify and handle kustomization updates
		if appChartFiles[file] {
			warnings = append(warnings, fmt.Sprintf(
				"app-*.yaml still references %s via $values/ — ArgoCD will fail on next sync until the reference is removed from the app file", file))
		} else if kustContent != "" {
			updatedKust = removeFileFromKustomization(updatedKust, file)
		}
	}

	// Write updated kustomization if changed
	if updatedKust != kustContent && kustSHA != "" {
		kustMsg := commit.Message("chore", input.AppName, "remove deleted files from kustomization.yaml")
		if err = svc.github.UpdateFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustPath, updatedKust, kustSHA, kustMsg, branch); err != nil {
			return nil, fmt.Errorf("failed to update kustomization.yaml: %w", err)
		}
	}

	// Finalize PR
	prTitle := input.Title
	if prTitle == "" {
		prTitle = fmt.Sprintf("Delete %s from %s", strings.Join(input.Files, ", "), input.AppName)
	}
	summaryLine := fmt.Sprintf("Deleted %d file(s) from app `%s`", len(deletedFiles), input.AppName)

	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	labels := []string{
		apiCreatedLabel,
		"type:file-delete",
		"app:" + input.AppName,
		"group:" + group,
	}

	prNumber, prURL, err := svc.finalizePR(ctx, input.PRNumber, input.Draft, prTitle, summaryLine, branch, baseBranch, labels, input.AutoMerge)
	if err != nil {
		return nil, err
	}

	return &FileDeleteOutput{
		PRNumber:     prNumber,
		PRURL:        prURL,
		BranchName:   branch,
		BaseBranch:   baseBranch,
		FilesDeleted: deletedFiles,
		Warnings:     warnings,
	}, nil
}

// removeFileFromKustomization removes a file reference from kustomization.yaml.
// Handles resources, configMapGenerator file references, patches, and helmCharts entries.
func removeFileFromKustomization(content, file string) string {
	lines := strings.Split(content, "\n")
	var result []string

	// Simple removal: remove lines that are exactly "  - <file>" (resource/patch references)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "- "+file || trimmed == "- ./"+file {
			continue
		}
		result = append(result, line)
	}

	// helmCharts entry removal: remove the entire chart block when valuesFile matches.
	// A block starts with "  - name:" and ends at the next "  - name:" or non-indented line.
	result = removeHelmChartByValuesFile(result, file)

	return strings.Join(result, "\n")
}

// removeHelmChartByValuesFile removes a helmCharts entry whose valuesFile matches the given file.
// Scans for "valuesFile: <file>" within helmCharts blocks and removes the entire block.
func removeHelmChartByValuesFile(lines []string, file string) []string {
	// First pass: find the block boundaries that contain a matching valuesFile
	type block struct{ start, end int }
	var blocksToRemove []block
	inHelmCharts := false

	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])

		// Detect helmCharts section
		if trimmed == "helmCharts:" {
			inHelmCharts = true
			continue
		}

		// Detect end of helmCharts section (non-indented, non-empty line that isn't a list item)
		if inHelmCharts && trimmed != "" && !strings.HasPrefix(lines[i], " ") && !strings.HasPrefix(lines[i], "\t") {
			inHelmCharts = false
			continue
		}

		if !inHelmCharts {
			continue
		}

		// Detect chart block start: "  - name:"
		if strings.HasPrefix(trimmed, "- name:") {
			blockStart := i
			hasMatchingValuesFile := false

			// Scan the block until next "- name:" or end of section
			j := i + 1
			for j < len(lines) {
				innerTrimmed := strings.TrimSpace(lines[j])
				if innerTrimmed == "" {
					j++
					continue
				}
				// Next chart block or end of section
				if strings.HasPrefix(innerTrimmed, "- name:") || (!strings.HasPrefix(lines[j], " ") && !strings.HasPrefix(lines[j], "\t")) {
					break
				}
				if innerTrimmed == "valuesFile: "+file {
					hasMatchingValuesFile = true
				}
				j++
			}

			if hasMatchingValuesFile {
				blocksToRemove = append(blocksToRemove, block{blockStart, j})
			}
			i = j - 1 // skip past the block
		}
	}

	if len(blocksToRemove) == 0 {
		return lines
	}

	// Second pass: rebuild lines excluding the marked blocks
	removeSet := make(map[int]bool)
	for _, b := range blocksToRemove {
		for i := b.start; i < b.end; i++ {
			removeSet[i] = true
		}
	}

	var result []string
	for i, line := range lines {
		if !removeSet[i] {
			result = append(result, line)
		}
	}

	// If all helmCharts entries were removed, remove the "helmCharts:" header too
	for i, line := range result {
		if strings.TrimSpace(line) == "helmCharts:" {
			// Check if there's any content after it that's indented (remaining entries)
			hasEntries := false
			for j := i + 1; j < len(result); j++ {
				nextTrimmed := strings.TrimSpace(result[j])
				if nextTrimmed == "" {
					continue
				}
				if strings.HasPrefix(result[j], " ") || strings.HasPrefix(result[j], "\t") {
					hasEntries = true
				}
				break
			}
			if !hasEntries {
				result = append(result[:i], result[i+1:]...)
			}
			break
		}
	}

	return result
}
