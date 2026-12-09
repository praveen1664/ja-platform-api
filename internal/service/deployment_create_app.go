package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// buildAppDir constructs the path: {provider}/clusters/{cluster}/{project-id}/{appName}
// Provider must not be empty — callers validate this before calling.
func (svc *DeploymentService) buildAppDir(provider, cluster, projectID, appName string) string {
	return fmt.Sprintf("%s/clusters/%s/%s/%s", provider, cluster, projectID, appName)
}

// verifyAppExists checks that the app exists in the K8s configuration cache.
// Returns the config (for group info) or an error with a clear message.
func (svc *DeploymentService) verifyAppExists(ctx context.Context, provider, cluster, projectID, appName string) error {
	config, err := svc.k8sConfigSvc.GetByID(ctx, projectID)
	if err != nil {
		return fmt.Errorf("project %q not found", projectID)
	}
	if config == nil {
		return fmt.Errorf("project %q not found", projectID)
	}

	for _, app := range config.Apps {
		if app.Name == appName && app.Cluster == cluster && app.Provider == provider {
			return nil
		}
	}

	// Build a helpful error with available apps
	var available []string
	for _, app := range config.Apps {
		if app.Cluster == cluster && app.Provider == provider {
			available = append(available, app.Name)
		}
	}

	if len(available) > 0 {
		return fmt.Errorf("app %q not found in project %q on %s/%s. Available apps: %s",
			appName, projectID, provider, cluster, strings.Join(available, ", "))
	}
	return fmt.Errorf("app %q not found in project %q on %s/%s (no apps found on this cluster/provider)",
		appName, projectID, provider, cluster)
}

// buildDeployBranchName creates: deploy/{project-id}/{app}/{random-id}.
func (svc *DeploymentService) buildDeployBranchName(projectID, appName string) string {
	return fmt.Sprintf("deploy/%s/%s/%s", projectID, appName, util.GenerateRandomID())
}

// parseReleaseFlag parses "releaseName:chartName:chartRepo:chartVersion" into CreateReleaseInput.
// The chartRepo may contain colons (e.g., oci://...), so we split on the first 3 colons only
// using a smarter approach: split from the left for releaseName and chartName, from the right for chartVersion.
func parseReleaseFlag(s string) (CreateReleaseInput, error) {
	// Format: releaseName:chartName:chartRepo:chartVersion
	// chartRepo can contain "://" so we can't just split on ":"
	// Strategy: find first ":" for releaseName, then second ":" for chartName, then last ":" for chartVersion
	firstColon := strings.Index(s, ":")
	if firstColon == -1 {
		return CreateReleaseInput{}, fmt.Errorf("invalid release format %q: expected releaseName:chartName:chartRepo:chartVersion", s)
	}
	releaseName := s[:firstColon]
	rest := s[firstColon+1:]

	secondColon := strings.Index(rest, ":")
	if secondColon == -1 {
		return CreateReleaseInput{}, fmt.Errorf("invalid release format %q: expected releaseName:chartName:chartRepo:chartVersion", s)
	}
	chartName := rest[:secondColon]
	rest2 := rest[secondColon+1:]

	// Last colon separates chartRepo from chartVersion
	lastColon := strings.LastIndex(rest2, ":")
	if lastColon == -1 {
		return CreateReleaseInput{}, fmt.Errorf("invalid release format %q: expected releaseName:chartName:chartRepo:chartVersion", s)
	}
	chartRepo := rest2[:lastColon]
	chartVersion := rest2[lastColon+1:]

	if releaseName == "" || chartName == "" || chartRepo == "" || chartVersion == "" {
		return CreateReleaseInput{}, fmt.Errorf("invalid release format %q: all fields must be non-empty", s)
	}

	return CreateReleaseInput{
		ReleaseName:  releaseName,
		ChartName:    chartName,
		ChartRepo:    chartRepo,
		ChartVersion: chartVersion,
	}, nil
}

