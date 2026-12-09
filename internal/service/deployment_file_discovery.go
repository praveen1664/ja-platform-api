package service

import (
	"path/filepath"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// discoverFiles implements the two-source discovery algorithm.
// It takes pre-fetched data (kustomization content, app-file charts, directory listing)
// and returns the unified releases and files lists.
//
// Discovery order (per spec):
// 1. App-file charts (appFileCharts) — all chart sources from spec.sources[]
// 2. Kustomization charts (helmCharts: in kustContent) — deduplicated against step 1
// 3. Kustomization resources/configmaps/patches
// 4. Directory listing — unreferenced files
// 5. Hidden files excluded: kustomization.yaml, .argocd-source-*.
func discoverFiles(kustContent string, appFileCharts []ArgoSourceChart, dirFiles []string) ([]FileRelease, []FileEntry) {
	var releases []FileRelease
	var files []FileEntry

	// Track which files are accounted for (to find unreferenced)
	accountedFor := make(map[string]bool)
	// Track chart release names for deduplication
	seenReleases := make(map[string]bool)

	// Step 1: App-file charts
	for _, chart := range appFileCharts {
		vf := chart.ValuesFile
		var vfPtr *string
		if vf != "" {
			vfPtr = &vf
		}

		releases = append(releases, FileRelease{
			Name:         chart.ReleaseName,
			ChartName:    chart.ChartName,
			ChartRepo:    chart.Repo,
			ChartVersion: chart.Version,
			ValuesFile:   vfPtr,
		})
		seenReleases[chart.ReleaseName] = true

		if vf != "" {
			vfCopy := vf
			files = append(files, FileEntry{
				Path:    &vfCopy,
				Type:    detectFileType(vf),
				Source:  "release",
				Release: chart.ReleaseName,
			})
			accountedFor[vf] = true
		}
	}

	// Step 2: Kustomization charts (deduplicated against step 1)
	if kustContent != "" {
		kustCharts := util.ParseHelmCharts(kustContent)
		for _, c := range kustCharts {
			releaseName := c.ReleaseName
			if releaseName == "" {
				releaseName = c.Name
			}
			if seenReleases[releaseName] {
				continue
			}

			vf := c.ValuesFile
			if vf == "" {
				vf = valuesFileName
			}
			vfPtr := &vf

			releases = append(releases, FileRelease{
				Name:         releaseName,
				ChartName:    c.Name,
				ChartRepo:    c.Repo,
				ChartVersion: c.Version,
				ValuesFile:   vfPtr,
			})
			seenReleases[releaseName] = true

			vfCopy := vf
			files = append(files, FileEntry{
				Path:    &vfCopy,
				Type:    detectFileType(vf),
				Source:  "release",
				Release: releaseName,
			})
			accountedFor[vf] = true
		}

		// Step 3: Kustomization resources, configmap generators, patches
		sourceMap := parseKustomizationSources(kustContent)
		for path, source := range sourceMap {
			if accountedFor[path] {
				continue
			}
			pathCopy := path
			files = append(files, FileEntry{
				Path:   &pathCopy,
				Type:   detectFileType(path),
				Source: source,
			})
			accountedFor[path] = true
		}
	}

	// Step 4: Directory listing — files not referenced by kustomization or app-file charts
	for _, relPath := range dirFiles {
		// Step 5: Hidden files
		base := filepath.Base(relPath)
		if base == kustomizationFileName {
			continue
		}
		if strings.HasPrefix(base, ".argocd-source-") {
			continue
		}
		if accountedFor[relPath] {
			continue
		}

		relPathCopy := relPath
		files = append(files, FileEntry{
			Path:   &relPathCopy,
			Type:   detectFileType(relPath),
			Source: "manifest",
		})
	}

	return releases, files
}

// detectFileType returns the file type based on extension.
func detectFileType(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".yaml", ".yml":
		return "yaml"
	case ".json":
		return "json"
	case ".toml":
		return "toml"
	default:
		return "raw"
	}
}
