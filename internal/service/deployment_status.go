package service

import (
	"context"
	"errors"
	"fmt"
)

// StatusInput is the input for the Status operation.
type StatusInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
}

// StatusOutput is the output from the Status operation.
type StatusOutput struct {
	SyncStatus   string `json:"sync_status"`
	HealthStatus string `json:"health_status"`
	Revision     string `json:"revision"`
}

// Status returns the current sync and health state of an application.
func (svc *DeploymentService) Status(ctx context.Context, input StatusInput) (*StatusOutput, error) {
	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
	}

	syncClient, err := svc.syncClientForProvider(provider)
	if err != nil {
		return nil, err
	}

	argoAppName, err := svc.discoverArgoAppName(ctx, syncClient, input.Provider, input.Cluster, input.ProjectID, input.AppName)
	if err != nil {
		return nil, fmt.Errorf("failed to discover app name: %w", err)
	}

	status, err := syncClient.GetAppStatus(ctx, argoAppName)
	if err != nil {
		return nil, fmt.Errorf("failed to get app status: %w", err)
	}
	if status == nil {
		return nil, fmt.Errorf("no status returned for application %s", argoAppName)
	}

	return &StatusOutput{
		SyncStatus:   status.SyncStatus,
		HealthStatus: status.HealthStatus,
		Revision:     status.Revision,
	}, nil
}
