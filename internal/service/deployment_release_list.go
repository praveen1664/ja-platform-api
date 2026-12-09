package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// ReleaseListInput is the input for the ReleaseList operation.
type ReleaseListInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
	PRNumber  int
}

// ReleaseListOutput is the output from the ReleaseList operation.
type ReleaseListOutput struct {
	Releases []ReleaseInfo `json:"releases"`
}

// ReleaseList returns the Helm releases for a specific application.
func (svc *DeploymentService) ReleaseList(ctx context.Context, input ReleaseListInput) (*ReleaseListOutput, error) {
	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
	}

	// Verify app exists and get app file path
	config, err := svc.k8sConfigSvc.GetByID(ctx, input.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("project %q not found", input.ProjectID)
	}
	if config == nil {
		return nil, fmt.Errorf("project %q not found", input.ProjectID)
	}
	var appFilePath string
	appFound := false
	for _, app := range config.Apps {
		if app.Name == input.AppName && app.Cluster == input.Cluster && app.Provider == provider {
			appFilePath = app.AppFilePath
			appFound = true
			break
		}
	}
	if !appFound {
		return nil, fmt.Errorf("app %q not found in project %q on %s/%s", input.AppName, input.ProjectID, provider, input.Cluster)
	}

	readBranch, err := svc.resolveReadBranch(ctx, input.PRNumber)
	if err != nil {
		return nil, err
	}

	appDir := svc.buildAppDir(provider, input.Cluster, input.ProjectID, input.AppName)
	kustomizationPath := appDir + "/kustomization.yaml"

	content, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, kustomizationPath, readBranch)
	if err != nil {
		content = "" // no kustomization.yaml — will fall through to app file fallback
	}

	charts := util.ParseHelmCharts(content)
	releases := make([]ReleaseInfo, 0, len(charts))
	for _, c := range charts {
		releaseName := c.ReleaseName
		if releaseName == "" {
			releaseName = c.Name
		}
		valuesFile := c.ValuesFile
		if valuesFile == "" {
			valuesFile = valuesFileName
		}
		releases = append(releases, ReleaseInfo{
			Name:         releaseName,
			ChartName:    c.Name,
			ChartRepo:    c.Repo,
			ChartVersion: c.Version,
			ValuesFile:   valuesFile,
		})
	}

	// Fallback: check the ArgoCD Application manifest for source-based charts
	if len(releases) == 0 {
		if chartInfo := svc.fetchAppFileChart(ctx, appFilePath, readBranch); chartInfo != nil {
			releases = append(releases, ReleaseInfo{
				Name:         chartInfo.Name,
				ChartName:    chartInfo.Name,
				ChartRepo:    chartInfo.Repo,
				ChartVersion: chartInfo.Version,
				ValuesFile:   valuesFileName,
			})
		}
	}

	return &ReleaseListOutput{Releases: releases}, nil
}
