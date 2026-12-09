package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// ProjectHandler handles HTTP requests for project endpoints.
type ProjectHandler struct {
	service               service.ProjectServiceInterface
	authzService          service.AuthorizationServiceInterface
	updateConfigValidator *util.SchemaValidator
}

// NewProjectHandler creates a new project handler.
// updateConfigSchema is the raw JSON Schema for validating UpdateProjectConfig requests.
func NewProjectHandler(svc service.ProjectServiceInterface, authzService service.AuthorizationServiceInterface, updateConfigSchema []byte) *ProjectHandler {
	validator, err := util.NewSchemaValidatorFromContent(updateConfigSchema)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create project config update schema validator")
	}
	return &ProjectHandler{
		service:               svc,
		authzService:          authzService,
		updateConfigValidator: validator,
	}
}

// RegisterRoutes registers the project routes on the given mux.
func (h *ProjectHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/projects", h.ListProjects)
	mux.HandleFunc("GET /api/v1/projects/pull-requests", h.ListProjectPullRequests) // Must be before {id}
	mux.HandleFunc("GET /api/v1/projects/{id}", h.GetProject)
	mux.HandleFunc("GET /api/v1/projects/{id}/config", h.GetProjectConfig)
	mux.HandleFunc("PUT /api/v1/projects/{id}/config", h.UpdateProjectConfig)
}

// ListProjectsResponse is the response for listing projects.
type ListProjectsResponse struct {
	Projects []domain.Project `json:"projects"`
	Total    int              `json:"total"`
}

// ListProjects handles GET /api/v1/projects
// Query params: group (optional) - filter by group.
func (h *ProjectHandler) ListProjects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	group := r.URL.Query().Get("group")

	var projects []domain.Project
	var err error

	if group != "" {
		projects, err = h.service.ListByGroup(ctx, group)
		if err != nil {
			log.Error().Err(err).Str("group", group).Msg("Failed to list projects by group")
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to list projects")
			return
		}
		log.Debug().Str("group", group).Int("count", len(projects)).Msg("Listed projects by group")
	} else {
		projects, err = h.service.ListAll(ctx)
		if err != nil {
			log.Error().Err(err).Msg("Failed to list all projects")
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to list projects")
			return
		}
		log.Info().Int("count", len(projects)).Msg("Listed all projects")
	}

	// Filter projects by user's project access
	var accessible []domain.Project
	for _, p := range projects {
		if h.authzService.CanReadProject(user, p.ID) {
			accessible = append(accessible, p)
		}
	}
	projects = accessible

	// Ensure projects is never nil
	if projects == nil {
		projects = []domain.Project{}
	}

	response := ListProjectsResponse{
		Projects: projects,
		Total:    len(projects),
	}

	log.Info().
		Int("total", len(projects)).
		Msg("Sending projects response")

	writeJSON(w, response)
}

// FlatValueResponse is a single flattened value in the config response.
type FlatValueResponse struct {
	Path  string      `json:"path"`
	Value interface{} `json:"value"`
}

