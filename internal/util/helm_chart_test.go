package util

import (
	"testing"
)

func TestParseHelmCharts(t *testing.T) {
	tests := []struct {
		name     string
		yaml     string
		expected []HelmChartInfo
	}{
		{
			name: "single chart with all fields",
			yaml: `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
helmCharts:
  - name: generic-app
    repo: https://justadvancetechnology.github.io/helm-charts
    version: 2.0.0
    releaseName: my-app
    valuesFile: values.yaml
`,
			expected: []HelmChartInfo{
				{Name: "generic-app", Repo: "https://justadvancetechnology.github.io/helm-charts", Version: "2.0.0", ReleaseName: "my-app", ValuesFile: "values.yaml"},
			},
		},
		{
			name: "multi-release with releaseName and valuesFile",
			yaml: `helmCharts:
  - name: generic-app
    repo: https://justadvancetechnology.github.io/helm-charts
    version: 1.1.17
    releaseName: exec-agent
    valuesFile: exec_agent.values.yaml
  - name: postgresql
    repo: oci://bitnami
    version: 16.7.27
    releaseName: postgresql
    valuesFile: postgresql.values.yaml
`,
			expected: []HelmChartInfo{
				{Name: "generic-app", Repo: "https://justadvancetechnology.github.io/helm-charts", Version: "1.1.17", ReleaseName: "exec-agent", ValuesFile: "exec_agent.values.yaml"},
				{Name: "postgresql", Repo: "oci://bitnami", Version: "16.7.27", ReleaseName: "postgresql", ValuesFile: "postgresql.values.yaml"},
			},
		},
		{
			name: "multiple charts",
			yaml: `helmCharts:
  - name: generic-app
    repo: https://justadvancetechnology.github.io/helm-charts
    version: 1.1.17
  - name: dagster
    repo: https://dagster-io.github.io/helm
    version: 1.12.3
`,
			expected: []HelmChartInfo{
				{Name: "generic-app", Repo: "https://justadvancetechnology.github.io/helm-charts", Version: "1.1.17"},
				{Name: "dagster", Repo: "https://dagster-io.github.io/helm", Version: "1.12.3"},
			},
		},
		{
			name: "chart without version",
			yaml: `helmCharts:
  - name: loki
    repo: https://grafana.github.io/helm-charts
`,
			expected: []HelmChartInfo{
				{Name: "loki", Repo: "https://grafana.github.io/helm-charts", Version: ""},
			},
		},
		{
			name: "no helmCharts section",
			yaml: `apiVersion: v1
kind: ConfigMap
metadata:
  name: test
`,
			expected: nil,
		},
		{
			name: "empty helmCharts section",
			yaml: `helmCharts:
otherKey: value
`,
			expected: nil,
		},
		{
			name: "chart missing repo is skipped",
			yaml: `helmCharts:
  - name: incomplete-chart
    version: 1.0.0
`,
			expected: nil,
		},
		{
			name: "chart missing name is skipped",
			yaml: `helmCharts:
  - repo: https://example.com/charts
    version: 1.0.0
`,
			expected: nil,
		},
		{
			name: "helmCharts section ends at non-indented line",
			yaml: `helmCharts:
  - name: my-chart
    repo: https://example.com/charts
    version: 1.0.0
resources:
  - namespace.yaml
`,
			expected: []HelmChartInfo{
				{Name: "my-chart", Repo: "https://example.com/charts", Version: "1.0.0"},
			},
		},
		{
			name:     "empty input",
			yaml:     "",
			expected: nil,
		},
		{
			name: "YAML anchors and merge keys (sloth pattern)",
			yaml: `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: &namespace monitoring
helmCharts:
  - &base
    name: sloth
    repo: https://slok.github.io/sloth
    version: 0.15.0
    releaseName: sloth-30d
    valuesFile: values.sloth-30d.yaml
    namespace: *namespace
    includeCRDs: true
    additionalValuesFiles:
      - values.yaml
  - <<: *base
    valuesFile: values.sloth-1d.yaml
    releaseName: sloth-1d
    includeCRDs: false
`,
			expected: []HelmChartInfo{
				{Name: "sloth", Repo: "https://slok.github.io/sloth", Version: "0.15.0", ReleaseName: "sloth-30d", ValuesFile: "values.sloth-30d.yaml"},
				{Name: "sloth", Repo: "https://slok.github.io/sloth", Version: "0.15.0", ReleaseName: "sloth-1d", ValuesFile: "values.sloth-1d.yaml"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseHelmCharts(tt.yaml)

			if len(result) != len(tt.expected) {
				t.Fatalf("ParseHelmCharts() returned %d charts, want %d", len(result), len(tt.expected))
			}

			for i, chart := range result {
				if chart.Name != tt.expected[i].Name {
					t.Errorf("chart[%d].Name = %q, want %q", i, chart.Name, tt.expected[i].Name)
				}
				if chart.Repo != tt.expected[i].Repo {
					t.Errorf("chart[%d].Repo = %q, want %q", i, chart.Repo, tt.expected[i].Repo)
				}
				if chart.Version != tt.expected[i].Version {
					t.Errorf("chart[%d].Version = %q, want %q", i, chart.Version, tt.expected[i].Version)
				}
				if chart.ReleaseName != tt.expected[i].ReleaseName {
					t.Errorf("chart[%d].ReleaseName = %q, want %q", i, chart.ReleaseName, tt.expected[i].ReleaseName)
				}
				if chart.ValuesFile != tt.expected[i].ValuesFile {
					t.Errorf("chart[%d].ValuesFile = %q, want %q", i, chart.ValuesFile, tt.expected[i].ValuesFile)
				}
			}
		})
	}
}

func TestExtractValuesFileNames(t *testing.T) {
	tests := []struct {
		name     string
		yaml     string
		expected []string
	}{
		{
			name: "single valuesFile",
			yaml: `helmCharts:
  - name: generic-app
    repo: https://justadvancetechnology.github.io/helm-charts
    version: 2.0.0
    valuesFile: values.yaml
`,
			expected: []string{"values.yaml"},
		},
		{
			name: "multiple charts with valuesFile",
			yaml: `helmCharts:
  - name: app1
    repo: https://example.com/charts
    version: 1.0.0
    valuesFile: app1-values.yaml
  - name: app2
    repo: https://example.com/charts
    version: 2.0.0
    valuesFile: app2-values.yaml
`,
			expected: []string{"app1-values.yaml", "app2-values.yaml"},
		},
		{
			name: "chart without valuesFile",
			yaml: `helmCharts:
  - name: generic-app
    repo: https://justadvancetechnology.github.io/helm-charts
    version: 1.0.0
`,
			expected: nil,
		},
		{
			name: "no helmCharts section",
			yaml: `apiVersion: v1
kind: ConfigMap
`,
			expected: nil,
		},
		{
			name: "mixed charts with and without valuesFile",
			yaml: `helmCharts:
  - name: app1
    repo: https://example.com/charts
    valuesFile: custom-values.yaml
  - name: app2
    repo: https://example.com/charts
`,
			expected: []string{"custom-values.yaml"},
		},
		{
			name:     "empty input",
			yaml:     "",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractValuesFileNames(tt.yaml)

			if len(result) != len(tt.expected) {
				t.Fatalf("ExtractValuesFileNames() returned %d files, want %d", len(result), len(tt.expected))
			}

			for i, file := range result {
				if file != tt.expected[i] {
					t.Errorf("file[%d] = %q, want %q", i, file, tt.expected[i])
				}
			}
		})
	}
}
