package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// GetAppDetail returns details for a specific application including its releases.
func (svc *DeploymentService) GetAppDetail(ctx context.Context, input GetAppDetailInput) (*GetAppDetailOutput, error) {
	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
	}

	// Verify project exists and get group
	config, err := svc.k8sConfigSvc.GetByID(ctx, input.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("project %q not found: %w", input.ProjectID, err)
	}

	if config == nil {
		return nil, fmt.Errorf("project %q not found", input.ProjectID)
	}

	// Verify the app exists in this project
	appFound := false
	var appFilePath string
	for _, app := range config.Apps {
		if app.Name == input.AppName && app.Cluster == input.Cluster && app.Provider == provider {
			appFound = true
			appFilePath = app.AppFilePath
			break
		}
	}
	if !appFound {
		return nil, fmt.Errorf("app %q not found in project %q on %s/%s", input.AppName, input.ProjectID, provider, input.Cluster)
	}

	readBranch, err := svc.resolveReadBranch(ctx, input.PRNumber)
	if err != nil {
		return nil, err
	}

	output := &GetAppDetailOutput{
		Name:      input.AppName,
		Cluster:   input.Cluster,
		Provider:  provider,
		ProjectID: input.ProjectID,
		Group:     config.Group,
		Releases:  []ReleaseInfo{},
	}

	// Fetch kustomization.yaml to extract releases
	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)
	kustomizationPath := appDir + "/kustomization.yaml"

	content, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustomizationPath, readBranch)
	if err != nil {
		svc.logger.Debug().Err(err).Str("path", kustomizationPath).Msg("No kustomization.yaml found")
		return output, nil // Return app without releases
	}

	charts := util.ParseHelmCharts(content)
	for _, c := range charts {
		releaseName := c.ReleaseName
		if releaseName == "" {
			releaseName = c.Name
		}
		valuesFile := c.ValuesFile
		if valuesFile == "" {
			valuesFile = valuesFileName
		}
		output.Releases = append(output.Releases, ReleaseInfo{
			Name:         releaseName,
			ChartName:    c.Name,
			ChartRepo:    c.Repo,
			ChartVersion: c.Version,
			ValuesFile:   valuesFile,
		})
	}

	// Fallback: check the ArgoCD Application manifest for source-based charts
	if len(output.Releases) == 0 {
		if chartInfo := svc.fetchAppFileChart(ctx, appFilePath, readBranch); chartInfo != nil {
			output.Releases = append(output.Releases, ReleaseInfo{
				Name:         chartInfo.Name,
				ChartName:    chartInfo.Name,
				ChartRepo:    chartInfo.Repo,
				ChartVersion: chartInfo.Version,
				ValuesFile:   valuesFileName,
			})
		}
	}

	// Scan directory for resource files (non-release, non-kustomization)
	valuesFiles := make(map[string]bool)
	for _, c := range charts {
		vf := c.ValuesFile
		if vf == "" {
			vf = valuesFileName
		}
		valuesFiles[vf] = true
	}
	if len(charts) <= 1 {
		valuesFiles[valuesFileName] = true
	}

	sourceMap := parseKustomizationSources(content)

	// Scan for resource files using GetTree + prefix filter (same pattern as FileGet).
	// Single API call regardless of file count, vs ListDirectoryFiles which only
	// returns immediate children and may miss nested files.
	ref := readBranch
	if ref == "" {
		ref = "main"
	}
	entries, treeErr := svc.github.GetTree(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, ref, true)
	if treeErr == nil {
		prefix := appDir + "/"
		for _, e := range entries {
			if e.Type != treeEntryBlob || !strings.HasPrefix(e.Path, prefix) {
				continue
			}
			relPath := strings.TrimPrefix(e.Path, prefix)
			if filepath.Base(relPath) == kustomizationFileName {
				continue
			}
			if strings.HasPrefix(filepath.Base(relPath), ".argocd-source-") {
				continue
			}
			if valuesFiles[relPath] {
				continue
			}

			format := fileformat.DetectFormat(relPath)
			fileType := "raw"
			switch format.(type) {
			case *fileformat.YAMLFormat:
				fileType = "yaml"
			case *fileformat.JSONFormat:
				fileType = "json"
			case *fileformat.TOMLFormat:
				fileType = "toml"
			}

			source := "manifest"
			if s, ok := sourceMap[relPath]; ok {
				source = s
			}

			output.Resources = append(output.Resources, ResourceInfo{
				Path:   relPath,
				Type:   fileType,
				Source: source,
			})
		}
	}

	return output, nil
}
