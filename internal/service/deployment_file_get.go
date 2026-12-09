package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
)

// FileGet fans out three independent reads: kustomization, app file, directory listing.
const fileGetFanOut = 3

// FileGet implements the unified file get operation.
// Modes:
//   - List mode (Files empty, All false): returns metadata only
//   - File mode (Files non-empty): returns content for specified files
//   - All mode (All true): returns content for all files + virtual entries for releases without values
func (svc *DeploymentService) FileGet(ctx context.Context, input FileGetInput) (*FileGetOutput, error) {
	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
	}

	if err := svc.verifyAppExists(ctx, provider, input.Cluster, input.ProjectID, input.AppName); err != nil {
		return nil, err
	}

	readBranch, err := svc.resolveReadBranch(ctx, input.PRNumber)
	if err != nil {
		return nil, err
	}

	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)

	// Fetch app-file, kustomization.yaml, and directory listing in parallel.
	// These are independent GitHub API calls (~1-2s each); running them concurrently
	// cuts the total latency from ~6s to ~2s — critical for tab-completion responsiveness.
	var (
		appFileContent string
		kustContent    string
		dirFiles       []string
	)

	var wg sync.WaitGroup
	wg.Add(fileGetFanOut)

	go func() {
		defer wg.Done()
		appFilePath := fmt.Sprintf("%s/clusters/%s/%s/app-%s.yaml", provider, input.Cluster, input.ProjectID, input.AppName)
		appFileContent, _, _ = svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, appFilePath, readBranch)
	}()

	go func() {
		defer wg.Done()
		kustPath := appDir + "/kustomization.yaml"
		kustContent, _, _ = svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustPath, readBranch)
	}()

	go func() {
		defer wg.Done()
		// Use Git Tree API (2 calls) instead of ListDirectoryFiles (N+1 calls).
		// Tree returns all repo paths at once; we filter by appDir prefix.
		ref := readBranch
		if ref == "" {
			ref = "main"
		}
		entries, err := svc.github.GetTree(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, ref, true)
		if err != nil {
			return
		}
		prefix := appDir + "/"
		for _, e := range entries {
			if e.Type == treeEntryBlob && strings.HasPrefix(e.Path, prefix) {
				dirFiles = append(dirFiles, strings.TrimPrefix(e.Path, prefix))
			}
		}
	}()

	wg.Wait()

	var appFileCharts []ArgoSourceChart
	if appFileContent != "" {
		appFileCharts = parseArgoSourceCharts(appFileContent, appDir)
	}

	// Run discovery
	releases, files := discoverFiles(kustContent, appFileCharts, dirFiles)

	// Get group from project config
	group := ""
	if config, err := svc.k8sConfigSvc.GetByID(ctx, input.ProjectID); err == nil && config != nil {
		group = config.Group
	}

	output := &FileGetOutput{
		Name:      input.AppName,
		Cluster:   input.Cluster,
		Provider:  provider,
		ProjectID: input.ProjectID,
		Group:     group,
		Releases:  releases,
		Files:     files,
	}

	// List mode — return metadata only
	if len(input.Files) == 0 && !input.All {
		return output, nil
	}

	// Build release lookup for chart info
	releaseLookup := make(map[string]FileRelease)
	for _, r := range releases {
		releaseLookup[r.Name] = r
	}

	// Determine which files to enrich
	var toEnrich []int
	if input.All {
		for i := range output.Files {
			toEnrich = append(toEnrich, i)
		}
	} else {
		requested := make(map[string]bool)
		for _, f := range input.Files {
			requested[f] = true
		}
		for i, f := range output.Files {
			if f.Path != nil && requested[*f.Path] {
				toEnrich = append(toEnrich, i)
			}
		}
	}

	// Enrich each file with content
	for _, idx := range toEnrich {
		f := &output.Files[idx]
		if f.Path == nil {
			continue
		}
		filePath := appDir + "/" + *f.Path
		content, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, filePath, readBranch)
		if err != nil {
			continue
		}

		// Raw mode: return the file text verbatim, skip flattening/defaults merge.
		if input.Raw {
			f.Content = content
			continue
		}

		svc.enrichFileContent(ctx, f, content, releaseLookup)
	}

	// All mode: add virtual entries for releases without values files
	if input.All {
		for _, r := range releases {
			if r.ValuesFile != nil {
				continue
			}
			virtualEntry := FileEntry{
				Path:    nil,
				Type:    "yaml",
				Source:  "release",
				Release: r.Name,
			}
			svc.enrichVirtualRelease(ctx, &virtualEntry, r)
			output.Files = append(output.Files, virtualEntry)
		}
	}

	// File mode: filter output to only the requested files and their releases
	if len(input.Files) > 0 && !input.All {
		requested := make(map[string]bool, len(input.Files))
		for _, f := range input.Files {
			requested[f] = true
		}
		var filtered []FileEntry
		releaseNames := make(map[string]bool)
		for _, f := range output.Files {
			if f.Path != nil && requested[*f.Path] {
				filtered = append(filtered, f)
				if f.Release != "" {
					releaseNames[f.Release] = true
				}
			}
		}
		output.Files = filtered

		var filteredReleases []FileRelease
		for _, r := range output.Releases {
			if releaseNames[r.Name] {
				filteredReleases = append(filteredReleases, r)
			}
		}
		output.Releases = filteredReleases
	}

	return output, nil
}

