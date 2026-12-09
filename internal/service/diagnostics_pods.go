package service

import "context"

// Pods lists pods for an application by resolving through ArgoCD manifests.
func (svc *DiagnosticsService) Pods(ctx context.Context, input PodListInput) (*PodListOutput, error) {
	pods, err := svc.resolvePods(ctx, input.Provider, input.Cluster, input.ProjectID, input.AppName)
	if err != nil {
		return nil, err
	}

	return &PodListOutput{
		Pods:  pods,
		Total: len(pods),
	}, nil
}
