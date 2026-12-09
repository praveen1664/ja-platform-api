package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/jinzhu/copier"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// parsePRNumber extracts and validates the pr_number query parameter.
// Returns 0 if not present; writes an error and returns -1 if invalid.
func parsePRNumber(w http.ResponseWriter, r *http.Request) int {
	prStr := r.URL.Query().Get("pr_number")
	if prStr == "" {
		return 0
	}
	prNum, err := strconv.Atoi(prStr)
	if err != nil || prNum < 1 {
		writeError(w, http.StatusBadRequest, "bad_request", "pr_number must be a positive integer")
		return -1
	}
	return prNum
}

// DeploymentHandler handles HTTP requests for application deployment operations.
type DeploymentHandler struct {
	service      service.DeploymentServiceInterface
	authzService service.AuthorizationServiceInterface
}

// NewDeploymentHandler creates a new deployment handler.
func NewDeploymentHandler(svc service.DeploymentServiceInterface, authzService service.AuthorizationServiceInterface) *DeploymentHandler {
	return &DeploymentHandler{
		service:      svc,
		authzService: authzService,
	}
}

// RegisterRoutes registers all deployment API routes.
func (h *DeploymentHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/deploy/apps", h.ListApps)
	mux.HandleFunc("GET /api/v1/deploy/apps/detail", h.GetAppDetail)
	mux.HandleFunc("POST /api/v1/deploy/apps", h.CreateApp)
	mux.HandleFunc("PUT /api/v1/deploy/apps/values", h.UpdateApp)
	mux.HandleFunc("POST /api/v1/deploy/apps/sync", h.SyncApp)
	mux.HandleFunc("GET /api/v1/deploy/apps/releases", h.ReleaseList)
	mux.HandleFunc("GET /api/v1/deploy/apps/releases/values", h.ReleaseGet)
	mux.HandleFunc("GET /api/v1/deploy/apps/inspect", h.Inspect)
	mux.HandleFunc("GET /api/v1/deploy/apps/status", h.AppStatus)
	mux.HandleFunc("GET /api/v1/deploy/apps/resources", h.ResourceList)
	mux.HandleFunc("GET /api/v1/deploy/apps/resources/content", h.ResourceGet)
	mux.HandleFunc("PUT /api/v1/deploy/apps/resources/content", h.ResourceUpdate)
	mux.HandleFunc("POST /api/v1/deploy/apps/resources", h.ResourceCreate)
}

// ListApps handles GET /api/v1/deploy/apps.
func (h *DeploymentHandler) ListApps(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	input := service.ListAppsInput{
		Group:     r.URL.Query().Get("group"),
		Cluster:   r.URL.Query().Get("cluster"),
		ProjectID: r.URL.Query().Get("project_id"),
		Provider:  r.URL.Query().Get("provider"),
	}

	if pageStr := r.URL.Query().Get("page"); pageStr != "" {
		page, err := strconv.Atoi(pageStr)
		if err != nil || page < 1 {
			writeError(w, http.StatusBadRequest, "bad_request", "page must be a positive integer")
			return
		}
		input.Page = page
	}
	if perPageStr := r.URL.Query().Get("per_page"); perPageStr != "" {
		perPage, err := strconv.Atoi(perPageStr)
		if err != nil || perPage < 1 {
			writeError(w, http.StatusBadRequest, "bad_request", "per_page must be a positive integer")
			return
		}
		input.PerPage = perPage
	}

	output, err := h.service.ListApps(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to list apps")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to list applications")
		return
	}

	// Filter apps by user's cluster-level read access
	var accessible []service.AppSummary
	for _, app := range output.Apps {
		if h.authzService.CanReadFromCluster(user, app.ProjectID, app.Cluster) {
			accessible = append(accessible, app)
		}
	}
	output.Apps = accessible
	output.Total = len(accessible)

	var resp types.ListAppsResponse
	_ = copier.Copy(&resp, output)
	writeJSON(w, &resp)
}

