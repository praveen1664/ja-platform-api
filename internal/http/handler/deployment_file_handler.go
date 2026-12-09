package handler

import (
	"errors"
	"net/http"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// writeServiceError writes a 400 for validation errors, 500 for server-side errors.
func writeServiceError(w http.ResponseWriter, err error) {
	var validationErr *domainTypes.ValidationError
	if errors.As(err, &validationErr) {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
}

// DeploymentFileHandler handles the unified /api/v1/deploy/apps/files endpoint.
// Intentionally separate from DeploymentHandler — the old handler keeps serving
// deprecated endpoints for the frontend, while this handler serves the new unified API.
type DeploymentFileHandler struct {
	service      service.DeploymentServiceInterface
	authzService service.AuthorizationServiceInterface
}

// NewDeploymentFileHandler creates a new deployment file handler.
func NewDeploymentFileHandler(svc service.DeploymentServiceInterface, authzService service.AuthorizationServiceInterface) *DeploymentFileHandler {
	return &DeploymentFileHandler{
		service:      svc,
		authzService: authzService,
	}
}

// RegisterRoutes registers the unified file management API routes.
func (h *DeploymentFileHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/deploy/apps/files", h.GetFiles)
	mux.HandleFunc("PUT /api/v1/deploy/apps/files", h.UpdateFile)
	mux.HandleFunc("POST /api/v1/deploy/apps/files", h.CreateFile)
	mux.HandleFunc("DELETE /api/v1/deploy/apps/files", h.DeleteFiles)
}

// GetFiles handles GET /api/v1/deploy/apps/files
// Modes:
//   - No file/all params → list mode (metadata only)
//   - file=X (repeatable) → content mode for specific files
//   - all=true → content mode for all files
//
// @operationId file-get.
func (h *DeploymentFileHandler) GetFiles(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	q := r.URL.Query()

	provider := q.Get("provider")
	cluster := q.Get("cluster")
	projectID := q.Get("project_id")
	appName := q.Get("app_name")

	if provider == "" || cluster == "" || projectID == "" || appName == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "provider, cluster, project_id, and app_name are required")
		return
	}

	if !h.authzService.CanReadFromCluster(user, projectID, cluster) {
		writeClusterForbidden(w, "read files")
		return
	}

	prNumber := parsePRNumber(w, r)
	if prNumber == -1 {
		return
	}

	input := service.FileGetInput{
		Provider:  provider,
		Cluster:   cluster,
		ProjectID: projectID,
		AppName:   appName,
		Files:     q["file"],
		All:       q.Get("all") == "true",
		Raw:       q.Get("raw") == "true",
		PRNumber:  prNumber,
	}

	output, err := h.service.FileGet(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Str("app", appName).Msg("Failed to get files")
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	writeJSON(w, output)
}

// fileUpdateRequest is the JSON body for PUT /api/v1/deploy/apps/files.
type fileUpdateRequest struct {
	Provider  string   `json:"provider"`
	Cluster   string   `json:"cluster"`
	ProjectID string   `json:"project_id"`
	AppName   string   `json:"app_name"`
	File      string   `json:"file"`
	Set       []string `json:"set,omitempty"`
	Delete    []string `json:"delete,omitempty"`
	Content   string   `json:"content,omitempty"`
	Title     string   `json:"title,omitempty"`
	AutoMerge bool     `json:"auto_merge,omitempty"`
	PRNumber  int      `json:"pr_number,omitempty"`
	Draft     bool     `json:"draft,omitempty"`
}

// UpdateFile handles PUT /api/v1/deploy/apps/files
// @operationId file-update.
func (h *DeploymentFileHandler) UpdateFile(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	var req fileUpdateRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	if req.Provider == "" || req.Cluster == "" || req.ProjectID == "" || req.AppName == "" || req.File == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "provider, cluster, project_id, app_name, and file are required")
		return
	}

	if !h.authzService.CanWriteToCluster(user, req.ProjectID, req.Cluster) {
		writeClusterForbidden(w, "update files")
		return
	}

	input := service.FileUpdateInput{
		Provider:  req.Provider,
		Cluster:   req.Cluster,
		ProjectID: req.ProjectID,
		AppName:   req.AppName,
		File:      req.File,
		Set:       req.Set,
		Delete:    req.Delete,
		Content:   req.Content,
		Title:     req.Title,
		AutoMerge: req.AutoMerge,
		PRNumber:  req.PRNumber,
		Draft:     req.Draft,
	}

	output, err := h.service.FileUpdate(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Str("app", req.AppName).Str("file", req.File).Msg("Failed to update file")
		writeServiceError(w, err)
		return
	}

	writeJSON(w, output)
}

