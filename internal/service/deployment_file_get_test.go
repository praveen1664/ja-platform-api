package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	gogithub "github.com/google/go-github/v79/github"
	"github.com/rs/zerolog/log"

	github "github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// mockGitHubForFileGet stubs GitHub methods needed by FileGet.
// Only GetFile and ListDirectoryFiles have real behavior; everything else is a no-op.
type mockGitHubForFileGet struct {
	files    map[string]string            // path → content
	dirFiles map[string][]github.FileInfo // dir → files
}

func (m *mockGitHubForFileGet) GetFile(_ context.Context, _, _, path, _ string) (content, sha string, err error) {
	if content, ok := m.files[path]; ok {
		return content, "sha", nil
	}
	return "", "", fmt.Errorf("not found: %s", path)
}

func (m *mockGitHubForFileGet) ListDirectoryFiles(_ context.Context, _, _, dir, _ string) ([]github.FileInfo, error) {
	if files, ok := m.dirFiles[dir]; ok {
		return files, nil
	}
	return nil, nil
}

// --- No-op stubs for the rest of GitHubServiceInterface ---

func (m *mockGitHubForFileGet) IsRepoAllowed(_, _ string) bool { return true }

func (m *mockGitHubForFileGet) GetRepository(_ context.Context, _, _ string) (*gogithub.Repository, error) {
	return &gogithub.Repository{DefaultBranch: gogithub.Ptr("main")}, nil
}

func (m *mockGitHubForFileGet) GetBranch(_ context.Context, _, _, _ string) (*gogithub.Branch, error) {
	return nil, nil
}
func (m *mockGitHubForFileGet) CreateBranch(_ context.Context, _, _, _, _ string) error { return nil }
func (m *mockGitHubForFileGet) DeleteBranch(_ context.Context, _, _, _ string) error    { return nil }
func (m *mockGitHubForFileGet) CreateFile(_ context.Context, _, _, _, _, _, _ string) error {
	return nil
}

func (m *mockGitHubForFileGet) UpdateFile(_ context.Context, _, _, _, _, _, _, _ string) error {
	return nil
}

func (m *mockGitHubForFileGet) ListDirectories(_ context.Context, _, _, _, _ string) ([]string, error) {
	return nil, nil
}

func (m *mockGitHubForFileGet) GetTree(_ context.Context, _, _, _ string, _ bool) ([]github.TreeEntry, error) {
	var entries []github.TreeEntry
	for _, files := range m.dirFiles {
		for _, f := range files {
			entries = append(entries, github.TreeEntry{Path: f.Path, Type: "blob"})
		}
	}
	return entries, nil
}

func (m *mockGitHubForFileGet) CreateFilesAsCommit(_ context.Context, _, _, _, _ string, _ []github.NewFileEntry) error {
	return nil
}

func (m *mockGitHubForFileGet) GetPullRequest(_ context.Context, _, _ string, _ int) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForFileGet) ListOpenPullRequests(_ context.Context, _, _ string) ([]*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForFileGet) ListPullRequestsByLabels(_ context.Context, _, _, _ string, _ []string) ([]*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForFileGet) GetPullRequestStatus(_ context.Context, _, _ string, _ int) (*PullRequestStatus, error) {
	return nil, nil
}

func (m *mockGitHubForFileGet) ListPullRequests(_ context.Context, _, _, _ string, _ []string) ([]PullRequestStatus, error) {
	return nil, nil
}

func (m *mockGitHubForFileGet) CreatePullRequest(_ context.Context, _, _, _, _, _, _ string) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForFileGet) CreateDraftPullRequest(_ context.Context, _, _, _, _, _, _ string) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubForFileGet) ClosePullRequest(_ context.Context, _, _ string, _ int) error {
	return nil
}

func (m *mockGitHubForFileGet) MergePullRequest(_ context.Context, _, _ string, _ int, _, _ string) error {
	return nil
}

func (m *mockGitHubForFileGet) AddLabelsToPullRequest(_ context.Context, _, _ string, _ int, _ []string) error {
	return nil
}

func (m *mockGitHubForFileGet) UpdatePullRequestBody(_ context.Context, _, _ string, _ int, _ string) error {
	return nil
}

