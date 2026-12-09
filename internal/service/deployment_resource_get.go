package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// ResourceGetInput is the input for the ResourceGet operation.
type ResourceGetInput struct {
	Provider    string
	Cluster     string
	ProjectID   string
	AppName     string
	File        string // relative path within app directory
	ShowSecrets bool
	PRNumber    int
}

// ResourceGetOutput is the output from the ResourceGet operation.
// For structured files (yaml/json/toml): Values is populated.
// For raw files: Content is populated.
type ResourceGetOutput struct {
	Path    string                 `json:"path"`
	Type    string                 `json:"type"`
	Values  []fileformat.FlatValue `json:"values,omitempty"`
	Content string                 `json:"content,omitempty"`
}

// ResourceGet returns the content of a resource file, flattened for structured files.
func (svc *DeploymentService) ResourceGet(ctx context.Context, input ResourceGetInput) (*ResourceGetOutput, error) {
	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
	}

	readBranch, err := svc.resolveReadBranch(ctx, input.PRNumber)
	if err != nil {
		return nil, err
	}

	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)

	if pathErr := validateResourcePath(appDir, input.File); pathErr != nil {
		return nil, pathErr
	}

	filePath := appDir + "/" + input.File
	content, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, filePath, readBranch)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", input.File, err)
	}

	format := fileformat.DetectFormat(input.File)
	ext := strings.ToLower(filepath.Ext(input.File))

	output := &ResourceGetOutput{
		Path: input.File,
	}

	switch format.(type) {
	case *fileformat.RawFormat:
		output.Type = "raw"
		output.Content = content
	default:
		switch ext {
		case ".yaml", ".yml":
			output.Type = "yaml"
		case ".json":
			output.Type = "json"
		case ".toml":
			output.Type = "toml"
		}
		values, flatErr := format.Flatten([]byte(content))
		if flatErr != nil {
			// Fallback to raw if flattening fails
			output.Type = "raw"
			output.Content = content
		} else {
			if !input.ShowSecrets {
				values = fileformat.RedactFlatValues(values)
			}
			output.Values = values
		}
	}

	return output, nil
}

// validateResourcePath validates a file path for security.
func validateResourcePath(appDir, filePath string) error {
	if filepath.IsAbs(filePath) {
		return types.NewValidationError("absolute paths not allowed")
	}
	cleaned := filepath.Clean(filePath)
	if strings.HasPrefix(cleaned, "..") {
		return types.NewValidationError("path traversal not allowed")
	}
	fullPath := filepath.Clean(appDir + "/" + filePath)
	if !strings.HasPrefix(fullPath, appDir+"/") {
		return types.NewValidationError("path traversal not allowed: resolved path escapes app directory")
	}
	// Allowlist regex for path components (allows dotfiles)
	pathRegex := regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	for _, seg := range strings.Split(cleaned, "/") {
		if !pathRegex.MatchString(seg) {
			return types.NewValidationError(fmt.Sprintf("invalid path component %q", seg))
		}
	}
	// Block ArgoCD-managed files
	if matched, _ := filepath.Match(".argocd-source-*", filepath.Base(cleaned)); matched {
		return errors.New("ArgoCD-managed files cannot be modified")
	}
	// Block kustomization.yaml
	if filepath.Base(cleaned) == kustomizationFileName {
		return errors.New("kustomization.yaml is managed by the system")
	}
	return nil
}
