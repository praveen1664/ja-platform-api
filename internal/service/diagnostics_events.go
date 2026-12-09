package service

import (
	"context"
	"sort"
	"sync"
)

// Events lists K8s events for an application by aggregating events from both
// workload resources (Deployment, StatefulSet, etc.) and their pods.
// Events are deduplicated by name and sorted by LastSeen descending.
func (svc *DiagnosticsService) Events(ctx context.Context, input EventsInput) (*EventsOutput, error) {
	// Resolve pods for the application
	pods, err := svc.resolvePods(ctx, input.Provider, input.Cluster, input.ProjectID, input.AppName)
	if err != nil {
		return nil, err
	}
	// Resolve manifests for workload-level events
	manifests, err := svc.resolveManifests(ctx, input.Provider, input.Cluster, input.ProjectID, input.AppName)
	if err != nil {
		return nil, err
	}

	ctxName := contextName(input.Provider, input.Cluster)
	seen := make(map[string]bool)
	var allEvents []EventInfo

	// Parallelize event collection across workload resources and pods.
	var mu sync.Mutex
	var wg sync.WaitGroup

	// Workload-level events (one goroutine per manifest)
	for _, m := range manifests {
		if !workloadKinds[m.Kind] {
			continue
		}
		wg.Add(1)
		go func(m RawManifest) {
			defer wg.Done()
			events, err := svc.kubeClient.GetEvents(ctx, ctxName, m.Namespace, m.Name, m.Kind)
			if err != nil {
				svc.logger.Warn().Err(err).Str("kind", m.Kind).Str("name", m.Name).Msg("failed to get workload events")
				return
			}
			mu.Lock()
			for _, evt := range events {
				key := evt.Object + "/" + evt.Reason + "/" + evt.Message
				if !seen[key] {
					seen[key] = true
					allEvents = append(allEvents, evt)
				}
			}
			mu.Unlock()
		}(m)
	}

	// Pod-level events (one goroutine per pod)
	for _, pod := range pods {
		wg.Add(1)
		go func(p PodInfo) {
			defer wg.Done()
			events, err := svc.kubeClient.GetEvents(ctx, ctxName, p.Namespace, p.Name, "Pod")
			if err != nil {
				svc.logger.Warn().Err(err).Str("pod", p.Name).Msg("failed to get pod events")
				return
			}
			mu.Lock()
			for _, evt := range events {
				key := evt.Object + "/" + evt.Reason + "/" + evt.Message
				if !seen[key] {
					seen[key] = true
					allEvents = append(allEvents, evt)
				}
			}
			mu.Unlock()
		}(pod)
	}

	wg.Wait()

	// Sort by LastSeen descending
	sort.Slice(allEvents, func(i, j int) bool {
		return allEvents[i].LastSeen > allEvents[j].LastSeen
	})

	return &EventsOutput{
		Events: allEvents,
		Total:  len(allEvents),
	}, nil
}
