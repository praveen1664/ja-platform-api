package service

import "context"

// Describe returns detailed information about a specific pod in an application.
// If the application has a single pod, it is auto-selected. If multiple pods exist,
// the caller must specify which pod via input.Pod.
func (svc *DiagnosticsService) Describe(ctx context.Context, input DescribeInput) (*DescribeOutput, error) {
	pods, err := svc.resolvePods(ctx, input.Provider, input.Cluster, input.ProjectID, input.AppName)
	if err != nil {
		return nil, err
	}

	podName, err := selectPod(pods, input.Pod)
	if err != nil {
		return nil, err
	}

	// Find the namespace from resolved pods
	var namespace string
	for _, p := range pods {
		if p.Name == podName {
			namespace = p.Namespace
			break
		}
	}

	ctxName := contextName(input.Provider, input.Cluster)
	detail, err := svc.kubeClient.DescribePod(ctx, ctxName, namespace, podName)
	if err != nil {
		return nil, err
	}

	return &DescribeOutput{PodDetail: detail}, nil
}
