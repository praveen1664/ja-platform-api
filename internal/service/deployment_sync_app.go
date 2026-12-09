package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// validateSyncInput validates SyncAppInput against the JSON schema.
func (svc *DeploymentService) validateSyncInput(input SyncAppInput) error {
	data := map[string]interface{}{
		"provider":   input.Provider,
		"cluster":    input.Cluster,
		"project_id": input.ProjectID,
		"app_name":   input.AppName,
	}
	if input.ArgoAppName != "" {
		data["argo_app_name"] = input.ArgoAppName
	}
	if input.Prune {
		data["prune"] = true
	}
	if input.DryRun {
		data["dry_run"] = true
	}
	return svc.syncValidator.Validate(data)
}

// discoverArgoAppName finds the actual ArgoCD application name by querying the ArgoCD API.
// Translates the public cluster name to the ArgoCD spec.destination.name before matching.
func (svc *DeploymentService) discoverArgoAppName(ctx context.Context, client SyncClientInterface, provider, cluster, projectID, appName string) (string, error) {
	apps, err := client.ListApps(ctx, projectID)
	if err != nil {
		return "", fmt.Errorf("failed to list apps for project %s: %w", projectID, err)
	}
	return findArgoApp(apps, ArgoDestinationName(provider, cluster), appName)
}

// syncClientForProvider returns the SyncClientInterface for the given provider.
// Defaults to "aws" if provider is empty.
func (svc *DeploymentService) syncClientForProvider(provider string) (SyncClientInterface, error) {
	if provider == "" {
		return nil, errors.New("provider is required")
	}
	if len(svc.syncClients) == 0 {
		return nil, errors.New("sync operations require deployment backend configuration (set ARGOCD_{AWS,OVH}_SERVER_URL and ARGOCD_{AWS,OVH}_AUTH_TOKEN)")
	}
	client, ok := svc.syncClients[provider]
	if !ok {
		return nil, fmt.Errorf("no ArgoCD backend configured for provider %q (configured: %v)", provider, svc.syncClientProviders())
	}
	return client, nil
}

// syncClientProviders returns the list of configured provider names.
func (svc *DeploymentService) syncClientProviders() []string {
	providers := make([]string, 0, len(svc.syncClients))
	for p := range svc.syncClients {
		providers = append(providers, p)
	}
	return providers
}

// SyncApp triggers a deployment sync for the named application.
// If ArgoAppName is not provided, discovers the actual name via the ArgoCD API.
// Routes to the correct ArgoCD instance based on the provider field.
func (svc *DeploymentService) SyncApp(ctx context.Context, input SyncAppInput) (*SyncAppOutput, error) {
	syncClient, err := svc.syncClientForProvider(input.Provider)
	if err != nil {
		return nil, err
	}

	if validateErr := svc.validateSyncInput(input); validateErr != nil {
		return nil, validateErr
	}

	// Resolve the backend app name
	argoAppName := input.ArgoAppName
	if argoAppName == "" {
		argoAppName, err = svc.discoverArgoAppName(ctx, syncClient, input.Provider, input.Cluster, input.ProjectID, input.AppName)
		if err != nil {
			return nil, err
		}
	}

	svc.logger.Info().
		Str("provider", input.Provider).
		Str("argo_app", argoAppName).
		Bool("prune", input.Prune).
		Bool("dry_run", input.DryRun).
		Msg("Triggering sync")

	result, err := syncClient.SyncApp(ctx, argoAppName, input.Prune, input.DryRun)
	if err != nil {
		return nil, fmt.Errorf("failed to sync application %s: %w", argoAppName, err)
	}
	if result == nil {
		return nil, fmt.Errorf("no sync result returned for application %s", argoAppName)
	}

	// Normalize status to lowercase for consistent API responses
	status := strings.ToLower(result.Status)
	message := fmt.Sprintf("Application %s sync %s", input.AppName, status)

	if input.DryRun {
		message = fmt.Sprintf("Dry run: application %s would be synced to revision %s", input.AppName, result.Revision)
		status = "dry-run"
	}

	svc.logger.Info().
		Str("argo_app", argoAppName).
		Str("status", status).
		Str("revision", result.Revision).
		Msg("Sync completed")

	return &SyncAppOutput{
		Status:   status,
		Message:  message,
		Revision: result.Revision,
	}, nil
}
