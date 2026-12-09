package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// DiagnosticsProviderInterface abstracts low-level K8s operations.
// Defined in the service package, implemented by internal/client/kube.
// contextName is the kubeconfig context (e.g., "aws-apps-dev-1").
type DiagnosticsProviderInterface interface {
	ListPods(ctx context.Context, contextName, namespace string, labelSelector string) ([]PodInfo, error)
	ListContexts() []string // returns all available kubeconfig context names
	GetLogs(ctx context.Context, contextName, namespace, pod, container string, follow bool, tailLines int64, since string, limitBytes int64) (io.ReadCloser, error)
	GetEvents(ctx context.Context, contextName, namespace, objectName, objectKind string) ([]EventInfo, error)
	DescribePod(ctx context.Context, contextName, namespace, pod string) (*PodDetail, error)
}

// DiagnosticsServiceInterface defines high-level diagnostics operations.
// Consumers interact by app name — resolution to K8s resources is internal.
type DiagnosticsServiceInterface interface {
	Pods(ctx context.Context, input PodListInput) (*PodListOutput, error)
	SearchPods(ctx context.Context, query string, provider, cluster string) ([]PodSearchResult, []PodSearchError, error)
	Logs(ctx context.Context, input LogsInput) (*LogsOutput, error)
	Events(ctx context.Context, input EventsInput) (*EventsOutput, error)
	Describe(ctx context.Context, input DescribeInput) (*DescribeOutput, error)
}

// defaultPodSearchTimeout bounds each per-cluster pod listing during
// SearchPods, so a single slow or unreachable cluster cannot block the
// whole cross-cluster search.
const defaultPodSearchTimeout = 8 * time.Second

// DiagnosticsService implements DiagnosticsServiceInterface.
type DiagnosticsService struct {
	syncClients      map[string]SyncClientInterface // keyed by provider
	kubeClient       DiagnosticsProviderInterface
	logger           zerolog.Logger
	podSearchTimeout time.Duration // per-cluster timeout for SearchPods
}

// NewDiagnosticsService creates a new diagnostics service.
func NewDiagnosticsService(
	syncClients map[string]SyncClientInterface,
	kubeClient DiagnosticsProviderInterface,
) *DiagnosticsService {
	return &DiagnosticsService{
		syncClients:      syncClients,
		kubeClient:       kubeClient,
		logger:           log.With().Str("service", "diagnostics").Logger(),
		podSearchTimeout: defaultPodSearchTimeout,
	}
}

// syncClientForProvider returns the SyncClientInterface for the given provider.
func (svc *DiagnosticsService) syncClientForProvider(provider string) (SyncClientInterface, error) {
	if provider == "" {
		return nil, errors.New("provider is required")
	}
	if len(svc.syncClients) == 0 {
		return nil, errors.New("diagnostics require deployment backend configuration (set ARGOCD_{AWS,OVH}_SERVER_URL and ARGOCD_{AWS,OVH}_AUTH_TOKEN)")
	}
	client, ok := svc.syncClients[provider]
	if !ok {
		providers := make([]string, 0, len(svc.syncClients))
		for p := range svc.syncClients {
			providers = append(providers, p)
		}
		return nil, fmt.Errorf("no ArgoCD backend configured for provider %q (configured: %v)", provider, providers)
	}
	return client, nil
}

// discoverArgoAppName finds the actual ArgoCD application name by querying the API.
// Translates the public cluster name to the ArgoCD spec.destination.name before matching.
func (svc *DiagnosticsService) discoverArgoAppName(ctx context.Context, client SyncClientInterface, provider, cluster, projectID, appName string) (string, error) {
	apps, err := client.ListApps(ctx, projectID)
	if err != nil {
		return "", fmt.Errorf("failed to list apps for project %s: %w", projectID, err)
	}
	return findArgoApp(apps, ArgoDestinationName(provider, cluster), appName)
}

// contextName maps provider + cluster to the kubeconfig context name.
func contextName(provider, cluster string) string {
	return fmt.Sprintf("%s-%s", provider, cluster)
}

