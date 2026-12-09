package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
)

func TestParseArgoSourceCharts(t *testing.T) {
	tests := []struct {
		name   string
		yaml   string
		appDir string
		want   []ArgoSourceChart
	}{
		{
			name: "single chart with values file (cert-manager)",
			yaml: `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - chart: cert-manager
      repoURL: https://charts.jetstack.io
      targetRevision: v1.19.4
      helm:
        releaseName: cert-manager
        valueFiles:
          - $values/ovh/clusters/apps-dev-1/ja-platform/cert-manager/values.yaml
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: ovh/clusters/apps-dev-1/ja-platform/cert-manager
      targetRevision: main
      ref: values`,
			appDir: "ovh/clusters/apps-dev-1/ja-platform/cert-manager",
			want: []ArgoSourceChart{
				{ChartName: "cert-manager", Repo: "https://charts.jetstack.io", Version: "v1.19.4", ReleaseName: "cert-manager", ValuesFile: "values.yaml"},
			},
		},
		{
			name: "multiple charts (istio)",
			yaml: `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - chart: base
      repoURL: https://istio-release.storage.googleapis.com/charts
      targetRevision: 1.28.1
      helm:
        releaseName: istio-base
    - chart: istiod
      repoURL: https://istio-release.storage.googleapis.com/charts
      targetRevision: 1.28.1
      helm:
        releaseName: istiod
        valueFiles:
          - $values/ovh/clusters/apps-dev-1/ja-platform/istio/values.istiod.yaml
    - chart: cni
      repoURL: https://istio-release.storage.googleapis.com/charts
      targetRevision: 1.28.1
      helm:
        releaseName: istio-cni
        valueFiles:
          - $values/ovh/clusters/apps-dev-1/ja-platform/istio/values.istio-cni.yaml
    - chart: ztunnel
      repoURL: https://istio-release.storage.googleapis.com/charts
      targetRevision: 1.28.1
      helm:
        releaseName: ztunnel
        valueFiles:
          - $values/ovh/clusters/apps-dev-1/ja-platform/istio/values.ztunnel.yaml
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: ovh/clusters/apps-dev-1/ja-platform/istio
      targetRevision: main
      ref: values`,
			appDir: "ovh/clusters/apps-dev-1/ja-platform/istio",
			want: []ArgoSourceChart{
				{ChartName: "base", Repo: "https://istio-release.storage.googleapis.com/charts", Version: "1.28.1", ReleaseName: "istio-base", ValuesFile: ""},
				{ChartName: "istiod", Repo: "https://istio-release.storage.googleapis.com/charts", Version: "1.28.1", ReleaseName: "istiod", ValuesFile: "values.istiod.yaml"},
				{ChartName: "cni", Repo: "https://istio-release.storage.googleapis.com/charts", Version: "1.28.1", ReleaseName: "istio-cni", ValuesFile: "values.istio-cni.yaml"},
				{ChartName: "ztunnel", Repo: "https://istio-release.storage.googleapis.com/charts", Version: "1.28.1", ReleaseName: "ztunnel", ValuesFile: "values.ztunnel.yaml"},
			},
		},
		{
			name: "no charts (longhorn - directory source only)",
			yaml: `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: ovh/clusters/apps-dev-1/ja-platform/longhorn
      targetRevision: main`,
			appDir: "ovh/clusters/apps-dev-1/ja-platform/longhorn",
			want:   nil,
		},
		{
			name: "single source legacy format",
			yaml: `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  source:
    chart: nginx
    repoURL: https://charts.bitnami.com/bitnami
    targetRevision: 15.0.0
    helm:
      releaseName: nginx`,
			appDir: "ovh/clusters/apps-dev-1/ja-platform/nginx",
			want: []ArgoSourceChart{
				{ChartName: "nginx", Repo: "https://charts.bitnami.com/bitnami", Version: "15.0.0", ReleaseName: "nginx", ValuesFile: ""},
			},
		},
		{
			name: "values file outside app dir resolves to empty",
			yaml: `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - chart: foo
      repoURL: https://example.com
      targetRevision: 1.0.0
      helm:
        releaseName: foo
        valueFiles:
          - $values/different/path/values.yaml
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      ref: values`,
			appDir: "ovh/clusters/apps-dev-1/ja-platform/myapp",
			want: []ArgoSourceChart{
				{ChartName: "foo", Repo: "https://example.com", Version: "1.0.0", ReleaseName: "foo", ValuesFile: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseArgoSourceCharts(tt.yaml, tt.appDir)
			if len(got) != len(tt.want) {
				t.Fatalf("parseArgoSourceCharts() returned %d charts, want %d", len(got), len(tt.want))
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("chart[%d] = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestResolveValuesFilePath(t *testing.T) {
	tests := []struct {
		name      string
		valuesRef string
		appDir    string
		want      string
	}{
		{
			name:      "standard resolution",
			valuesRef: "$values/ovh/clusters/apps-dev-1/ja-platform/cert-manager/values.yaml",
			appDir:    "ovh/clusters/apps-dev-1/ja-platform/cert-manager",
			want:      "values.yaml",
		},
		{
			name:      "nested values file",
			valuesRef: "$values/ovh/clusters/apps-dev-1/ja-platform/app/config/values.yaml",
			appDir:    "ovh/clusters/apps-dev-1/ja-platform/app",
			want:      "config/values.yaml",
		},
		{
			name:      "path outside app dir",
			valuesRef: "$values/different/path/values.yaml",
			appDir:    "ovh/clusters/apps-dev-1/ja-platform/myapp",
			want:      "",
		},
		{
			name:      "no $values prefix",
			valuesRef: "values.yaml",
			appDir:    "ovh/clusters/apps-dev-1/ja-platform/myapp",
			want:      "values.yaml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveValuesFilePath(tt.valuesRef, tt.appDir)
			if got != tt.want {
				t.Errorf("resolveValuesFilePath(%q, %q) = %q, want %q", tt.valuesRef, tt.appDir, got, tt.want)
			}
		})
	}
}

func TestParseArgoSourceChart(t *testing.T) {
	tests := []struct {
		name        string
		yaml        string
		wantName    string
		wantRepo    string
		wantVersion string
	}{
		{
			name: "single source with chart",
			yaml: `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  source:
    chart: echo
    repoURL: https://charts.example.com
    targetRevision: 1.0.0`,
			wantName:    "echo",
			wantRepo:    "https://charts.example.com",
			wantVersion: "1.0.0",
		},
		{
			name: "multi-source with chart in first source",
			yaml: `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - chart: litellm
      repoURL: oci://docker.litellm.ai/berriai/litellm-helm
      targetRevision: 1.82.3-stable
      helm:
        releaseName: litellm
        valueFiles:
          - $values/aws/clusters/tools-prod-1/ja-platform/litellm/values.yaml
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: aws/clusters/tools-prod-1/ja-platform/litellm
      targetRevision: main
      ref: values`,
			wantName:    "litellm",
			wantRepo:    "oci://docker.litellm.ai/berriai/litellm-helm",
			wantVersion: "1.82.3-stable",
		},
		{
			name: "multi-source with chart in second source",
			yaml: `spec:
  sources:
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      targetRevision: main
      ref: values
    - chart: my-chart
      repoURL: oci://registry.example.com/charts
      targetRevision: 2.0.0`,
			wantName:    "my-chart",
			wantRepo:    "oci://registry.example.com/charts",
			wantVersion: "2.0.0",
		},
		{
			name: "multi-source with no chart (git-only)",
			yaml: `spec:
  sources:
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: some/path
      targetRevision: main
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: other/path
      targetRevision: main`,
			wantName:    "",
			wantRepo:    "",
			wantVersion: "",
		},
		{
			name:        "no source at all",
			yaml:        `apiVersion: argoproj.io/v1alpha1`,
			wantName:    "",
			wantRepo:    "",
			wantVersion: "",
		},
		{
			name: "kustomization.yaml with no chart fields",
			yaml: `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: litellm
resources:
  - namespace.yaml
  - pdb.yaml`,
			wantName:    "",
			wantRepo:    "",
			wantVersion: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, repo, version := parseArgoSourceChart(tt.yaml)
			if name != tt.wantName {
				t.Errorf("name = %q, want %q", name, tt.wantName)
			}
			if repo != tt.wantRepo {
				t.Errorf("repo = %q, want %q", repo, tt.wantRepo)
			}
			if version != tt.wantVersion {
				t.Errorf("version = %q, want %q", version, tt.wantVersion)
			}
		})
	}
}

func TestListApps_UsesListAllStale(t *testing.T) {
	staleCallCount := 0
	blockingCallCount := 0

	mockK8s := &MockK8sConfigService{
		ListAllStaleFunc: func(ctx context.Context) ([]domain.K8sConfiguration, error) {
			staleCallCount++
			return []domain.K8sConfiguration{
				{ID: "group-app1", Name: "app1", Group: "group", Apps: []domain.K8sApp{
					{Name: "echo", Cluster: "dev-1", Provider: "aws"},
				}},
			}, nil
		},
		ListAllFunc: func(ctx context.Context) ([]domain.K8sConfiguration, error) {
			blockingCallCount++
			return nil, nil
		},
	}

	svc := &DeploymentService{
		k8sConfigSvc: mockK8s,
		logger:       log.With().Str("test", "listapps").Logger(),
	}

	output, err := svc.ListApps(context.Background(), ListAppsInput{})
	if err != nil {
		t.Fatalf("ListApps() error = %v", err)
	}
	if len(output.Apps) != 1 {
		t.Fatalf("ListApps() returned %d apps, want 1", len(output.Apps))
	}
	if staleCallCount != 1 {
		t.Errorf("ListAllStale called %d times, want 1", staleCallCount)
	}
	if blockingCallCount != 0 {
		t.Errorf("ListAll (blocking) called %d times, want 0", blockingCallCount)
	}
}

func TestListApps_Pagination(t *testing.T) {
	// Create 10 apps
	var apps []domain.K8sApp
	for i := range 10 {
		apps = append(apps, domain.K8sApp{
			Name: fmt.Sprintf("app-%02d", i), Cluster: "dev-1", Provider: "aws",
		})
	}

	mockK8s := &MockK8sConfigService{
		ListAllStaleFunc: func(ctx context.Context) ([]domain.K8sConfiguration, error) {
			return []domain.K8sConfiguration{
				{ID: "group-proj", Name: "proj", Group: "group", Apps: apps},
			}, nil
		},
	}

	svc := &DeploymentService{
		k8sConfigSvc: mockK8s,
		logger:       log.With().Str("test", "pagination").Logger(),
	}

	tests := []struct {
		name      string
		page      int
		perPage   int
		wantCount int
		wantTotal int
		wantPage  int
	}{
		{name: "no pagination returns all", page: 0, perPage: 0, wantCount: 10, wantTotal: 10, wantPage: 0},
		{name: "first page of 3", page: 1, perPage: 3, wantCount: 3, wantTotal: 10, wantPage: 1},
		{name: "second page of 3", page: 2, perPage: 3, wantCount: 3, wantTotal: 10, wantPage: 2},
		{name: "last partial page", page: 4, perPage: 3, wantCount: 1, wantTotal: 10, wantPage: 4},
		{name: "page beyond end", page: 5, perPage: 3, wantCount: 0, wantTotal: 10, wantPage: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := svc.ListApps(context.Background(), ListAppsInput{Page: tt.page, PerPage: tt.perPage})
			if err != nil {
				t.Fatalf("ListApps() error = %v", err)
			}
			if len(output.Apps) != tt.wantCount {
				t.Errorf("got %d apps, want %d", len(output.Apps), tt.wantCount)
			}
			if output.Total != tt.wantTotal {
				t.Errorf("got total=%d, want %d", output.Total, tt.wantTotal)
			}
			if output.Page != tt.wantPage {
				t.Errorf("got page=%d, want %d", output.Page, tt.wantPage)
			}
		})
	}
}
