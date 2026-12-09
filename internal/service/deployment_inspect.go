package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
)

// InspectInput is the input for the Inspect operation.
type InspectInput struct {
	Provider    string
	Cluster     string
	ProjectID   string
	AppName     string
	ShowSecrets bool
}

// InspectManifest is a single rendered manifest in the inspect response.
type InspectManifest struct {
	Kind      string                 `json:"kind"`
	Name      string                 `json:"name"`
	Namespace string                 `json:"namespace"`
	Values    []fileformat.FlatValue `json:"values"`
}

// InspectOutput is the output from the Inspect operation.
type InspectOutput struct {
	Manifests []InspectManifest `json:"manifests"`
}

// Inspect returns the fully rendered K8s manifests for an application, flattened per manifest.
func (svc *DeploymentService) Inspect(ctx context.Context, input InspectInput) (*InspectOutput, error) {
	provider := input.Provider
	if provider == "" {
		return nil, errors.New("provider is required")
	}

	syncClient, err := svc.syncClientForProvider(provider)
	if err != nil {
		return nil, err
	}

	// Discover ArgoCD app name
	argoAppName, err := svc.discoverArgoAppName(ctx, syncClient, input.Provider, input.Cluster, input.ProjectID, input.AppName)
	if err != nil {
		return nil, fmt.Errorf("failed to discover app name: %w", err)
	}

	rawManifests, err := syncClient.GetManifests(ctx, argoAppName)
	if err != nil {
		return nil, fmt.Errorf("failed to get manifests: %w", err)
	}

	jsonFmt := &fileformat.JSONFormat{}
	var manifests []InspectManifest

	for _, rm := range rawManifests {
		// Encode the manifest content as JSON for flattening
		jsonBytes, marshalErr := json.Marshal(rm.Content)
		if marshalErr != nil {
			continue
		}

		flat, flatErr := jsonFmt.Flatten(jsonBytes)
		if flatErr != nil {
			continue
		}

		// Redact secrets
		if !input.ShowSecrets {
			if rm.Kind == "Secret" {
				flat = redactSecretManifest(flat)
			} else {
				flat = fileformat.RedactFlatValues(flat)
			}
		}

		manifests = append(manifests, InspectManifest{
			Kind:      rm.Kind,
			Name:      rm.Name,
			Namespace: rm.Namespace,
			Values:    flat,
		})
	}

	return &InspectOutput{Manifests: manifests}, nil
}

// redactSecretManifest redacts data and stringData fields in a Secret manifest.
func redactSecretManifest(values []fileformat.FlatValue) []fileformat.FlatValue {
	result := make([]fileformat.FlatValue, len(values))
	for i, v := range values {
		switch {
		case strings.HasPrefix(v.Path, "data."), strings.HasPrefix(v.Path, "stringData."), fileformat.IsSecretPath(v.Path):
			result[i] = fileformat.FlatValue{Path: v.Path, Value: fileformat.RedactedValue}
		default:
			result[i] = v
		}
	}
	return result
}