// validateCreateInput validates CreateAppInput against the JSON schema and business rules.
func (svc *DeploymentService) validateCreateInput(input CreateAppInput) error {
	data := map[string]interface{}{
		"cluster":    input.Cluster,
		"project_id": input.ProjectID,
		"app_name":   input.AppName,
	}
	if input.Provider != "" {
		data["provider"] = input.Provider
	}
	if input.ChartRepo != "" {
		data["chart_repo"] = input.ChartRepo
	}
	if input.ChartName != "" {
		data["chart_name"] = input.ChartName
	}
	if input.ChartVersion != "" {
		data["chart_version"] = input.ChartVersion
	}
	if input.Values != "" {
		data["values"] = input.Values
	}
	if input.AutoMerge {
		data["auto_merge"] = true
	}
	if len(input.Releases) > 0 {
		releaseStrs := make([]interface{}, len(input.Releases))
		for i, r := range input.Releases {
			releaseStrs[i] = fmt.Sprintf("%s:%s:%s:%s", r.ReleaseName, r.ChartName, r.ChartRepo, r.ChartVersion)
		}
		data["releases"] = releaseStrs
	}

	if err := svc.createValidator.Validate(data); err != nil {
		return err
	}

	// Business rule: must provide either chart_* fields OR releases, not both
	hasSingleChart := input.ChartRepo != "" || input.ChartName != "" || input.ChartVersion != ""
	hasMultiRelease := len(input.Releases) > 0

	if !hasSingleChart && !hasMultiRelease {
		return errors.New("either chart_repo/chart_name/chart_version or --release must be provided")
	}
	if hasSingleChart && hasMultiRelease {
		return errors.New("chart_repo/chart_name/chart_version and --release are mutually exclusive")
	}
	if hasSingleChart && (input.ChartRepo == "" || input.ChartName == "" || input.ChartVersion == "") {
		return errors.New("chart_repo, chart_name, and chart_version are all required for single-release mode")
	}

	return nil
}

// generateKustomization generates the kustomization.yaml content for a new app.
// Supports both single-release and multi-release modes.
func (svc *DeploymentService) generateKustomization(input CreateAppInput) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\nnamespace: %s\nhelmCharts:\n", input.ProjectID)

	if len(input.Releases) > 0 {
		// Multi-release mode
		for _, r := range input.Releases {
			valuesFile := r.ReleaseName + ".values.yaml"
			fmt.Fprintf(&sb, "  - name: %s\n    repo: %s\n    version: %s\n    valuesFile: %s\n    releaseName: %s\n    namespace: %s\n",
				r.ChartName, r.ChartRepo, r.ChartVersion, valuesFile, r.ReleaseName, input.ProjectID)
		}
	} else {
		// Single-release mode
		fmt.Fprintf(&sb, "  - name: %s\n    repo: %s\n    version: %s\n    valuesFile: values.yaml\n    releaseName: %s\n    namespace: %s\n",
			input.ChartName, input.ChartRepo, input.ChartVersion, input.AppName, input.ProjectID)
	}

	return sb.String()
}