// GetAppDetail handles GET /api/v1/deploy/apps/detail.
func (h *DeploymentHandler) GetAppDetail(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	input := service.GetAppDetailInput{
		Provider:  r.URL.Query().Get("provider"),
		Cluster:   r.URL.Query().Get("cluster"),
		ProjectID: r.URL.Query().Get("project_id"),
		AppName:   r.URL.Query().Get("app_name"),
	}

	prNum := parsePRNumber(w, r)
	if prNum < 0 {
		return
	}
	input.PRNumber = prNum

	if !requireClusterAppParams(w, input.Cluster, input.ProjectID, input.AppName) {
		return
	}

	if !requireClusterRead(w, h.authzService, user, input.ProjectID, input.Cluster) {
		return
	}

	output, err := h.service.GetAppDetail(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get app detail")
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}

	var resp types.GetAppDetailResponse
	_ = copier.Copy(&resp, output)
	writeJSON(w, &resp)
}

// CreateApp handles POST /api/v1/deploy/apps.
func (h *DeploymentHandler) CreateApp(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	var req types.CreateAppRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	if !h.authzService.CanWriteToCluster(user, req.ProjectID, req.Cluster) {
		log.Debug().
			Str("user", user.Email).
			Str("project_id", req.ProjectID).
			Str("cluster", req.Cluster).
			Msg("User not authorized to create app")
		writeClusterForbidden(w, "create apps")
		return
	}

	var input service.CreateAppInput
	_ = copier.Copy(&input, &req)
	input.Releases = nil             // copier creates empty structs from strings — clear them
	input.RawReleases = req.Releases // copier can't map Releases→RawReleases (different types)

	output, err := h.service.CreateApp(r.Context(), input)
	if err != nil {
		if errors.Is(err, domainTypes.ErrRepoNotAllowed) {
			writeError(w, http.StatusForbidden, "Repository not allowed", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "Failed to create app", err.Error())
		return
	}

	var resp types.CreateAppResponse
	_ = copier.Copy(&resp, output)
	writeJSON(w, &resp)
}

// UpdateApp handles PUT /api/v1/deploy/apps/values.
func (h *DeploymentHandler) UpdateApp(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	var req types.UpdateAppRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	if !h.authzService.CanWriteToCluster(user, req.ProjectID, req.Cluster) {
		log.Debug().
			Str("user", user.Email).
			Str("project_id", req.ProjectID).
			Str("cluster", req.Cluster).
			Msg("User not authorized to update app")
		writeClusterForbidden(w, "update apps")
		return
	}

	var input service.UpdateAppInput
	_ = copier.Copy(&input, &req)

	output, err := h.service.UpdateApp(r.Context(), input)
	if err != nil {
		if errors.Is(err, domainTypes.ErrRepoNotAllowed) {
			writeError(w, http.StatusForbidden, "Repository not allowed", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "Failed to update app", err.Error())
		return
	}

	var resp types.UpdateAppResponse
	_ = copier.Copy(&resp, output)
	writeJSON(w, &resp)
}

// SyncApp handles POST /api/v1/deploy/apps/sync.
func (h *DeploymentHandler) SyncApp(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	var req types.SyncAppRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	if !h.authzService.CanWriteToCluster(user, req.ProjectID, req.Cluster) {
		log.Debug().
			Str("user", user.Email).
			Str("project_id", req.ProjectID).
			Str("cluster", req.Cluster).
			Msg("User not authorized to sync app")
		writeClusterForbidden(w, "sync apps")
		return
	}

	var input service.SyncAppInput
	_ = copier.Copy(&input, &req)

	output, err := h.service.SyncApp(r.Context(), input)
	if err != nil {
		writeArgoDiscoveryError(w, err)
		return
	}

	var resp types.SyncAppResponse
	_ = copier.Copy(&resp, output)
	writeJSON(w, &resp)
}

// ReleaseList handles GET /api/v1/deploy/apps/releases.
func (h *DeploymentHandler) ReleaseList(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	input := service.ReleaseListInput{
		Provider:  r.URL.Query().Get("provider"),
		Cluster:   r.URL.Query().Get("cluster"),
		ProjectID: r.URL.Query().Get("project_id"),
		AppName:   r.URL.Query().Get("app_name"),
	}

	prNum := parsePRNumber(w, r)
	if prNum < 0 {
		return
	}
	input.PRNumber = prNum

	if !requireClusterAppParams(w, input.Cluster, input.ProjectID, input.AppName) {
		return
	}

	if !requireClusterRead(w, h.authzService, user, input.ProjectID, input.Cluster) {
		return
	}

	output, err := h.service.ReleaseList(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to list releases")
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	writeJSON(w, output)
}

// ReleaseGet handles GET /api/v1/deploy/apps/releases/values.
func (h *DeploymentHandler) ReleaseGet(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	input := service.ReleaseGetInput{
		Provider:    r.URL.Query().Get("provider"),
		Cluster:     r.URL.Query().Get("cluster"),
		ProjectID:   r.URL.Query().Get("project_id"),
		AppName:     r.URL.Query().Get("app_name"),
		Release:     r.URL.Query().Get("release"),
		ShowSecrets: r.URL.Query().Get("show_secrets") == "true",
	}

	prNum := parsePRNumber(w, r)
	if prNum < 0 {
		return
	}
	input.PRNumber = prNum

	if !requireClusterAppParams(w, input.Cluster, input.ProjectID, input.AppName) {
		return
	}

	if !requireClusterRead(w, h.authzService, user, input.ProjectID, input.Cluster) {
		return
	}

	if !requireSecretsRead(w, h.authzService, user, input.ProjectID, input.Cluster, input.ShowSecrets) {
		return
	}

	output, err := h.service.ReleaseGet(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get release values")
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	writeJSON(w, output)
}

// Inspect handles GET /api/v1/deploy/apps/inspect.
func (h *DeploymentHandler) Inspect(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	input := service.InspectInput{
		Provider:    r.URL.Query().Get("provider"),
		Cluster:     r.URL.Query().Get("cluster"),
		ProjectID:   r.URL.Query().Get("project_id"),
		AppName:     r.URL.Query().Get("app_name"),
		ShowSecrets: r.URL.Query().Get("show_secrets") == "true",
	}

	if !requireClusterAppParams(w, input.Cluster, input.ProjectID, input.AppName) {
		return
	}

	if !requireClusterRead(w, h.authzService, user, input.ProjectID, input.Cluster) {
		return
	}

	if !requireSecretsRead(w, h.authzService, user, input.ProjectID, input.Cluster, input.ShowSecrets) {
		return
	}

	output, err := h.service.Inspect(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to inspect app")
		writeArgoDiscoveryError(w, err)
		return
	}

	writeJSON(w, output)
}

// AppStatus handles GET /api/v1/deploy/apps/status.
func (h *DeploymentHandler) AppStatus(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	input := service.StatusInput{
		Provider:  r.URL.Query().Get("provider"),
		Cluster:   r.URL.Query().Get("cluster"),
		ProjectID: r.URL.Query().Get("project_id"),
		AppName:   r.URL.Query().Get("app_name"),
	}

	if !requireClusterAppParams(w, input.Cluster, input.ProjectID, input.AppName) {
		return
	}

	if !requireClusterRead(w, h.authzService, user, input.ProjectID, input.Cluster) {
		return
	}

	output, err := h.service.Status(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get app status")
		writeArgoDiscoveryError(w, err)
		return
	}

	writeJSON(w, output)
}

// ResourceList handles GET /api/v1/deploy/apps/resources.
func (h *DeploymentHandler) ResourceList(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	input := service.ResourceListInput{
		Provider:  r.URL.Query().Get("provider"),
		Cluster:   r.URL.Query().Get("cluster"),
		ProjectID: r.URL.Query().Get("project_id"),
		AppName:   r.URL.Query().Get("app_name"),
	}

	prNum := parsePRNumber(w, r)
	if prNum < 0 {
		return
	}
	input.PRNumber = prNum

	if !requireClusterAppParams(w, input.Cluster, input.ProjectID, input.AppName) {
		return
	}

	if !requireClusterRead(w, h.authzService, user, input.ProjectID, input.Cluster) {
		return
	}

	output, err := h.service.ResourceList(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, output)
}

// ResourceGet handles GET /api/v1/deploy/apps/resources/content.
func (h *DeploymentHandler) ResourceGet(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	input := service.ResourceGetInput{
		Provider:    r.URL.Query().Get("provider"),
		Cluster:     r.URL.Query().Get("cluster"),
		ProjectID:   r.URL.Query().Get("project_id"),
		AppName:     r.URL.Query().Get("app_name"),
		File:        r.URL.Query().Get("file"),
		ShowSecrets: r.URL.Query().Get("show_secrets") == "true",
	}

	prNum := parsePRNumber(w, r)
	if prNum < 0 {
		return
	}
	input.PRNumber = prNum

	if input.File == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "file is required")
		return
	}

	if !requireClusterRead(w, h.authzService, user, input.ProjectID, input.Cluster) {
		return
	}

	if !requireSecretsRead(w, h.authzService, user, input.ProjectID, input.Cluster, input.ShowSecrets) {
		return
	}

	output, err := h.service.ResourceGet(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeJSON(w, output)
}

// ResourceUpdate handles PUT /api/v1/deploy/apps/resources/content.
func (h *DeploymentHandler) ResourceUpdate(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	var req struct {
		Provider  string   `json:"provider"`
		Cluster   string   `json:"cluster"`
		ProjectID string   `json:"project_id"`
		AppName   string   `json:"app_name"`
		File      string   `json:"file"`
		Set       []string `json:"set"`
		Content   string   `json:"content"`
		Title     string   `json:"title"`
		AutoMerge bool     `json:"auto_merge"`
		PRNumber  int      `json:"pr_number"`
		Draft     bool     `json:"draft"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}

	if !h.authzService.CanWriteToCluster(user, req.ProjectID, req.Cluster) {
		writeClusterForbidden(w, "update resources")
		return
	}

	output, err := h.service.ResourceUpdate(r.Context(), service.ResourceUpdateInput{
		Provider:  req.Provider,
		Cluster:   req.Cluster,
		ProjectID: req.ProjectID,
		AppName:   req.AppName,
		File:      req.File,
		Set:       req.Set,
		Content:   req.Content,
		Title:     req.Title,
		AutoMerge: req.AutoMerge,
		PRNumber:  req.PRNumber,
		Draft:     req.Draft,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "Failed to update resource", err.Error())
		return
	}
	writeJSON(w, output)
}

// ResourceCreate handles POST /api/v1/deploy/apps/resources.
func (h *DeploymentHandler) ResourceCreate(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	var req struct {
		Provider      string `json:"provider"`
		Cluster       string `json:"cluster"`
		ProjectID     string `json:"project_id"`
		AppName       string `json:"app_name"`
		File          string `json:"file"`
		Type          string `json:"type"`
		ConfigmapName string `json:"configmap_name"`
		Content       string `json:"content"`
		Title         string `json:"title"`
		AutoMerge     bool   `json:"auto_merge"`
		PRNumber      int    `json:"pr_number"`
		Draft         bool   `json:"draft"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}

	if !h.authzService.CanWriteToCluster(user, req.ProjectID, req.Cluster) {
		writeClusterForbidden(w, "create resources")
		return
	}

	output, err := h.service.ResourceCreate(r.Context(), service.ResourceCreateInput{
		Provider:      req.Provider,
		Cluster:       req.Cluster,
		ProjectID:     req.ProjectID,
		AppName:       req.AppName,
		File:          req.File,
		Type:          req.Type,
		ConfigmapName: req.ConfigmapName,
		Content:       req.Content,
		Title:         req.Title,
		AutoMerge:     req.AutoMerge,
		PRNumber:      req.PRNumber,
		Draft:         req.Draft,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "Failed to create resource", err.Error())
		return
	}
	writeJSON(w, output)
}