// GetProject handles GET /api/v1/projects/{id}
// Returns project metadata plus flattened config values.
func (h *ProjectHandler) GetProject(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "project ID is required")
		return
	}

	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	if !h.authzService.CanReadProject(user, id) {
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to access this project")
		return
	}

	// raw=true asks for the unflattened file text, which the config editor
	// needs to render and edit structured yaml. Without it the response only
	// carries the flattened values[]. See JA-2893.
	raw := r.URL.Query().Get("raw") == "true"

	// Parse optional pr_number from query string
	var prNumber int
	if prStr := r.URL.Query().Get("pr_number"); prStr != "" {
		var parseErr error
		prNumber, parseErr = strconv.Atoi(prStr)
		if parseErr != nil || prNumber < 1 {
			writeError(w, http.StatusBadRequest, "bad_request", "pr_number must be a positive integer")
			return
		}
	}

	project, err := h.service.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, domainTypes.ErrNotFound) {
			log.Debug().Str("id", id).Err(err).Msg("Project not found")
			writeError(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		log.Error().Str("id", id).Err(err).Msg("Failed to get project")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to get project")
		return
	}
	if project == nil {
		log.Debug().Str("id", id).Msg("Project not found (nil result)")
		writeError(w, http.StatusNotFound, "not_found", "project not found")
		return
	}

	// Fetch and flatten config
	_, content, configErr := h.service.GetConfig(ctx, service.GetProjectConfigInput{ID: id, PRNumber: prNumber})
	values := make([]FlatValueResponse, 0)
	if configErr != nil {
		log.Warn().Str("id", id).Err(configErr).Msg("Failed to fetch project config for flattening")
	} else {
		yamlFmt := &fileformat.YAMLFormat{}
		flatValues, flatErr := yamlFmt.Flatten([]byte(content))
		if flatErr != nil {
			log.Warn().Str("id", id).Err(flatErr).Msg("Failed to flatten project config")
		} else {
			flatValues = fileformat.RedactFlatValues(flatValues)
			values = make([]FlatValueResponse, len(flatValues))
			for i, v := range flatValues {
				values[i] = FlatValueResponse{Path: v.Path, Value: v.Value}
			}
		}
	}

	// Return only documented metadata fields + values (not raw Data which may contain secrets).
	// When raw=true, also include the unflattened file text for the config editor;
	// this is gated by the same CanReadProject check as the flattened view above.
	rawContent := ""
	if raw && configErr == nil {
		rawContent = content
	}
	writeJSON(w, struct {
		ID       string              `json:"id"`
		Name     string              `json:"name"`
		Group    string              `json:"group"`
		FilePath string              `json:"file_path"`
		Values   []FlatValueResponse `json:"values"`
		Content  string              `json:"content,omitempty"`
	}{
		ID:       project.ID,
		Name:     project.Name,
		Group:    project.Group,
		FilePath: project.FilePath,
		Values:   values,
		Content:  rawContent,
	})
}

// GetProjectConfig handles GET /api/v1/projects/{id}/config
// Kept for backward compatibility — redirects to GetProject internally.
func (h *ProjectHandler) GetProjectConfig(w http.ResponseWriter, r *http.Request) {
	h.GetProject(w, r)
}

