package handler

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// Shortest query worth searching for; a single character matches nearly everything.
const minQueryLength = 2

// AppFindHandler handles cross-cluster search for apps and pods.
type AppFindHandler struct {
	deploymentSvc  service.DeploymentServiceInterface
	diagnosticsSvc service.DiagnosticsServiceInterface // nil if KUBE_CONFIG_PATH not set
	authzService   service.AuthorizationServiceInterface
}

// NewAppFindHandler creates a new app find handler.
func NewAppFindHandler(deploymentSvc service.DeploymentServiceInterface, diagnosticsSvc service.DiagnosticsServiceInterface, authzService service.AuthorizationServiceInterface) *AppFindHandler {
	return &AppFindHandler{
		deploymentSvc:  deploymentSvc,
		diagnosticsSvc: diagnosticsSvc,
		authzService:   authzService,
	}
}

// RegisterRoutes registers the find endpoint.
func (h *AppFindHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/deploy/apps/find", h.Find)
}

// findResult is a single search match.
type findResult struct {
	Type      string `json:"type"`  // "app" or "pod"
	Match     string `json:"match"` // the matched name
	Provider  string `json:"provider"`
	Cluster   string `json:"cluster"`
	ProjectID string `json:"project_id"`
	AppName   string `json:"app_name"`
	Namespace string `json:"namespace,omitempty"` // pod only
	Node      string `json:"node,omitempty"`      // pod only
	Status    string `json:"status,omitempty"`    // pod only
}

// findError records a search failure for a cluster.
type findError struct {
	AppName   string `json:"app_name,omitempty"`
	Provider  string `json:"provider"`
	Cluster   string `json:"cluster"`
	ProjectID string `json:"project_id,omitempty"`
	Message   string `json:"message"`
}

// findResponse is the API response.
type findResponse struct {
	Query        string       `json:"query"`
	Results      []findResult `json:"results"`
	Errors       []findError  `json:"errors"`
	Total        int          `json:"total"`
	AppsSearched int          `json:"apps_searched"`
}

