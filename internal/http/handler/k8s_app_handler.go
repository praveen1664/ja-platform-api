package handler

import (
	"errors"
	"net/http"

	"github.com/jinzhu/copier"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// K8sAppHandler holds the HTTP handlers for k8s app configuration endpoints.
type K8sAppHandler struct {
	service      service.K8sAppServiceInterface
	authzService service.AuthorizationServiceInterface
}

// NewK8sAppHandler creates a new k8s app handler.
func NewK8sAppHandler(svc service.K8sAppServiceInterface, authzService service.AuthorizationServiceInterface) *K8sAppHandler {
	return &K8sAppHandler{
		service:      svc,
		authzService: authzService,
	}
}

// RegisterRoutes registers all k8s app API routes.
func (h *K8sAppHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/k8s/apps", h.GetK8sApp)
	mux.HandleFunc("PUT /api/v1/k8s/apps", h.UpdateK8sApp)
	mux.HandleFunc("GET /api/v1/k8s/apps/permissions", h.GetK8sAppPermissions)
	mux.HandleFunc("GET /api/v1/k8s/apps/pull-requests", h.ListK8sAppPullRequests)
}

// GetK8sApp handles GET /api/v1/k8s/apps?cluster={cluster}&project_id={project_id}&app={appName}&provider={provider}.
func (h *K8sAppHandler) GetK8sApp(w http.ResponseWriter, r *http.Request) {
	cluster := r.URL.Query().Get("cluster")
	projectID := r.URL.Query().Get("project_id")
	appName := r.URL.Query().Get("app")
	provider := r.URL.Query().Get("provider") // optional, defaults to "aws"

	if cluster == "" || projectID == "" || appName == "" {
		writeError(w, http.StatusBadRequest, "Missing parameters", "cluster, project_id, and app query parameters are required")
		return
	}

	input := service.GetAppConfigInput{
		Provider:  provider,
		Cluster:   cluster,
		ProjectID: projectID,
		AppName:   appName,
	}

	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	if !h.authzService.CanReadFromCluster(user, input.ProjectID, input.Cluster) {
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to access this app")
		return
	}

	output, err := h.service.GetAppConfig(r.Context(), input)
	if err != nil {
		log.Debug().Err(err).Str("cluster", cluster).Str("project_id", projectID).Str("app_name", appName).Msg("Failed to get k8s app config")
		if errors.Is(err, domainTypes.ErrRepoNotAllowed) {
			writeError(w, http.StatusForbidden, "Repository not allowed", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "Failed to get k8s app config", err.Error())
		return
	}

	var resp types.GetK8sAppResponse
	_ = copier.Copy(&resp, output)
	writeJSON(w, &resp)
}

// GetK8sAppPermissions handles GET /api/v1/k8s/apps/permissions?cluster={cluster}&project_id={project_id}&app={appName}&provider={provider}.
func (h *K8sAppHandler) GetK8sAppPermissions(w http.ResponseWriter, r *http.Request) {
	cluster := r.URL.Query().Get("cluster")
	projectID := r.URL.Query().Get("project_id")

	if cluster == "" || projectID == "" {
		writeError(w, http.StatusBadRequest, "Missing parameters", "cluster and project_id query parameters are required")
		return
	}

	user := requireUser(w, r)
	if user == nil {
		return
	}

	canWrite := h.authzService.CanWriteToCluster(user, projectID, cluster)

	writeJSON(w, map[string]bool{"can_write": canWrite})
}

// UpdateK8sApp handles PUT /api/v1/k8s/apps?cluster={cluster}&project_id={project_id}&app={appName}&provider={provider}.
func (h *K8sAppHandler) UpdateK8sApp(w http.ResponseWriter, r *http.Request) {
	cluster := r.URL.Query().Get("cluster")
	projectID := r.URL.Query().Get("project_id")
	appName := r.URL.Query().Get("app")
	provider := r.URL.Query().Get("provider") // optional, defaults to "aws"

	if cluster == "" || projectID == "" || appName == "" {
		writeError(w, http.StatusBadRequest, "Missing parameters", "cluster, project_id, and app query parameters are required")
		return
	}

	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	// Check write permission
	if !h.authzService.CanWriteToCluster(user, projectID, cluster) {
		log.Debug().
			Str("user", user.Email).
			Strs("groups", user.Groups).
			Str("project_id", projectID).
			Msg("User not authorized to update app")
		writeClusterForbidden(w, "update apps")
		return
	}

	var req types.UpdateK8sAppRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	// Set query parameters in the request if not already set
	if req.Provider == "" {
		req.Provider = provider
	}
	if req.Cluster == "" {
		req.Cluster = cluster
	}
	if req.ProjectID == "" {
		req.ProjectID = projectID
	}
	if req.AppName == "" {
		req.AppName = appName
	}

	// Validate query parameters match request body (if provided in body)
	// Note: provider is optional, so we only validate if both are non-empty
	if req.Cluster != cluster || req.ProjectID != projectID || req.AppName != appName {
		writeError(w, http.StatusBadRequest, "Parameter mismatch", "Query parameters must match request body")
		return
	}
	if provider != "" && req.Provider != "" && req.Provider != provider {
		writeError(w, http.StatusBadRequest, "Parameter mismatch", "Provider query parameter must match request body")
		return
	}

	var input service.UpdateAppConfigInput
	_ = copier.Copy(&input, &req)

	output, err := h.service.UpdateAppConfig(r.Context(), input)
	if err != nil {
		if errors.Is(err, domainTypes.ErrRepoNotAllowed) {
			writeError(w, http.StatusForbidden, "Repository not allowed", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "Failed to update k8s app config", err.Error())
		return
	}

	var resp types.UpdateK8sAppResponse
	_ = copier.Copy(&resp, output)
	writeJSON(w, &resp)
}

// ListK8sAppPullRequests handles GET /api/v1/k8s/apps/pull-requests?cluster={cluster}&project_id={project_id}&app={appName}&provider={provider}.
func (h *K8sAppHandler) ListK8sAppPullRequests(w http.ResponseWriter, r *http.Request) {
	cluster := r.URL.Query().Get("cluster")
	projectID := r.URL.Query().Get("project_id")
	appName := r.URL.Query().Get("app")
	provider := r.URL.Query().Get("provider") // optional, defaults to "aws"

	if cluster == "" || projectID == "" || appName == "" {
		writeError(w, http.StatusBadRequest, "Missing parameters", "cluster, project_id, and app query parameters are required")
		return
	}

	input := service.ListAppPullRequestsInput{
		Provider:  provider,
		Cluster:   cluster,
		ProjectID: projectID,
		AppName:   appName,
	}

	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	if !h.authzService.CanReadFromCluster(user, input.ProjectID, input.Cluster) {
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to access this app")
		return
	}

	output, err := h.service.ListAppPullRequests(r.Context(), input)
	if err != nil {
		log.Debug().Err(err).
			Str("cluster", cluster).
			Str("project_id", projectID).
			Str("app", appName).
			Msg("Failed to list k8s app pull requests")
		if errors.Is(err, domainTypes.ErrRepoNotAllowed) {
			writeError(w, http.StatusForbidden, "Repository not allowed", err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "Failed to list pull requests", err.Error())
		return
	}

	resp := types.ListK8sAppPullRequestsResponse{
		PullRequests: output.PullRequests,
		Total:        output.Total,
	}
	writeJSON(w, &resp)
}