// CreateApp creates a new application by writing kustomization.yaml and values.yaml to the GitOps repo.
func (svc *DeploymentService) CreateApp(ctx context.Context, input CreateAppInput) (output *CreateAppOutput, err error) {
	if flagsErr := prutil.ValidatePRFlags(input.PRNumber, input.Draft); flagsErr != nil {
		return nil, flagsErr
	}

	// Parse raw release strings into structured releases
	if len(input.RawReleases) > 0 && len(input.Releases) == 0 {
		for _, raw := range input.RawReleases {
			r, parseErr := parseReleaseFlag(raw)
			if parseErr != nil {
				return nil, parseErr
			}
			input.Releases = append(input.Releases, r)
		}
	}

	if validateErr := svc.validateCreateInput(input); validateErr != nil {
		return nil, validateErr
	}

	// Verify the project exists in the K8s configuration cache
	if _, lookupErr := svc.k8sConfigSvc.GetByID(ctx, input.ProjectID); lookupErr != nil {
		return nil, fmt.Errorf("project %q not found — create it first with 'jas k8s project new': %w", input.ProjectID, lookupErr)
	}

	if !svc.github.IsRepoAllowed(svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo) {
		return nil, types.ErrRepoNotAllowed
	}

	// Resolve branch (existing PR or new branch)
	branch, baseBranch, cleanup, err := svc.resolveBranchForPR(ctx, input.PRNumber, input.ProjectID, input.AppName)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			cleanup()
		}
	}()

	appDir := svc.buildAppDir(input.Provider, input.Cluster, input.ProjectID, input.AppName)

	// Generate files
	kustomizationContent := svc.generateKustomization(input)

	files := []github.NewFileEntry{
		{Path: appDir + "/kustomization.yaml", Content: kustomizationContent},
	}

	if len(input.Releases) > 0 {
		// Multi-release: create a values file per release
		// Group --set flags by release name prefix
		releaseSetMap := groupSetsByRelease(input.Set, input.Releases)

		for _, r := range input.Releases {
			valuesFile := r.ReleaseName + ".values.yaml"
			valuesContent := fmt.Sprintf("# Values for %s (%s %s)\n", r.ReleaseName, r.ChartName, r.ChartVersion)

			// Apply --set flags for this release
			if sets, ok := releaseSetMap[r.ReleaseName]; ok && len(sets) > 0 {
				generated, genErr := generateValuesFromSets(valuesContent, sets)
				if genErr != nil {
					return nil, fmt.Errorf("failed to apply --set for release %s: %w", r.ReleaseName, genErr)
				}
				valuesContent = generated
			}

			files = append(files, github.NewFileEntry{
				Path:    appDir + "/" + valuesFile,
				Content: valuesContent,
			})
		}
	} else {
		// Single-release: one values.yaml
		valuesContent := input.Values
		if valuesContent == "" {
			valuesContent = "# Default values\n"
		}

		// Apply --set flags to initial values
		if len(input.Set) > 0 {
			generated, genErr := generateValuesFromSets(valuesContent, input.Set)
			if genErr != nil {
				return nil, fmt.Errorf("failed to apply --set: %w", genErr)
			}
			valuesContent = generated
		}

		files = append(files, github.NewFileEntry{
			Path:    appDir + "/values.yaml",
			Content: valuesContent,
		})
	}

	// Create all files in a single commit
	commitMsg := commit.Message("feat", input.AppName, "create app deployment")
	if err = svc.github.CreateFilesAsCommit(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, branch, commitMsg, files); err != nil {
		return nil, fmt.Errorf("failed to create files: %w", err)
	}

	// Finalize PR (create or append)
	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	project := util.ArgoCD.ExtractProject(input.ProjectID)
	provider := input.Provider

	prTitle := fmt.Sprintf("Create app: %s in %s/%s", input.AppName, input.Cluster, input.ProjectID)

	var summaryLine string
	if len(input.Releases) > 0 {
		summaryLine = fmt.Sprintf("Created app `%s` with %d releases", input.AppName, len(input.Releases))
	} else {
		summaryLine = fmt.Sprintf("Created app `%s` with chart %s:%s", input.AppName, input.ChartName, input.ChartVersion)
	}

	labels := []string{
		apiCreatedLabel,
		"type:app-create",
		"provider:" + provider,
		"cluster:" + input.Cluster,
		"group:" + group,
		"project:" + project,
		"app:" + input.AppName,
	}

	prNumber, prURL, err := svc.finalizePR(ctx, input.PRNumber, input.Draft, prTitle, summaryLine, branch, baseBranch, labels, input.AutoMerge)
	if err != nil {
		return nil, err
	}

	filePaths := make([]string, len(files))
	for i, f := range files {
		filePaths[i] = f.Path
	}

	svc.logger.Info().
		Int("pr_number", prNumber).
		Str("pr_url", prURL).
		Int("files_created", len(files)).
		Msg("App created successfully")

	return &CreateAppOutput{
		PRNumber:     prNumber,
		PRURL:        prURL,
		BranchName:   branch,
		BaseBranch:   baseBranch,
		FilesCreated: filePaths,
	}, nil
}

// generateValuesFromSets applies --set flags to a base YAML content string.
// Uses the fileformat.YAMLFormat to produce proper YAML output.
func generateValuesFromSets(baseContent string, sets []string) (string, error) {
	setOps, err := fileformat.BuildSetOperations(sets)
	if err != nil {
		return "", err
	}

	yamlFmt := &fileformat.YAMLFormat{}
	updated, _, err := yamlFmt.Apply([]byte(baseContent), setOps)
	if err != nil {
		return "", err
	}
	return string(updated), nil
}

// groupSetsByRelease splits --set flags into per-release groups.
// For multi-release, sets must be prefixed with the release name: "web.replicaCount=5".
// The prefix is stripped before returning.
func groupSetsByRelease(sets []string, releases []CreateReleaseInput) map[string][]string {
	result := make(map[string][]string)

	// Build a set of valid release names for lookup
	releaseNames := make(map[string]bool)
	for _, r := range releases {
		releaseNames[r.ReleaseName] = true
	}

	for _, s := range sets {
		// Find the first dot to check if it's a release prefix
		dotIdx := strings.Index(s, ".")
		if dotIdx > 0 {
			eqIdx := strings.Index(s, "=")
			// The prefix must be before the first = sign
			if eqIdx == -1 || dotIdx < eqIdx {
				prefix := s[:dotIdx]
				if releaseNames[prefix] {
					// Strip the release prefix
					stripped := s[dotIdx+1:]
					result[prefix] = append(result[prefix], stripped)
					continue
				}
			}
		}
		// No valid prefix — this is an error for multi-release, but we skip silently
		// (validation happens upstream)
	}

	return result
}