func (m *mockGitHubForFileGet) MarkPullRequestReady(_ context.Context, _, _ string, _ int) error {
	return nil
}

func (m *mockGitHubForFileGet) ListPullRequestReviews(_ context.Context, _, _ string, _ int) ([]*gogithub.PullRequestReview, error) {
	return nil, nil
}

func (m *mockGitHubForFileGet) GetPullRequestBranch(_ context.Context, _, _ string, _ int) (headBranch, baseBranch string, err error) {
	return "", "", nil
}

func (m *mockGitHubForFileGet) GetCombinedCheckStatus(_ context.Context, _, _, _ string) (string, []*github.CheckStatus, error) {
	return "", nil, nil
}

func (m *mockGitHubForFileGet) EnableAutoMerge(_ context.Context, _, _ string, _ int, _ string) error {
	return nil
}

func (m *mockGitHubForFileGet) DisableAutoMerge(_ context.Context, _, _ string, _ int) error {
	return nil
}

func (m *mockGitHubForFileGet) DeleteFile(_ context.Context, _, _, _, _, _, _ string) error {
	return nil
}

func newTestDeploymentService(gh GitHubServiceInterface, k8sCfg K8sConfigurationServiceInterface) *DeploymentService {
	return &DeploymentService{
		github:       gh,
		k8sConfigSvc: k8sCfg,
		gitOpsRepo:   types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"},
		logger:       log.With().Str("service", "test").Logger(),
	}
}

