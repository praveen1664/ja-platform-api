package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// validateUpdateAppInput validates UpdateAppInput against the JSON schema.
func (svc *DeploymentService) validateUpdateAppInput(input UpdateAppInput) error {
	data := map[string]interface{}{
		"provider":   input.Provider,
		"cluster":    input.Cluster,
		"project_id": input.ProjectID,
		"app_name":   input.AppName,
	}
	if len(input.Set) > 0 {
		data["set"] = input.Set
	}
	if len(input.Delete) > 0 {
		data["delete"] = input.Delete
	}
	if input.Release != "" {
		data["release"] = input.Release
	}
	if input.Title != "" {
		data["title"] = input.Title
	}
	if input.SkipValidation {
		data["skip_validation"] = true
	}
	if input.AutoMerge {
		data["auto_merge"] = true
	}
	return svc.updateValidator.Validate(data)
}

// resolveRelease determines the target values file and chart info for a release.
// If releaseName is empty and the app has 0-1 charts, defaults to values.yaml.
// If the app has 2+ charts and releaseName is empty, returns an error listing available releases.
func (svc *DeploymentService) resolveRelease(ctx context.Context, provider, cluster, projectID, appName, releaseName, branch, appFilePath string) (valuesFile string, chart *util.HelmChartInfo, err error) {
	appDir := svc.buildAppDir(provider, cluster, projectID, appName)
	kustomizationPath := appDir + "/kustomization.yaml"

	content, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustomizationPath, branch)
	if err != nil {
		// No kustomization.yaml — try ArgoCD Application manifest, then default
		if releaseName == "" {
			chartInfo := svc.fetchAppFileChart(ctx, appFilePath, branch)
			return valuesFileName, chartInfo, nil
		}
		return "", nil, fmt.Errorf("cannot resolve release %q: failed to read kustomization.yaml: %w", releaseName, err)
	}

	charts := util.ParseHelmCharts(content)

	// Fallback: check ArgoCD Application manifest for chart info
	if len(charts) == 0 {
		if chartInfo := svc.fetchAppFileChart(ctx, appFilePath, branch); chartInfo != nil {
			charts = []util.HelmChartInfo{*chartInfo}
		}
	}

	if releaseName != "" {
		// Find the matching release
		for i := range charts {
			rn := charts[i].ReleaseName
			if rn == "" {
				rn = charts[i].Name
			}
			if rn == releaseName {
				vf := charts[i].ValuesFile
				if vf == "" {
					vf = valuesFileName
				}
				return vf, &charts[i], nil
			}
		}
		available := make([]string, 0, len(charts))
		for _, c := range charts {
			rn := c.ReleaseName
			if rn == "" {
				rn = c.Name
			}
			available = append(available, rn)
		}
		return "", nil, fmt.Errorf("release %q not found in app %s; available releases: %s", releaseName, appName, strings.Join(available, ", "))
	}

	// No release specified
	if len(charts) <= 1 {
		if len(charts) == 1 {
			vf := charts[0].ValuesFile
			if vf == "" {
				vf = valuesFileName
			}
			return vf, &charts[0], nil
		}
		return valuesFileName, nil, nil
	}

	// Multiple releases — require --release flag
	available := make([]string, 0, len(charts))
	for _, c := range charts {
		rn := c.ReleaseName
		if rn == "" {
			rn = c.Name
		}
		available = append(available, rn)
	}
	return "", nil, fmt.Errorf("app %s has %d releases, specify --release: %s", appName, len(charts), strings.Join(available, ", "))
}

// generateUpdatePRTitle creates a PR title from the --set and --delete flags.
func generateUpdatePRTitle(appName, releaseName string, setFlags, deleteFlags []string) string {
	prefix := "Update " + appName
	if releaseName != "" {
		prefix += "/" + releaseName
	}
	totalOps := len(setFlags) + len(deleteFlags)
	if totalOps == 1 {
		if len(setFlags) == 1 {
			return prefix + ": " + setFlags[0]
		}
		return prefix + ": delete " + deleteFlags[0]
	}
	return fmt.Sprintf("%s: %d value changes", prefix, totalOps)
}

// summarizeValueChanges builds a short description for commit messages.
// Single operation:  "set image.tag=v1.2.3" or "delete replicaCount"
// Multiple operations: "3 value changes".
func summarizeValueChanges(setFlags, deleteFlags []string) string {
	total := len(setFlags) + len(deleteFlags)
	if total == 1 {
		if len(setFlags) == 1 {
			return "set " + setFlags[0]
		}
		return "delete " + deleteFlags[0]
	}
	return fmt.Sprintf("%d value changes", total)
}