// fileCreateRequest is the JSON body for POST /api/v1/deploy/apps/files.
type fileCreateRequest struct {
	Provider      string `json:"provider"`
	Cluster       string `json:"cluster"`
	ProjectID     string `json:"project_id"`
	AppName       string `json:"app_name"`
	File          string `json:"file"`
	Content       string `json:"content"`
	Type          string `json:"type"`
	ConfigmapName string `json:"configmap_name,omitempty"`
	Title         string `json:"title,omitempty"`
	AutoMerge     bool   `json:"auto_merge,omitempty"`
	PRNumber      int    `json:"pr_number,omitempty"`
	Draft         bool   `json:"draft,omitempty"`
}

// CreateFile handles POST /api/v1/deploy/apps/files
// @operationId file-create.
func (h *DeploymentFileHandler) CreateFile(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	var req fileCreateRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	if req.Provider == "" || req.Cluster == "" || req.ProjectID == "" || req.AppName == "" || req.File == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "provider, cluster, project_id, app_name, and file are required")
		return
	}

	if !h.authzService.CanWriteToCluster(user, req.ProjectID, req.Cluster) {
		writeClusterForbidden(w, "create files")
		return
	}

	input := service.FileCreateInput{
		Provider:      req.Provider,
		Cluster:       req.Cluster,
		ProjectID:     req.ProjectID,
		AppName:       req.AppName,
		File:          req.File,
		Content:       req.Content,
		Type:          req.Type,
		ConfigmapName: req.ConfigmapName,
		Title:         req.Title,
		AutoMerge:     req.AutoMerge,
		PRNumber:      req.PRNumber,
		Draft:         req.Draft,
	}

	output, err := h.service.FileCreate(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Str("app", req.AppName).Str("file", req.File).Msg("Failed to create file")
		writeServiceError(w, err)
		return
	}

	writeJSONCreated(w, output)
}

// fileDeleteRequest is the JSON body for DELETE /api/v1/deploy/apps/files.
type fileDeleteRequest struct {
	Provider  string   `json:"provider"`
	Cluster   string   `json:"cluster"`
	ProjectID string   `json:"project_id"`
	AppName   string   `json:"app_name"`
	Files     []string `json:"files"`
	Title     string   `json:"title,omitempty"`
	AutoMerge bool     `json:"auto_merge,omitempty"`
	PRNumber  int      `json:"pr_number,omitempty"`
	Draft     bool     `json:"draft,omitempty"`
}

// DeleteFiles handles DELETE /api/v1/deploy/apps/files
// @operationId file-delete.
func (h *DeploymentFileHandler) DeleteFiles(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	var req fileDeleteRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	if req.Provider == "" || req.Cluster == "" || req.ProjectID == "" || req.AppName == "" || len(req.Files) == 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "provider, cluster, project_id, app_name, and files are required")
		return
	}

	if !h.authzService.CanWriteToCluster(user, req.ProjectID, req.Cluster) {
		writeClusterForbidden(w, "delete files")
		return
	}

	input := service.FileDeleteInput{
		Provider:  req.Provider,
		Cluster:   req.Cluster,
		ProjectID: req.ProjectID,
		AppName:   req.AppName,
		Files:     req.Files,
		Title:     req.Title,
		AutoMerge: req.AutoMerge,
		PRNumber:  req.PRNumber,
		Draft:     req.Draft,
	}

	output, err := h.service.FileDelete(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Str("app", req.AppName).Msg("Failed to delete files")
		writeServiceError(w, err)
		return
	}

	writeJSON(w, output)
}