// ExtractPodSelector extracts the namespace and label selector from a RawManifest.
// Supports: Deployment, StatefulSet, DaemonSet, ReplicaSet, Job, CronJob.
func ExtractPodSelector(manifest RawManifest) (namespace, labelSelector string, err error) {
	namespace = manifest.Namespace

	// Navigate to spec.selector.matchLabels based on kind
	var selectorMap map[string]interface{}

	switch manifest.Kind {
	case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "Job":
		selectorMap = nestedMap(manifest.Content, "spec", "selector", "matchLabels")
	case "CronJob":
		selectorMap = nestedMap(manifest.Content, "spec", "jobTemplate", "spec", "selector", "matchLabels")
	default:
		return "", "", fmt.Errorf("unsupported workload kind: %s", manifest.Kind)
	}

	if len(selectorMap) == 0 {
		return namespace, "", nil // no selector — caller may use owner-reference fallback
	}

	// Build label selector string: "key1=value1,key2=value2"
	parts := make([]string, 0, len(selectorMap))
	for k, v := range selectorMap {
		parts = append(parts, fmt.Sprintf("%s=%v", k, v))
	}
	return namespace, strings.Join(parts, ","), nil
}

// nestedMap safely navigates a nested map[string]interface{} by keys.
func nestedMap(m map[string]interface{}, keys ...string) map[string]interface{} {
	current := m
	for _, key := range keys {
		next, ok := current[key]
		if !ok {
			return nil
		}
		nextMap, ok := next.(map[string]interface{})
		if !ok {
			return nil
		}
		current = nextMap
	}
	return current
}

// workloadKinds is the set of K8s workload kinds that create pods.
var workloadKinds = map[string]bool{
	"Deployment":  true,
	"StatefulSet": true,
	"DaemonSet":   true,
	"ReplicaSet":  true,
	"Job":         true,
	"CronJob":     true,
}

// resolvePods is the shared resolution logic used by Pods, Events, Describe, and Logs.
// It resolves an app name to its pods via ArgoCD manifests -> K8s pod listing.
func (svc *DiagnosticsService) resolvePods(ctx context.Context, provider, cluster, projectID, appName string) ([]PodInfo, error) {
	client, err := svc.syncClientForProvider(provider)
	if err != nil {
		return nil, err
	}

	argoAppName, err := svc.discoverArgoAppName(ctx, client, provider, cluster, projectID, appName)
	if err != nil {
		return nil, err
	}

	manifests, err := client.GetManifests(ctx, argoAppName)
	if err != nil {
		return nil, fmt.Errorf("failed to get manifests for %s: %w", argoAppName, err)
	}

	ctxName := contextName(provider, cluster)
	var allPods []PodInfo

	// Parallelize per-manifest ListPods calls to reduce end-to-end latency.
	// Use a cancellable context so that a failing request can cancel remaining work.
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type podsRes struct {
		pods []PodInfo
		err  error
	}

	results := make(chan podsRes, len(manifests))
	var wg sync.WaitGroup

	for _, m := range manifests {
		if !workloadKinds[m.Kind] {
			continue
		}

		namespace, labelSelector, err := ExtractPodSelector(m)
		if err != nil {
			svc.logger.Warn().Err(err).Str("kind", m.Kind).Str("name", m.Name).Msg("skipping workload")
			continue
		}

		if labelSelector == "" {
			// Jobs and CronJobs have no selector of their own; their pods carry job-name.
			if m.Kind != "CronJob" && m.Kind != "Job" {
				continue
			}
			labelSelector = "job-name=" + m.Name
		}

		wg.Add(1)
		go func(m RawManifest, ns, sel string) {
			defer wg.Done()
			pods, err := svc.kubeClient.ListPods(pctx, ctxName, ns, sel)
			if err != nil {
				// Attempt to send the error and cancel remaining work.
				select {
				case results <- podsRes{nil, fmt.Errorf("failed to list pods for %s/%s: %w", m.Kind, m.Name, err)}:
					cancel()
				default:
				}
				return
			}
			select {
			case results <- podsRes{pods, nil}:
			case <-pctx.Done():
			}
		}(m, namespace, labelSelector)
	}

	wg.Wait()
	close(results)

	for r := range results {
		if r.err != nil {
			return nil, r.err
		}
		allPods = append(allPods, r.pods...)
	}

	return allPods, nil
}

