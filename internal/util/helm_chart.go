package util

import (
	"gopkg.in/yaml.v3"
)

// HelmChartInfo holds information about a Helm chart extracted from YAML.
type HelmChartInfo struct {
	Name        string
	Repo        string
	Version     string
	ReleaseName string // releaseName from kustomization helmCharts entry
	ValuesFile  string // valuesFile from kustomization helmCharts entry
}

// kustomizationHelmCharts is the YAML structure for parsing helmCharts from kustomization.yaml.
// Uses proper YAML parsing to handle anchors, aliases, and merge keys (<<: *base).
type kustomizationHelmCharts struct {
	HelmCharts []helmChartEntry `yaml:"helmCharts"`
}

type helmChartEntry struct {
	Name        string `yaml:"name"`
	Repo        string `yaml:"repo"`
	Version     string `yaml:"version"`
	ReleaseName string `yaml:"releaseName"`
	ValuesFile  string `yaml:"valuesFile"`
}

// ParseHelmCharts extracts Helm chart information from a kustomization.yaml.
// Uses proper YAML parsing to handle anchors, aliases, and merge keys.
func ParseHelmCharts(yamlContent string) []HelmChartInfo {
	var kust kustomizationHelmCharts
	if err := yaml.Unmarshal([]byte(yamlContent), &kust); err != nil {
		return nil
	}

	var charts []HelmChartInfo
	for _, entry := range kust.HelmCharts {
		if entry.Name == "" || entry.Repo == "" {
			continue
		}
		charts = append(charts, HelmChartInfo(entry))
	}

	return charts
}

// ExtractValuesFileNames extracts values file names from all helmCharts entries.
func ExtractValuesFileNames(yamlContent string) []string {
	charts := ParseHelmCharts(yamlContent)
	var valuesFiles []string
	for _, c := range charts {
		if c.ValuesFile != "" {
			valuesFiles = append(valuesFiles, c.ValuesFile)
		}
	}
	return valuesFiles
}
