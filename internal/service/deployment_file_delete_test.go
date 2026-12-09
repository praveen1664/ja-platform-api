package service

import (
	"strings"
	"testing"
)

func TestRemoveHelmChartByValuesFile(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		file      string
		wantLines string
	}{
		{
			name:      "remove single helmChart entry removes header and block",
			input:     "helmCharts:\n  - name: oauth2-proxy\n    repo: https://example.com\n    version: 1.0.0\n    releaseName: oauth2-proxy\n    valuesFile: values.oauth2-proxy.yaml",
			file:      "values.oauth2-proxy.yaml",
			wantLines: "",
		},
		{
			name: "multiple chart entries, only remove the matching one",
			input: `helmCharts:
  - name: oauth2-proxy
    repo: https://example.com
    version: 1.0.0
    valuesFile: values.oauth2-proxy.yaml
  - name: nginx
    repo: https://example.com
    version: 2.0.0
    valuesFile: values.nginx.yaml`,
			file: "values.oauth2-proxy.yaml",
			wantLines: `helmCharts:
  - name: nginx
    repo: https://example.com
    version: 2.0.0
    valuesFile: values.nginx.yaml`,
		},
		{
			name: "no matching valuesFile - lines unchanged",
			input: `helmCharts:
  - name: oauth2-proxy
    repo: https://example.com
    version: 1.0.0
    valuesFile: values.oauth2-proxy.yaml`,
			file: "values.nonexistent.yaml",
			wantLines: `helmCharts:
  - name: oauth2-proxy
    repo: https://example.com
    version: 1.0.0
    valuesFile: values.oauth2-proxy.yaml`,
		},
		{
			name: "remove last chart entry removes helmCharts header too",
			input: `resources:
  - namespace.yaml
helmCharts:
  - name: oauth2-proxy
    repo: https://example.com
    version: 1.0.0
    valuesFile: values.oauth2-proxy.yaml`,
			file: "values.oauth2-proxy.yaml",
			wantLines: `resources:
  - namespace.yaml`,
		},
		{
			name: "file with no helmCharts section - unchanged",
			input: `resources:
  - namespace.yaml
  - configmap.yaml`,
			file: "values.oauth2-proxy.yaml",
			wantLines: `resources:
  - namespace.yaml
  - configmap.yaml`,
		},
		{
			name: "mixed content: resources + helmCharts, only chart removed",
			input: `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: myapp
resources:
  - namespace.yaml
  - configmap.yaml
helmCharts:
  - name: myapp
    repo: https://example.com
    version: 1.0.0
    releaseName: myapp
    valuesFile: values.myapp.yaml
  - name: redis
    repo: https://example.com
    version: 3.0.0
    valuesFile: values.redis.yaml`,
			file: "values.myapp.yaml",
			wantLines: `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: myapp
resources:
  - namespace.yaml
  - configmap.yaml
helmCharts:
  - name: redis
    repo: https://example.com
    version: 3.0.0
    valuesFile: values.redis.yaml`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := strings.Split(tt.input, "\n")
			got := removeHelmChartByValuesFile(lines, tt.file)
			gotStr := strings.Join(got, "\n")
			if gotStr != tt.wantLines {
				t.Errorf("removeHelmChartByValuesFile() =\n%s\n\nwant:\n%s", gotStr, tt.wantLines)
			}
		})
	}
}

func TestRemoveFileFromKustomization(t *testing.T) {
	tests := []struct {
		name    string
		content string
		file    string
		want    string
	}{
		{
			name: "remove resource reference",
			content: `resources:
  - namespace.yaml
  - configmap.yaml`,
			file: "configmap.yaml",
			want: `resources:
  - namespace.yaml`,
		},
		{
			name: "remove resource with ./ prefix",
			content: `resources:
  - ./namespace.yaml
  - ./configmap.yaml`,
			file: "configmap.yaml",
			want: `resources:
  - ./namespace.yaml`,
		},
		{
			name: "remove helmChart by valuesFile through wrapper",
			content: `resources:
  - namespace.yaml
helmCharts:
  - name: myapp
    repo: https://example.com
    version: 1.0.0
    valuesFile: values.myapp.yaml`,
			file: "values.myapp.yaml",
			want: `resources:
  - namespace.yaml`,
		},
		{
			name: "no matching file - unchanged",
			content: `resources:
  - namespace.yaml`,
			file: "nonexistent.yaml",
			want: `resources:
  - namespace.yaml`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := removeFileFromKustomization(tt.content, tt.file)
			if got != tt.want {
				t.Errorf("removeFileFromKustomization() =\n%s\n\nwant:\n%s", got, tt.want)
			}
		})
	}
}