// UpdateProjectConfigRequest is the request for updating project configuration.
type UpdateProjectConfigRequest struct {
	FilePath    string   `json:"file_path"`
	Content     string   `json:"content"`
	Set         []string `json:"set"`
	Delete      []string `json:"delete"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	PRNumber    int      `json:"pr_number,omitempty"`
	Draft       bool     `json:"draft,omitempty"`
}

// UpdateProjectConfigResponse is the response for updating project configuration.
type UpdateProjectConfigResponse struct {
	PRNumber int    `json:"pr_number"`
	PRURL    string `json:"pr_url"`
}

// UpdateProjectConfig handles PUT /api/v1/projects/{id}/config.
func (h *ProjectHandler) UpdateProjectConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "project ID is required")
		return
	}

	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	if !h.authzService.CanWrite(user, id) {
		log.Debug().
			Str("user", user.Email).
			Strs("groups", user.Groups).
			Str("project_id", id).
			Msg("User not authorized to update project config")
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to update this project's config")
		return
	}

	var req UpdateProjectConfigRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	// Validate: --set/--delete and --content are mutually exclusive
	hasSet := len(req.Set) > 0
	hasDelete := len(req.Delete) > 0
	hasContent := req.Content != ""

	if (hasSet || hasDelete) && hasContent {
		writeError(w, http.StatusBadRequest, "bad_request", "--set/--delete and --content are mutually exclusive")
		return
	}
	if !hasSet && !hasDelete && !hasContent {
		// Distinguish "no flags at all" from "empty content"
		if req.Content == "" && req.FilePath != "" {
			writeError(w, http.StatusBadRequest, "bad_request", "--content must not be empty")
			return
		}
		writeError(w, http.StatusBadRequest, "bad_request", "either --set, --delete, or --content must be provided")
		return
	}

	// Validate request against schema
	data := map[string]interface{}{
		"title": req.Title,
	}
	if req.FilePath != "" {
		data["file_path"] = req.FilePath
	}
	if req.Content != "" {
		data["content"] = req.Content
	}
	if hasSet {
		setVals := make([]interface{}, len(req.Set))
		for i, s := range req.Set {
			setVals[i] = s
		}
		data["set"] = setVals
	}
	if hasDelete {
		delVals := make([]interface{}, len(req.Delete))
		for i, d := range req.Delete {
			delVals[i] = d
		}
		data["delete"] = delVals
	}
	if req.Description != "" {
		data["description"] = req.Description
	}
	if err := h.updateConfigValidator.Validate(data); err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	var filePath, content string
	if hasSet || hasDelete {
		// Fetch current config, apply operations, use result as content
		currentFilePath, currentContent, getErr := h.service.GetConfig(ctx, service.GetProjectConfigInput{ID: id, PRNumber: req.PRNumber})
		if getErr != nil {
			if errors.Is(getErr, domainTypes.ErrNotFound) {
				writeError(w, http.StatusNotFound, "not_found", getErr.Error())
				return
			}
			log.Error().Str("id", id).Err(getErr).Msg("Failed to fetch current config")
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to fetch current config")
			return
		}
		filePath = currentFilePath

		ops, buildErr := fileformat.BuildOperations(req.Set, req.Delete)
		if buildErr != nil {
			writeError(w, http.StatusBadRequest, "bad_request", buildErr.Error())
			return
		}

		yamlFmt := &fileformat.YAMLFormat{}
		updatedBytes, _, applyErr := yamlFmt.Apply([]byte(currentContent), ops)
		if applyErr != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "failed to apply operations: "+applyErr.Error())
			return
		}
		content = string(updatedBytes)
	} else {
		if req.FilePath == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "file_path is required when using --content")
			return
		}
		filePath = req.FilePath
		content = req.Content
	}

	prNumber, prURL, err := h.service.UpdateConfig(ctx, service.UpdateProjectConfigInput{
		ID:          id,
		FilePath:    filePath,
		Content:     content,
		Set:         req.Set,
		Delete:      req.Delete,
		Title:       req.Title,
		Description: req.Description,
		PRNumber:    req.PRNumber,
		Draft:       req.Draft,
	})
	if err != nil {
		if errors.Is(err, domainTypes.ErrNotFound) {
			log.Debug().Str("id", id).Err(err).Msg("Project not found for update")
			writeError(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		if strings.Contains(err.Error(), "validation failed") {
			log.Warn().Str("id", id).Err(err).Msg("Project config validation failed")
			writeError(w, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
		log.Error().Str("id", id).Err(err).Msg("Failed to update project config")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to update project config")
		return
	}

	response := UpdateProjectConfigResponse{
		PRNumber: prNumber,
		PRURL:    prURL,
	}

	writeJSON(w, response)
}

// ListProjectPullRequests handles GET /api/v1/projects/pull-requests?project_id={project_id}.
func (h *ProjectHandler) ListProjectPullRequests(w http.ResponseWriter, r *http.Request) {
	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	projectID := r.URL.Query().Get("project_id")
	if projectID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "project_id query parameter is required")
		return
	}

	if !h.authzService.CanReadProject(user, projectID) {
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to access this project")
		return
	}

	input := service.ListProjectPullRequestsInput{
		ProjectID: projectID,
	}

	output, err := h.service.ListProjectPullRequests(r.Context(), input)
	if err != nil {
		log.Error().Err(err).
			Str("project_id", projectID).
			Msg("Failed to list project pull requests")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to list pull requests")
		return
	}
	if output == nil {
		log.Error().Str("project_id", projectID).Msg("List pull requests returned no result and no error")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to list pull requests")
		return
	}

	response := types.ListProjectPullRequestsResponse{
		PullRequests: output.PullRequests,
		Total:        output.Total,
	}

	writeJSON(w, response)
}