// UpdateApp applies --set/--delete changes to an app's values file and creates a PR.
func (svc *DeploymentService) UpdateApp(ctx context.Context, input UpdateAppInput) (output *UpdateAppOutput, err error) {
	if flagsErr := prutil.ValidatePRFlags(input.PRNumber, input.Draft); flagsErr != nil {
		return nil, flagsErr
	}

	if validateErr := svc.validateUpdateAppInput(input); validateErr != nil {
		return nil, validateErr
	}

	if len(input.Set) == 0 && len(input.Delete) == 0 {
		return nil, errors.New("at least one --set or --delete flag is required")
	}

	// Verify project exists and find app file path
	config, err := svc.k8sConfigSvc.GetByID(ctx, input.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("project %q not found: %w", input.ProjectID, err)
	}
	if config == nil {
		return nil, fmt.Errorf("project %q not found", input.ProjectID)
	}
	var appFilePath string
	for _, app := range config.Apps {
		if app.Name == input.AppName && app.Cluster == input.Cluster && app.Provider == input.Provider {
			appFilePath = app.AppFilePath
			break
		}
	}

	if !svc.github.IsRepoAllowed(svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo) {
		return nil, types.ErrRepoNotAllowed
	}

	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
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

	// Resolve release → values file + chart info (read from branch, not baseBranch)
	valuesFile, chartInfo, err := svc.resolveRelease(ctx, provider, input.Cluster, input.ProjectID, input.AppName, input.Release, branch, appFilePath)
	if err != nil {
		return nil, err
	}

	// Read current values file from the target branch
	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)
	valuesPath := appDir + "/" + valuesFile

	currentValues, sha, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, valuesPath, branch)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", valuesPath, err)
	}

	// Parse and validate flags
	ops, parseErr := fileformat.BuildOperations(input.Set, input.Delete)
	if parseErr != nil {
		return nil, fmt.Errorf("failed to parse flags: %w", parseErr)
	}

	yamlFmt := &fileformat.YAMLFormat{}
	updatedBytes, changes, err := yamlFmt.Apply([]byte(currentValues), ops)
	if err != nil {
		return nil, fmt.Errorf("failed to apply operations: %w", err)
	}
	updatedValues := string(updatedBytes)

	// Schema validation (optional)
	if !input.SkipValidation && chartInfo != nil && svc.helmChartSvc != nil {
		schemaBytes, schemaErr := svc.helmChartSvc.GetValuesSchema(ctx, chartInfo.Repo, chartInfo.Name, chartInfo.Version)
		if schemaErr != nil {
			svc.logger.Info().
				Str("chart", chartInfo.Name).
				Str("repo", chartInfo.Repo).
				Err(schemaErr).
				Msg("Could not fetch chart schema, skipping validation")
		} else if schemaBytes != nil {
			validator, valErr := util.NewSchemaValidatorFromContent(schemaBytes)
			if valErr != nil {
				svc.logger.Warn().Err(valErr).Msg("Failed to create validator from chart schema")
			} else {
				if valErr := validator.ValidateYAML([]byte(updatedValues)); valErr != nil {
					return nil, fmt.Errorf("validation failed against %s chart schema: %w", chartInfo.Name, valErr)
				}
			}
		}
	}

	// Update file
	commitMsg := commit.Message("chore", input.AppName, summarizeValueChanges(input.Set, input.Delete))
	if err = svc.github.UpdateFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, valuesPath, updatedValues, sha, commitMsg, branch); err != nil {
		return nil, fmt.Errorf("failed to update %s: %w", valuesPath, err)
	}

	// Finalize PR (create or append)
	prTitle := input.Title
	if prTitle == "" {
		prTitle = generateUpdatePRTitle(input.AppName, input.Release, input.Set, input.Delete)
	}

	summaryLine := fmt.Sprintf("Updated `%s` values: %s", input.AppName, summarizeValueChanges(input.Set, input.Delete))

	group := util.ArgoCD.ExtractGroup(input.ProjectID)
	project := util.ArgoCD.ExtractProject(input.ProjectID)
	labels := []string{
		apiCreatedLabel,
		"type:app-update",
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

	svc.logger.Info().
		Int("pr_number", prNumber).
		Str("values_file", valuesFile).
		Int("changes", len(changes)).
		Msg("App values updated successfully")

	// Redact secret values in the response; the real values were already committed.
	return &UpdateAppOutput{
		PRNumber:   prNumber,
		PRURL:      prURL,
		BranchName: branch,
		BaseBranch: baseBranch,
		ValuesFile: valuesFile,
		Changes:    fileformat.RedactValueChanges(changes),
	}, nil
}