// enrichFileContent populates a FileEntry with content based on its type and source.
func (svc *DeploymentService) enrichFileContent(ctx context.Context, f *FileEntry, content string, releaseLookup map[string]FileRelease) {
	format := fileformat.DetectFormat(*f.Path)

	// Raw files — return content as-is
	if _, isRaw := format.(*fileformat.RawFormat); isRaw {
		f.Content = content
		return
	}

	// Structured files — flatten to dot-path values
	flat, err := format.Flatten([]byte(content))
	if err != nil {
		// Fallback to raw
		f.Content = content
		f.Type = "raw"
		return
	}

	// Convert FlatValue to FileValue (no source tag for non-release files)
	values := make([]FileValue, len(flat))
	for i, fv := range flat {
		values[i] = FileValue{Path: fv.Path, Value: fv.Value}
	}

	// Release files — merge with chart defaults
	if f.Source == "release" && f.Release != "" {
		rel, ok := releaseLookup[f.Release]
		if ok && svc.helmChartSvc != nil {
			defaultBytes, defaultErr := svc.helmChartSvc.GetDefaultValues(ctx, rel.ChartRepo, rel.ChartName, rel.ChartVersion)
			available := defaultErr == nil && defaultBytes != nil
			f.DefaultsAvailable = &available

			if available {
				values = svc.mergeWithDefaults(values, defaultBytes)
			} else {
				// Tag all as override when defaults unavailable
				for i := range values {
					values[i].Source = "override"
				}
			}
		}
	}

	f.Values = values
}

// mergeWithDefaults merges user values (tagged "override") with chart defaults (tagged "default").
func (svc *DeploymentService) mergeWithDefaults(userValues []FileValue, defaultBytes []byte) []FileValue {
	yamlFmt := &fileformat.YAMLFormat{}
	defaultFlat, err := yamlFmt.Flatten(defaultBytes)
	if err != nil {
		// Can't parse defaults — just tag user values as override
		for i := range userValues {
			userValues[i].Source = "override"
		}
		return userValues
	}

	// Tag user values as override
	for i := range userValues {
		userValues[i].Source = "override"
	}

	// Build set of user paths for dedup
	userPaths := make(map[string]bool, len(userValues))
	for _, v := range userValues {
		userPaths[v.Path] = true
	}

	// Append defaults that aren't overridden
	for _, dv := range defaultFlat {
		if !userPaths[dv.Path] {
			userValues = append(userValues, FileValue{
				Path:   dv.Path,
				Value:  dv.Value,
				Source: "default",
			})
		}
	}

	return userValues
}

// enrichVirtualRelease populates a virtual FileEntry for a release with no values file.
func (svc *DeploymentService) enrichVirtualRelease(ctx context.Context, f *FileEntry, rel FileRelease) {
	if svc.helmChartSvc == nil {
		return
	}
	defaultBytes, err := svc.helmChartSvc.GetDefaultValues(ctx, rel.ChartRepo, rel.ChartName, rel.ChartVersion)
	available := err == nil && defaultBytes != nil
	f.DefaultsAvailable = &available

	if !available {
		return
	}

	yamlFmt := &fileformat.YAMLFormat{}
	flat, err := yamlFmt.Flatten(defaultBytes)
	if err != nil {
		return
	}

	values := make([]FileValue, len(flat))
	for i, fv := range flat {
		values[i] = FileValue{Path: fv.Path, Value: fv.Value, Source: "default"}
	}
	f.Values = values
}
