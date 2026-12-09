package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
)

// ReleaseGetInput is the input for the ReleaseGet operation.
type ReleaseGetInput struct {
	Provider    string
	Cluster     string
	ProjectID   string
	AppName     string
	Release     string // release name (required for multi-release apps)
	ShowSecrets bool   // if false, secret paths are redacted
	PRNumber    int
}

// ReleaseValue is a single value in the release get response.
type ReleaseValue struct {
	Path   string      `json:"path"`
	Value  interface{} `json:"value"`
	Source string      `json:"source"` // "override" or "default"
}

// ReleaseGetOutput is the output from the ReleaseGet operation.
type ReleaseGetOutput struct {
	Release           string         `json:"release"`
	ChartName         string         `json:"chart_name"`
	ChartVersion      string         `json:"chart_version"`
	DefaultsAvailable bool           `json:"defaults_available"`
	Values            []ReleaseValue `json:"values"`
}

// ReleaseGet returns merged Helm values (defaults + overrides) for a release, flattened to dot-paths.
func (svc *DeploymentService) ReleaseGet(ctx context.Context, input ReleaseGetInput) (*ReleaseGetOutput, error) {
	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
	}

	// Verify app exists and get app file path
	config, err := svc.k8sConfigSvc.GetByID(ctx, input.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("project %q not found", input.ProjectID)
	}
	if config == nil {
		return nil, fmt.Errorf("project %q not found", input.ProjectID)
	}
	var appFilePath string
	for _, app := range config.Apps {
		if app.Name == input.AppName && app.Cluster == input.Cluster && app.Provider == provider {
			appFilePath = app.AppFilePath
			break
		}
	}

	readBranch, err := svc.resolveReadBranch(ctx, input.PRNumber)
	if err != nil {
		return nil, err
	}

	// Resolve release
	valuesFile, chartInfo, err := svc.resolveRelease(ctx, provider, input.Cluster, input.ProjectID, input.AppName, input.Release, readBranch, appFilePath)
	if err != nil {
		return nil, err
	}

	// Fetch user's values file
	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)
	valuesPath := appDir + "/" + valuesFile
	userValues, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, valuesPath, readBranch)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", valuesPath, err)
	}

	// Flatten user values
	yamlFmt := &fileformat.YAMLFormat{}
	userFlat, err := yamlFmt.Flatten([]byte(userValues))
	if err != nil {
		return nil, fmt.Errorf("failed to parse values file: %w", err)
	}

	// Build a set of user-overridden paths for tagging
	userPaths := make(map[string]bool, len(userFlat))
	for _, v := range userFlat {
		userPaths[v.Path] = true
	}

	output := &ReleaseGetOutput{
		DefaultsAvailable: false,
	}
	if chartInfo != nil {
		releaseName := chartInfo.ReleaseName
		if releaseName == "" {
			releaseName = chartInfo.Name
		}
		output.Release = releaseName
		output.ChartName = chartInfo.Name
		output.ChartVersion = chartInfo.Version
	}

	// Try to fetch chart defaults
	var defaultFlat []fileformat.FlatValue
	if chartInfo != nil && svc.helmChartSvc != nil {
		defaultBytes, defaultErr := svc.helmChartSvc.GetDefaultValues(ctx, chartInfo.Repo, chartInfo.Name, chartInfo.Version)
		if defaultErr != nil {
			svc.logger.Info().
				Str("chart", chartInfo.Name).
				Err(defaultErr).
				Msg("Could not fetch chart defaults, showing overrides only")
		} else if defaultBytes != nil {
			defFlat, flatErr := yamlFmt.Flatten(defaultBytes)
			if flatErr == nil {
				defaultFlat = defFlat
				output.DefaultsAvailable = true
			}
		}
	}

	// Merge: start with defaults, then add/overwrite with user values
	merged := make(map[string]ReleaseValue)
	for _, dv := range defaultFlat {
		merged[dv.Path] = ReleaseValue{Path: dv.Path, Value: dv.Value, Source: "default"}
	}
	for _, uv := range userFlat {
		merged[uv.Path] = ReleaseValue{Path: uv.Path, Value: uv.Value, Source: "override"}
	}

	// Convert to sorted slice
	values := make([]ReleaseValue, 0, len(merged))
	// Overrides first, then defaults
	for _, uv := range userFlat {
		if rv, ok := merged[uv.Path]; ok {
			values = append(values, rv)
			delete(merged, uv.Path)
		}
	}
	for _, dv := range defaultFlat {
		if rv, ok := merged[dv.Path]; ok {
			values = append(values, rv)
			delete(merged, dv.Path)
		}
	}

	// Redact secrets unless --show-secrets
	if !input.ShowSecrets {
		for i := range values {
			if fileformat.IsSecretPath(values[i].Path) {
				values[i].Value = fileformat.RedactedValue
			}
		}
	}

	output.Values = values
	return output, nil
}
