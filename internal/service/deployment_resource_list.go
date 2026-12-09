package service

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// ResourceInfo represents a file in the app directory that is not a release values file.
type ResourceInfo struct {
	Path   string `json:"path"`   // relative path within app directory
	Type   string `json:"type"`   // detected file type: yaml, json, toml, raw
	Source string `json:"source"` // how it's referenced: resource, configmap_generator, patch, unreferenced
}

// ResourceListInput is the input for the ResourceList operation.
type ResourceListInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
	PRNumber  int
}

// ResourceListOutput is the output from the ResourceList operation.
type ResourceListOutput struct {
	Resources []ResourceInfo `json:"resources"`
}

// ResourceList returns non-release files in the app directory with source tags.
func (svc *DeploymentService) ResourceList(ctx context.Context, input ResourceListInput) (*ResourceListOutput, error) {
	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
	}

	if err := svc.verifyAppExists(ctx, provider, input.Cluster, input.ProjectID, input.AppName); err != nil {
		return nil, err
	}

	readBranch, err := svc.resolveReadBranch(ctx, input.PRNumber)
	if err != nil {
		return nil, err
	}

	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)

	// Get kustomization.yaml to determine sources
	kustomizationPath := appDir + "/kustomization.yaml"
	kustContent, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustomizationPath, readBranch)
	if err != nil {
		// An app with no kustomization.yaml legitimately has no resources, but a GitHub
		// outage lands here too and is reported as an empty list. Logged so the two are
		// at least distinguishable in the logs; surfacing it to the caller is BRO-1251.
		svc.logger.Warn().Err(err).Str("path", kustomizationPath).Msg("Resource list: kustomization unreadable, reporting no resources")
		return &ResourceListOutput{Resources: []ResourceInfo{}}, nil //nolint:nilerr // deliberate empty-list fallback, see comment above
	}

	// Parse release values files to exclude them
	charts := util.ParseHelmCharts(kustContent)
	valuesFiles := make(map[string]bool)
	for _, c := range charts {
		vf := c.ValuesFile
		if vf == "" {
			vf = valuesFileName
		}
		valuesFiles[vf] = true
	}
	// Also exclude values.yaml by default if it's used as a release file
	if len(charts) <= 1 {
		valuesFiles[valuesFileName] = true
	}

	// Parse kustomization for source tagging
	sourceMap := parseKustomizationSources(kustContent)

	// List all files in the directory
	fileInfos, listErr := svc.github.ListDirectoryFiles(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, appDir, readBranch)
	if listErr != nil {
		// Same trade-off as above: an outage is indistinguishable from an empty app dir.
		svc.logger.Warn().Err(listErr).Str("dir", appDir).Msg("Resource list: app directory unreadable, reporting no resources")
		return &ResourceListOutput{Resources: []ResourceInfo{}}, nil //nolint:nilerr // deliberate empty-list fallback, see comment above
	}

	var resources []ResourceInfo
	for _, fi := range fileInfos {
		relPath := strings.TrimPrefix(fi.Path, appDir+"/")

		// Skip kustomization.yaml
		if filepath.Base(relPath) == kustomizationFileName {
			continue
		}
		// Skip ArgoCD-managed files
		if strings.HasPrefix(filepath.Base(relPath), ".argocd-source-") {
			continue
		}
		// Skip release values files
		if valuesFiles[relPath] {
			continue
		}

		// Determine file type
		format := fileformat.DetectFormat(relPath)
		fileType := "raw"
		if format.CanHandle(strings.ToLower(filepath.Ext(relPath))) {
			switch format.(type) {
			case *fileformat.YAMLFormat:
				fileType = "yaml"
			case *fileformat.JSONFormat:
				fileType = "json"
			case *fileformat.TOMLFormat:
				fileType = "toml"
			}
		}

		// Determine source
		source := "manifest"
		if s, ok := sourceMap[relPath]; ok {
			source = s
		}

		resources = append(resources, ResourceInfo{
			Path:   relPath,
			Type:   fileType,
			Source: source,
		})
	}

	if resources == nil {
		resources = []ResourceInfo{}
	}

	return &ResourceListOutput{Resources: resources}, nil
}

// parseKustomizationSources extracts file references from a kustomization.yaml
// and maps them to their source type.
func parseKustomizationSources(content string) map[string]string {
	sources := make(map[string]string)
	lines := strings.Split(content, "\n")

	inSection := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Detect section starts
		if strings.HasPrefix(trimmed, "resources:") {
			inSection = "resource"
			continue
		}
		if strings.HasPrefix(trimmed, "configMapGenerator:") {
			inSection = "configmap_generator"
			continue
		}
		if strings.HasPrefix(trimmed, "patches:") {
			inSection = "patch"
			continue
		}

		// Exit section on non-indented line
		if inSection != "" && line != "" && line[0] != ' ' && line[0] != '\t' && !strings.HasPrefix(trimmed, "-") {
			inSection = ""
		}

		if inSection == "" {
			continue
		}

		// Extract file references
		switch inSection {
		case "resource":
			if strings.HasPrefix(trimmed, "- ") {
				path := strings.TrimPrefix(trimmed, "- ")
				path = strings.TrimSpace(path)
				if path != "" && !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
					sources[path] = "resource"
				}
			}
		case "configmap_generator":
			if strings.HasPrefix(trimmed, "- ") && strings.Contains(trimmed, "files:") {
				// Skip the configmap name line
			} else if strings.HasPrefix(trimmed, "- ") && inSection == "configmap_generator" {
				// This could be a file reference under "files:"
				path := strings.TrimPrefix(trimmed, "- ")
				path = strings.TrimSpace(path)
				// Handle "- key=file" format
				if idx := strings.Index(path, "="); idx != -1 {
					path = path[idx+1:]
				}
				// Handle relative paths like "./configmaps/broker.toml"
				path = strings.TrimPrefix(path, "./")
				if path != "" && !strings.Contains(path, ":") {
					sources[path] = "configmap_generator"
				}
			}
		case "patch":
			if strings.HasPrefix(trimmed, "path:") {
				path := strings.TrimPrefix(trimmed, "path:")
				path = strings.TrimSpace(path)
				if path != "" {
					sources[path] = "patch"
				}
			}
		}
	}

	return sources
}
