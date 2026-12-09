package service

import (
	"testing"
)

func TestDiscoverFiles(t *testing.T) {
	tests := []struct {
		name          string
		kustContent   string // kustomization.yaml content ("" if not found)
		appFileCharts []ArgoSourceChart
		dirFiles      []string // relative paths of all files in directory
		wantReleases  int
		wantFiles     int
		wantSources   map[string]string // path -> expected source
		wantRelFields map[string]string // path -> expected release name
	}{
		{
			name: "pattern 1: kustomize-managed helm (oauth2-proxy)",
			kustContent: `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: oauth2-proxy
helmCharts:
  - name: oauth2-proxy
    repo: https://oauth2-proxy.github.io/manifests
    version: 8.3.0
    releaseName: oauth2-proxy
    valuesFile: values.oauth2-proxy.yaml
  - name: nginx
    repo: oci://justadvancetechnology.jfrog.io/ja-helmoci-remote-dockerhub/bitnamicharts
    version: 21.1.23
    releaseName: oauth2-proxy-router
    valuesFile: values.nginx.yaml
resources:
  - httproute.yaml
  - infisical-secret.yaml
  - reference-grant.yaml
  - namespace.yaml`,
			appFileCharts: nil,
			dirFiles:      []string{"values.oauth2-proxy.yaml", "values.nginx.yaml", "httproute.yaml", "infisical-secret.yaml", "reference-grant.yaml", "namespace.yaml", "kustomization.yaml"},
			wantReleases:  2,
			wantFiles:     6,
			wantSources: map[string]string{
				"values.oauth2-proxy.yaml": "release",
				"values.nginx.yaml":        "release",
				"httproute.yaml":           "resource",
				"infisical-secret.yaml":    "resource",
				"reference-grant.yaml":     "resource",
				"namespace.yaml":           "resource",
			},
			wantRelFields: map[string]string{
				"values.oauth2-proxy.yaml": "oauth2-proxy",
				"values.nginx.yaml":        "oauth2-proxy-router",
			},
		},
		{
			name: "pattern 2: app-file-managed helm (cert-manager)",
			kustContent: `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: cert-manager
resources:
  - cluster-issuer-letsencrypt-prod.yaml
  - cluster-issuer-selfsigned.yaml
  - infisical-secret.yaml`,
			appFileCharts: []ArgoSourceChart{
				{ChartName: "cert-manager", Repo: "https://charts.jetstack.io", Version: "v1.19.4", ReleaseName: "cert-manager", ValuesFile: "values.yaml"},
			},
			dirFiles:     []string{"values.yaml", "cluster-issuer-letsencrypt-prod.yaml", "cluster-issuer-selfsigned.yaml", "infisical-secret.yaml", "kustomization.yaml"},
			wantReleases: 1,
			wantFiles:    4,
			wantSources: map[string]string{
				"values.yaml":                          "release",
				"cluster-issuer-letsencrypt-prod.yaml": "resource",
				"cluster-issuer-selfsigned.yaml":       "resource",
				"infisical-secret.yaml":                "resource",
			},
			wantRelFields: map[string]string{
				"values.yaml": "cert-manager",
			},
		},
		{
			name:          "pattern 3: no helm, no kustomize (longhorn)",
			kustContent:   "",
			appFileCharts: nil,
			dirFiles:      []string{"longhorn-servicemonitor.yaml"},
			wantReleases:  0,
			wantFiles:     1,
			wantSources: map[string]string{
				"longhorn-servicemonitor.yaml": "manifest",
			},
		},
		{
			name: "pattern 2 multi-chart (istio)",
			kustContent: `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: istio-system
resources:
  - monitoring.yaml`,
			appFileCharts: []ArgoSourceChart{
				{ChartName: "base", Repo: "https://istio-release.storage.googleapis.com/charts", Version: "1.28.1", ReleaseName: "istio-base", ValuesFile: ""},
				{ChartName: "istiod", Repo: "https://istio-release.storage.googleapis.com/charts", Version: "1.28.1", ReleaseName: "istiod", ValuesFile: "values.istiod.yaml"},
				{ChartName: "cni", Repo: "https://istio-release.storage.googleapis.com/charts", Version: "1.28.1", ReleaseName: "istio-cni", ValuesFile: "values.istio-cni.yaml"},
				{ChartName: "ztunnel", Repo: "https://istio-release.storage.googleapis.com/charts", Version: "1.28.1", ReleaseName: "ztunnel", ValuesFile: "values.ztunnel.yaml"},
			},
			dirFiles:     []string{"values.istiod.yaml", "values.istio-cni.yaml", "values.ztunnel.yaml", "monitoring.yaml", "kustomization.yaml"},
			wantReleases: 4,
			wantFiles:    4,
			wantSources: map[string]string{
				"values.istiod.yaml":    "release",
				"values.istio-cni.yaml": "release",
				"values.ztunnel.yaml":   "release",
				"monitoring.yaml":       "resource",
			},
			wantRelFields: map[string]string{
				"values.istiod.yaml":    "istiod",
				"values.istio-cni.yaml": "istio-cni",
				"values.ztunnel.yaml":   "ztunnel",
			},
		},
		{
			name:          "hidden files are excluded",
			kustContent:   "",
			appFileCharts: nil,
			dirFiles:      []string{"job.yaml", "kustomization.yaml", ".argocd-source-foo.yaml"},
			wantReleases:  0,
			wantFiles:     1,
			wantSources: map[string]string{
				"job.yaml": "manifest",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			releases, files := discoverFiles(tt.kustContent, tt.appFileCharts, tt.dirFiles)
			if len(releases) != tt.wantReleases {
				t.Errorf("got %d releases, want %d", len(releases), tt.wantReleases)
			}
			if len(files) != tt.wantFiles {
				t.Errorf("got %d files, want %d\nfiles: %+v", len(files), tt.wantFiles, files)
			}
			for _, f := range files {
				if f.Path == nil {
					continue
				}
				path := *f.Path
				wantSource, ok := tt.wantSources[path]
				if !ok {
					t.Errorf("unexpected file %q in output", path)
					continue
				}
				if f.Source != wantSource {
					t.Errorf("file %q source = %q, want %q", path, f.Source, wantSource)
				}
				if wantRel, ok := tt.wantRelFields[path]; ok {
					if f.Release != wantRel {
						t.Errorf("file %q release = %q, want %q", path, f.Release, wantRel)
					}
				}
			}
		})
	}
}