// SearchPods searches for pods by name across all clusters, bypassing ArgoCD entirely.
// Goes direct to the kube API: one ListPods call per cluster (all namespaces, no label selector).
// Optional provider/cluster filters restrict which contexts are searched.
func (svc *DiagnosticsService) SearchPods(ctx context.Context, query, provider, cluster string) ([]PodSearchResult, []PodSearchError, error) {
	if svc.kubeClient == nil {
		return nil, nil, errors.New("diagnostics not available (KUBE_CONFIG_PATH not set)")
	}

	queryLower := strings.ToLower(query)
	contexts := svc.kubeClient.ListContexts()

	timeout := svc.podSearchTimeout
	if timeout <= 0 {
		timeout = defaultPodSearchTimeout
	}

	var (
		results    []PodSearchResult
		searchErrs []PodSearchError
		mu         sync.Mutex
		wg         sync.WaitGroup
	)

	for _, ctxName := range contexts {
		// Apply optional filters: context format is "provider-cluster"
		if provider != "" && !strings.HasPrefix(ctxName, provider+"-") {
			continue
		}
		if cluster != "" && !strings.HasSuffix(ctxName, "-"+cluster) && ctxName != provider+"-"+cluster {
			continue
		}

		wg.Add(1)
		go func(ctxName string) {
			defer wg.Done()

			// Bound each cluster's listing so one slow or unreachable cluster
			// can't block the whole search. On failure we record the cluster
			// and return partial results instead of failing everything.
			cctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()

			// List all pods across all namespaces (empty namespace = all)
			pods, err := svc.kubeClient.ListPods(cctx, ctxName, "", "")
			if err != nil {
				svc.logger.Warn().Err(err).Str("context", ctxName).Msg("SearchPods: failed to list pods")
				mu.Lock()
				searchErrs = append(searchErrs, PodSearchError{Context: ctxName, Message: err.Error()})
				mu.Unlock()
				return
			}
			for _, pod := range pods {
				if strings.Contains(strings.ToLower(pod.Name), queryLower) ||
					strings.Contains(strings.ToLower(pod.Namespace), queryLower) {
					mu.Lock()
					results = append(results, PodSearchResult{
						PodInfo: pod,
						Context: ctxName,
					})
					mu.Unlock()
				}
			}
		}(ctxName)
	}

	wg.Wait()
	return results, searchErrs, nil
}

// resolveManifests returns the ArgoCD manifests for an app. Used by Events to
// iterate workloads for event aggregation.
func (svc *DiagnosticsService) resolveManifests(ctx context.Context, provider, cluster, projectID, appName string) ([]RawManifest, error) {
	client, err := svc.syncClientForProvider(provider)
	if err != nil {
		return nil, err
	}

	argoAppName, err := svc.discoverArgoAppName(ctx, client, provider, cluster, projectID, appName)
	if err != nil {
		return nil, err
	}

	return client.GetManifests(ctx, argoAppName)
}

// selectPod validates pod selection for Describe/Logs: auto-selects if single pod,
// errors with available pod names if multiple and none specified.
func selectPod(pods []PodInfo, requestedPod string) (string, error) {
	if requestedPod != "" {
		// Verify the requested pod exists
		for _, p := range pods {
			if p.Name == requestedPod {
				return requestedPod, nil
			}
		}
		names := make([]string, len(pods))
		for i, p := range pods {
			names[i] = p.Name
		}
		return "", fmt.Errorf("pod %q not found, available pods: %v", requestedPod, names)
	}

	if len(pods) == 0 {
		return "", errors.New("no pods found for this application")
	}
	if len(pods) == 1 {
		return pods[0].Name, nil
	}

	names := make([]string, len(pods))
	for i, p := range pods {
		names[i] = p.Name
	}
	return "", fmt.Errorf("multiple pods found, specify one with --pod: %v", names)
}