// Find handles GET /api/v1/deploy/apps/find
// @operationId app-find.
func (h *AppFindHandler) Find(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	start := time.Now()

	user := requireUser(w, r)
	if user == nil {
		return
	}

	query := q.Get("query")
	if query == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "query parameter is required")
		return
	}
	if len(query) < minQueryLength {
		writeError(w, http.StatusBadRequest, "bad_request", "query must be at least 2 characters")
		return
	}

	podOnly := q.Get("pod") == "true"
	provider := q.Get("provider")
	cluster := q.Get("cluster")
	projectID := q.Get("project_id")
	queryLower := strings.ToLower(query)

	// Fetch all apps once (unfiltered), then filter in-memory.
	// This avoids a second API call and ensures consistent data for pod-to-app mapping.
	allAppsOutput, err := h.deploymentSvc.ListApps(r.Context(), service.ListAppsInput{})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list apps for find")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to list apps")
		return
	}

	// Apply filters in-memory
	var filteredApps []service.AppSummary
	for _, app := range allAppsOutput.Apps {
		if provider != "" && app.Provider != provider {
			continue
		}
		if cluster != "" && app.Cluster != cluster {
			continue
		}
		if projectID != "" && app.ProjectID != projectID {
			continue
		}
		filteredApps = append(filteredApps, app)
	}

	var results []findResult
	var findErrors []findError

	// Phase 1: Match app names or project IDs (skip if --pod flag is set)
	if !podOnly {
		for _, app := range filteredApps {
			nameLower := strings.ToLower(app.Name)
			projectLower := strings.ToLower(app.ProjectID)
			if !strings.Contains(nameLower, queryLower) && !strings.Contains(projectLower, queryLower) {
				continue
			}
			if !h.authzService.CanReadFromCluster(user, app.ProjectID, app.Cluster) {
				continue
			}
			results = append(results, findResult{
				Type:      "app",
				Match:     app.Name,
				Provider:  app.Provider,
				Cluster:   app.Cluster,
				ProjectID: app.ProjectID,
				AppName:   app.Name,
			})
		}
	}

	// Phase 2: Search pods directly via kubectl (bypasses ArgoCD entirely).
	// The cross-cluster pod scan is expensive, so skip it on the fast path:
	// only run it when the caller explicitly asked for pods (pod=true) or when
	// no app matched by name (fallback). This keeps the common "find an app"
	// case from paying for a full pod enumeration on every call.
	if h.diagnosticsSvc != nil && (podOnly || len(results) == 0) {
		podResults, podSearchErrs, podErr := h.diagnosticsSvc.SearchPods(r.Context(), query, provider, cluster)
		if podErr != nil {
			log.Warn().Err(podErr).Msg("Pod search unavailable")
		} else {
			// Surface per-cluster failures so a slow or unreachable cluster
			// degrades to partial results instead of an opaque timeout.
			for _, pe := range podSearchErrs {
				peProvider, peCluster := parseContext(pe.Context)
				findErrors = append(findErrors, findError{
					Provider: peProvider,
					Cluster:  peCluster,
					Message:  pe.Message,
				})
			}

			// namespace → []AppSummary lookup (from full app list for best mapping)
			appsByNS := make(map[string][]service.AppSummary)
			for _, app := range allAppsOutput.Apps {
				appsByNS[app.ProjectID] = append(appsByNS[app.ProjectID], app)
			}

			for _, pod := range podResults {
				podProvider, podCluster := parseContext(pod.Context)

				// RBAC: check user can read from this namespace on this cluster
				if !h.authzService.CanReadFromCluster(user, pod.Namespace, podCluster) {
					continue
				}

				// Map pod back to its app (3-tier strategy)
				appName := ""
				podProjectID := pod.Namespace
				if apps, ok := appsByNS[pod.Namespace]; ok && len(apps) > 0 {
					// Primary: use ArgoCD app.kubernetes.io/instance label
					if pod.ArgoApp != "" {
						for _, app := range apps {
							if strings.EqualFold(pod.ArgoApp, app.Name) {
								appName = app.Name
								break
							}
						}
						// Label present but no matching app — use label value as-is
						if appName == "" {
							appName = pod.ArgoApp
						}
					}
					// Fallback: match by owner name (deployment/statefulset → app name)
					if appName == "" {
						for _, app := range apps {
							if strings.Contains(strings.ToLower(pod.OwnerName), strings.ToLower(app.Name)) {
								appName = app.Name
								break
							}
						}
					}
					// Last resort: match pod name against app names
					if appName == "" {
						for _, app := range apps {
							if strings.Contains(strings.ToLower(pod.Name), strings.ToLower(app.Name)) {
								appName = app.Name
								break
							}
						}
					}
				}

				results = append(results, findResult{
					Type:      "pod",
					Match:     pod.Name,
					Provider:  podProvider,
					Cluster:   podCluster,
					ProjectID: podProjectID,
					AppName:   appName,
					Namespace: pod.Namespace,
					Node:      pod.Node,
					Status:    pod.Status,
				})
			}
		}
	}

	// Sort: app first, then by provider/cluster/project/app
	sort.Slice(results, func(i, j int) bool {
		if results[i].Type != results[j].Type {
			return results[i].Type == "app"
		}
		if results[i].Provider != results[j].Provider {
			return results[i].Provider < results[j].Provider
		}
		if results[i].Cluster != results[j].Cluster {
			return results[i].Cluster < results[j].Cluster
		}
		if results[i].ProjectID != results[j].ProjectID {
			return results[i].ProjectID < results[j].ProjectID
		}
		return results[i].AppName < results[j].AppName
	})

	if results == nil {
		results = []findResult{}
	}
	if findErrors == nil {
		findErrors = []findError{}
	}

	log.Info().
		Str("query", query).
		Bool("pod_only", podOnly).
		Int("results", len(results)).
		Int("apps_searched", len(filteredApps)).
		Dur("duration", time.Since(start)).
		Msg("App find completed")

	writeJSON(w, findResponse{
		Query:        query,
		Results:      results,
		Errors:       findErrors,
		Total:        len(results),
		AppsSearched: len(filteredApps),
	})
}

// parseContext splits a kubeconfig context name (e.g., "ovh-apps-dev-1") into provider and cluster.
// Format: "provider-cluster" where provider is the first segment and cluster is the rest.
func parseContext(ctxName string) (provider, cluster string) {
	parts := strings.SplitN(ctxName, "-", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return ctxName, ""
}