func TestFileGet_ListMode_Pattern2(t *testing.T) {
	gh := &mockGitHubForFileGet{
		files: map[string]string{
			"ovh/clusters/apps-dev-1/ja-platform/app-cert-manager.yaml": `apiVersion: argoproj.io/v1alpha1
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
			"ovh/clusters/apps-dev-1/ja-platform/cert-manager/kustomization.yaml": `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: cert-manager
resources:
  - infisical-secret.yaml`,
		},
		dirFiles: map[string][]github.FileInfo{
			"ovh/clusters/apps-dev-1/ja-platform/cert-manager": {
				{Path: "ovh/clusters/apps-dev-1/ja-platform/cert-manager/values.yaml"},
				{Path: "ovh/clusters/apps-dev-1/ja-platform/cert-manager/infisical-secret.yaml"},
				{Path: "ovh/clusters/apps-dev-1/ja-platform/cert-manager/kustomization.yaml"},
			},
		},
	}

	k8sCfg := &MockK8sConfigService{
		GetByIDFunc: func(_ context.Context, id string) (*domain.K8sConfiguration, error) {
			if id == "ja-platform" {
				return &domain.K8sConfiguration{ID: "ja-platform", Group: "ja", Apps: []domain.K8sApp{
					{Name: "cert-manager", Cluster: "apps-dev-1", Provider: "ovh"},
				}}, nil
			}
			return nil, errors.New("not found")
		},
	}

	svc := newTestDeploymentService(gh, k8sCfg)

	out, err := svc.FileGet(context.Background(), FileGetInput{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "ja-platform", AppName: "cert-manager",
	})
	if err != nil {
		t.Fatalf("FileGet() error: %v", err)
	}

	if out.Name != "cert-manager" {
		t.Errorf("Name = %q, want cert-manager", out.Name)
	}
	if out.Group != "ja" {
		t.Errorf("Group = %q, want ja", out.Group)
	}
	if len(out.Releases) != 1 {
		t.Fatalf("got %d releases, want 1", len(out.Releases))
	}
	if out.Releases[0].ChartName != "cert-manager" {
		t.Errorf("release chart = %q, want cert-manager", out.Releases[0].ChartName)
	}
	if len(out.Files) != 2 {
		t.Fatalf("got %d files, want 2", len(out.Files))
	}
	for _, f := range out.Files {
		if len(f.Values) > 0 || f.Content != "" {
			t.Errorf("file %v has content in list mode", f.Path)
		}
	}
}

func TestFileGet_ListMode_MultiChart(t *testing.T) {
	gh := &mockGitHubForFileGet{
		files: map[string]string{
			"ovh/clusters/apps-dev-1/ja-platform/app-istio.yaml": `apiVersion: argoproj.io/v1alpha1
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
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: ovh/clusters/apps-dev-1/ja-platform/istio
      targetRevision: main
      ref: values`,
			"ovh/clusters/apps-dev-1/ja-platform/istio/kustomization.yaml": `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: istio-system
resources:
  - monitoring.yaml`,
		},
		dirFiles: map[string][]github.FileInfo{
			"ovh/clusters/apps-dev-1/ja-platform/istio": {
				{Path: "ovh/clusters/apps-dev-1/ja-platform/istio/values.istiod.yaml"},
				{Path: "ovh/clusters/apps-dev-1/ja-platform/istio/monitoring.yaml"},
				{Path: "ovh/clusters/apps-dev-1/ja-platform/istio/kustomization.yaml"},
			},
		},
	}

	k8sCfg := &MockK8sConfigService{
		GetByIDFunc: func(_ context.Context, _ string) (*domain.K8sConfiguration, error) {
			return &domain.K8sConfiguration{Group: "ja"}, nil
		},
	}

	k8sCfg.GetByIDFunc = func(_ context.Context, _ string) (*domain.K8sConfiguration, error) {
		return &domain.K8sConfiguration{Group: "ja", Apps: []domain.K8sApp{
			{Name: "istio", Cluster: "apps-dev-1", Provider: "ovh"},
		}}, nil
	}

	svc := newTestDeploymentService(gh, k8sCfg)
	out, err := svc.FileGet(context.Background(), FileGetInput{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "ja-platform", AppName: "istio",
	})
	if err != nil {
		t.Fatalf("FileGet() error: %v", err)
	}

	if len(out.Releases) != 2 {
		t.Fatalf("got %d releases, want 2", len(out.Releases))
	}
	if out.Releases[0].Name != "istio-base" || out.Releases[0].ValuesFile != nil {
		t.Errorf("release[0] = %+v, want istio-base with nil values_file", out.Releases[0])
	}
	if len(out.Files) != 2 {
		t.Fatalf("got %d files, want 2", len(out.Files))
	}
}

func TestFileGet_ContentMode_StructuredFile(t *testing.T) {
	gh := &mockGitHubForFileGet{
		files: map[string]string{
			"ovh/clusters/apps-dev-1/alpha-lima/app-benchmark.yaml": `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: ovh/clusters/apps-dev-1/alpha-lima/benchmark`,
			"ovh/clusters/apps-dev-1/alpha-lima/benchmark/kustomization.yaml": `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - job.yaml`,
			"ovh/clusters/apps-dev-1/alpha-lima/benchmark/job.yaml": "apiVersion: batch/v1\nkind: Job\nmetadata:\n  name: benchmark\n",
		},
		dirFiles: map[string][]github.FileInfo{
			"ovh/clusters/apps-dev-1/alpha-lima/benchmark": {
				{Path: "ovh/clusters/apps-dev-1/alpha-lima/benchmark/job.yaml"},
				{Path: "ovh/clusters/apps-dev-1/alpha-lima/benchmark/kustomization.yaml"},
			},
		},
	}

	k8sCfg := &MockK8sConfigService{
		GetByIDFunc: func(_ context.Context, _ string) (*domain.K8sConfiguration, error) {
			return &domain.K8sConfiguration{Group: "alpha", Apps: []domain.K8sApp{
				{Name: "benchmark", Cluster: "apps-dev-1", Provider: "ovh"},
			}}, nil
		},
	}

	svc := newTestDeploymentService(gh, k8sCfg)
	out, err := svc.FileGet(context.Background(), FileGetInput{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "alpha-lima", AppName: "benchmark",
		Files: []string{"job.yaml"},
	})
	if err != nil {
		t.Fatalf("FileGet() error: %v", err)
	}

	if len(out.Files) != 1 {
		t.Fatalf("got %d files, want 1", len(out.Files))
	}
	f := out.Files[0]
	if len(f.Values) == 0 {
		t.Error("expected flattened values for structured YAML file")
	}
	foundAPIVersion := false
	for _, v := range f.Values {
		if v.Path == "apiVersion" && v.Value == "batch/v1" {
			foundAPIVersion = true
		}
		if v.Source != "" {
			t.Errorf("non-release file should have empty source, got %q for %q", v.Source, v.Path)
		}
	}
	if !foundAPIVersion {
		t.Error("expected apiVersion=batch/v1 in flattened values")
	}
}

func TestFileGet_ContentMode_StructuredFile_Raw(t *testing.T) {
	const jobYAML = "apiVersion: batch/v1\nkind: Job\nmetadata:\n  name: benchmark\n"
	gh := &mockGitHubForFileGet{
		files: map[string]string{
			"ovh/clusters/apps-dev-1/alpha-lima/app-benchmark.yaml": `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: ovh/clusters/apps-dev-1/alpha-lima/benchmark`,
			"ovh/clusters/apps-dev-1/alpha-lima/benchmark/kustomization.yaml": `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - job.yaml`,
			"ovh/clusters/apps-dev-1/alpha-lima/benchmark/job.yaml": jobYAML,
		},
		dirFiles: map[string][]github.FileInfo{
			"ovh/clusters/apps-dev-1/alpha-lima/benchmark": {
				{Path: "ovh/clusters/apps-dev-1/alpha-lima/benchmark/job.yaml"},
				{Path: "ovh/clusters/apps-dev-1/alpha-lima/benchmark/kustomization.yaml"},
			},
		},
	}

	k8sCfg := &MockK8sConfigService{
		GetByIDFunc: func(_ context.Context, _ string) (*domain.K8sConfiguration, error) {
			return &domain.K8sConfiguration{Group: "alpha", Apps: []domain.K8sApp{
				{Name: "benchmark", Cluster: "apps-dev-1", Provider: "ovh"},
			}}, nil
		},
	}

	svc := newTestDeploymentService(gh, k8sCfg)
	out, err := svc.FileGet(context.Background(), FileGetInput{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "alpha-lima", AppName: "benchmark",
		Files: []string{"job.yaml"}, Raw: true,
	})
	if err != nil {
		t.Fatalf("FileGet() error: %v", err)
	}

	if len(out.Files) != 1 {
		t.Fatalf("got %d files, want 1", len(out.Files))
	}
	f := out.Files[0]
	if f.Content != jobYAML {
		t.Errorf("raw mode Content = %q, want the exact file text %q", f.Content, jobYAML)
	}
	if len(f.Values) > 0 {
		t.Errorf("raw mode should not flatten to values, got %d", len(f.Values))
	}
}

func TestFileGet_ContentMode_RawFile(t *testing.T) {
	gh := &mockGitHubForFileGet{
		files: map[string]string{
			"ovh/clusters/apps-dev-1/alpha-lima/app-benchmark.yaml": `apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - repoURL: https://github.com/justadvancetechnology/argocd.git
      path: ovh/clusters/apps-dev-1/alpha-lima/benchmark`,
			"ovh/clusters/apps-dev-1/alpha-lima/benchmark/script.py": "#!/usr/bin/env python3\nprint('hello')\n",
		},
		dirFiles: map[string][]github.FileInfo{
			"ovh/clusters/apps-dev-1/alpha-lima/benchmark": {
				{Path: "ovh/clusters/apps-dev-1/alpha-lima/benchmark/script.py"},
			},
		},
	}

	k8sCfg := &MockK8sConfigService{
		GetByIDFunc: func(_ context.Context, _ string) (*domain.K8sConfiguration, error) {
			return &domain.K8sConfiguration{Group: "alpha", Apps: []domain.K8sApp{
				{Name: "benchmark", Cluster: "apps-dev-1", Provider: "ovh"},
			}}, nil
		},
	}

	svc := newTestDeploymentService(gh, k8sCfg)
	out, err := svc.FileGet(context.Background(), FileGetInput{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "alpha-lima", AppName: "benchmark",
		Files: []string{"script.py"},
	})
	if err != nil {
		t.Fatalf("FileGet() error: %v", err)
	}

	if len(out.Files) != 1 {
		t.Fatalf("got %d files, want 1", len(out.Files))
	}
	f := out.Files[0]
	if f.Content == "" {
		t.Error("expected raw content for .py file")
	}
	if len(f.Values) > 0 {
		t.Error("raw file should not have flattened values")
	}
}
