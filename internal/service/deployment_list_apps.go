package service

import (
	"context"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ArgoSourceChart represents a single Helm chart source from an ArgoCD Application manifest.
type ArgoSourceChart struct {
	ChartName   string // chart name (e.g., "istiod")
	Repo        string // chart repository URL
	Version     string // chart version (targetRevision)
	ReleaseName string // helm.releaseName
	ValuesFile  string // resolved relative path from helm.valueFiles (empty if none)
}

// argoSource represents a source entry in an ArgoCD Application manifest.
type argoSource struct {
	Chart          string `yaml:"chart"`
	RepoURL        string `yaml:"repoURL"`
	TargetRevision string `yaml:"targetRevision"`
	Path           string `yaml:"path"`
	Ref            string `yaml:"ref"`
	Helm           struct {
		ReleaseName string   `yaml:"releaseName"`
		Namespace   string   `yaml:"namespace"`
		ValueFiles  []string `yaml:"valueFiles"`
	} `yaml:"helm"`
}

// parseArgoSourceCharts extracts ALL chart sources from an ArgoCD Application manifest.
// For multi-source apps (spec.sources), each source with a "chart:" field becomes an entry.
// Values files are resolved from helm.valueFiles[] using $values/ prefix resolution.
// appDir is the app directory path used to resolve $values/ references to relative paths.
func parseArgoSourceCharts(yamlContent, appDir string) []ArgoSourceChart {
	var app struct {
		Spec struct {
			Source  *argoSource  `yaml:"source"`
			Sources []argoSource `yaml:"sources"`
		} `yaml:"spec"`
	}
	if err := yaml.Unmarshal([]byte(yamlContent), &app); err != nil {
		return nil
	}

	// Collect all sources (single source + multi-source)
	var sources []argoSource
	if app.Spec.Source != nil {
		sources = append(sources, *app.Spec.Source)
	}
	sources = append(sources, app.Spec.Sources...)

	var charts []ArgoSourceChart
	for _, src := range sources {
		if src.Chart == "" {
			continue
		}
		chart := ArgoSourceChart{
			ChartName:   src.Chart,
			Repo:        src.RepoURL,
			Version:     src.TargetRevision,
			ReleaseName: src.Helm.ReleaseName,
		}
		if len(src.Helm.ValueFiles) > 0 {
			chart.ValuesFile = resolveValuesFilePath(src.Helm.ValueFiles[0], appDir)
		}
		charts = append(charts, chart)
	}

	return charts
}

// resolveValuesFilePath resolves a $values/ prefixed path to a relative path within the app directory.
// Example: "$values/ovh/clusters/apps-dev-1/ja-platform/cert-manager/values.yaml"
//
//	with appDir "ovh/clusters/apps-dev-1/ja-platform/cert-manager"
//	→ valuesFileName
//
// Returns "" if the path cannot be resolved (doesn't match app directory prefix).
func resolveValuesFilePath(valuesRef, appDir string) string {
	path := strings.TrimPrefix(valuesRef, "$values/")
	if path == valuesRef {
		return path // no $values/ prefix — return as-is
	}
	prefix := appDir + "/"
	if !strings.HasPrefix(path, prefix) {
		return "" // values file is outside the app directory
	}
	return strings.TrimPrefix(path, prefix)
}

// ListApps returns a flat list of all applications, optionally filtered.
// Leverages the K8sConfigurationService cache (no additional GitHub calls).
// Does NOT include releases or resources — use app get for details.
func (svc *DeploymentService) ListApps(ctx context.Context, input ListAppsInput) (*ListAppsOutput, error) {
	configs, err := svc.k8sConfigSvc.ListAllStale(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list configurations: %w", err)
	}

	var apps []AppSummary
	for _, cfg := range configs {
		if input.Group != "" && cfg.Group != input.Group {
			continue
		}
		if input.ProjectID != "" && cfg.ID != input.ProjectID {
			continue
		}

		for _, app := range cfg.Apps {
			if input.Cluster != "" && app.Cluster != input.Cluster {
				continue
			}
			if input.Provider != "" && app.Provider != input.Provider {
				continue
			}

			apps = append(apps, AppSummary{
				Name:      app.Name,
				Cluster:   app.Cluster,
				Provider:  app.Provider,
				ProjectID: cfg.ID,
				Group:     cfg.Group,
			})
		}
	}

	total := len(apps)

	// Apply pagination if requested
	page := input.Page
	perPage := input.PerPage
	if page > 0 && perPage > 0 {
		start := (page - 1) * perPage
		if start >= len(apps) {
			apps = nil
		} else {
			end := start + perPage
			if end > len(apps) {
				end = len(apps)
			}
			apps = apps[start:end]
		}
	}

	svc.logger.Info().
		Int("total", total).
		Int("returned", len(apps)).
		Str("group_filter", input.Group).
		Str("cluster_filter", input.Cluster).
		Str("project_filter", input.ProjectID).
		Msg("Listed applications")

	return &ListAppsOutput{
		Apps:    apps,
		Total:   total,
		Page:    page,
		PerPage: perPage,
	}, nil
}

// parseArgoSourceChart extracts chart info from an ArgoCD Application manifest.
// For multi-source apps (spec.sources), it finds the source that contains a "chart:" field
// and extracts repoURL/targetRevision only from that same source block.
func parseArgoSourceChart(yamlContent string) (name, repo, version string) {
	lines := strings.Split(yamlContent, "\n")

	// Track per-block fields. In a YAML list under "sources:", each "- " resets the block.
	var blockName, blockRepo, blockVersion string
	inSources := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Detect sources: list
		if trimmed == "sources:" {
			inSources = true
			continue
		}

		// Handle single source (spec.source.chart)
		if !inSources {
			switch {
			case strings.HasPrefix(trimmed, "chart:"):
				name = strings.TrimSpace(strings.TrimPrefix(trimmed, "chart:"))
			case strings.HasPrefix(trimmed, "repoURL:"):
				repo = strings.TrimSpace(strings.TrimPrefix(trimmed, "repoURL:"))
			case strings.HasPrefix(trimmed, "targetRevision:"):
				version = strings.TrimSpace(strings.TrimPrefix(trimmed, "targetRevision:"))
			}
			continue
		}

		// Inside sources: list — detect new list item
		if strings.HasPrefix(trimmed, "- ") {
			// Save previous block if it had a chart
			if blockName != "" {
				return blockName, blockRepo, blockVersion
			}
			// Reset block and parse the first field on the "- " line
			blockName, blockRepo, blockVersion = "", "", ""
			// The "- " prefix may contain a field, e.g. "- chart: foo"
			inner := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
			trimmed = inner
		}

		// Parse fields within current source block
		switch {
		case strings.HasPrefix(trimmed, "chart:"):
			blockName = strings.TrimSpace(strings.TrimPrefix(trimmed, "chart:"))
		case strings.HasPrefix(trimmed, "repoURL:"):
			blockRepo = strings.TrimSpace(strings.TrimPrefix(trimmed, "repoURL:"))
		case strings.HasPrefix(trimmed, "targetRevision:"):
			blockVersion = strings.TrimSpace(strings.TrimPrefix(trimmed, "targetRevision:"))
		}
	}

	// Check the last block
	if blockName != "" {
		return blockName, blockRepo, blockVersion
	}

	return name, repo, version
}
