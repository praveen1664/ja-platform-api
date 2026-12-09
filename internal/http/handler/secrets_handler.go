package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// SecretsHandler handles HTTP requests for secrets management HTTP API endpoints.
type SecretsHandler struct {
	store       secrets.SecretStore
	authService service.AuthorizationServiceInterface
}

// NewSecretsHandler creates a new SecretsHandler.
func NewSecretsHandler(store secrets.SecretStore, authService service.AuthorizationServiceInterface) *SecretsHandler {
	return &SecretsHandler{
		store:       store,
		authService: authService,
	}
}

// RegisterRoutes registers all routes for the SecretsHandler with the given mux.
func (h *SecretsHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/secrets", h.listSecrets)
	mux.HandleFunc("GET /api/v1/secrets/detail", h.getSecret)
	mux.HandleFunc("POST /api/v1/secrets", h.createSecret)
	mux.HandleFunc("PUT /api/v1/secrets", h.updateSecret)
	mux.HandleFunc("POST /api/v1/secrets/delete", h.deleteSecret)
	mux.HandleFunc("GET /api/v1/secrets/projects", h.listProjects)
	mux.HandleFunc("GET /api/v1/secrets/folders", h.listFolders)
	mux.HandleFunc("POST /api/v1/secrets/folders", h.createFolder)
	mux.HandleFunc("POST /api/v1/secrets/folders/delete", h.deleteFolder)
}

func handleSecretError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, secrets.ErrSecretNotFound):
		writeError(w, http.StatusNotFound, "not_found", "the requested secret was not found")
	case errors.Is(err, secrets.ErrAuthFailed):
		log.Error().Err(err).Msg("Secrets provider authentication failed")
		writeError(w, http.StatusBadGateway, "upstream_auth_failed", "failed to authenticate with the secrets provider")
	default:
		log.Error().Err(err).Msg("Secrets operation failed")
		writeError(w, http.StatusInternalServerError, "secret_operation_failed", "an internal error occurred while processing the secrets request")
	}
}

func (h *SecretsHandler) checkAccess(r *http.Request, projectID, environment, secretPath string, isWrite bool) bool {
	user := authctx.FromContext(r.Context())
	if user == nil {
		return false
	}
	return h.authService.CanAccessSecret(user, projectID, secretPath, environment, isWrite)
}

// resolveProject resolves a project slug or UUID to a UUID via the secret store.
func (h *SecretsHandler) resolveProject(r *http.Request, slugOrID string) (string, error) {
	return h.store.ResolveProjectID(r.Context(), slugOrID)
}

// --- Endpoints ---

func (h *SecretsHandler) listProjects(w http.ResponseWriter, r *http.Request) {
	user := authctx.FromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	projects, err := h.store.ListProjects(r.Context())
	if err != nil {
		handleSecretError(w, err)
		return
	}

	// Filter projects to only those the user has secret access to
	var filtered []secrets.Project
	for _, p := range projects {
		if h.authService.CanAccessAnySecret(user, p.ID) || h.authService.CanAccessAnySecret(user, p.Slug) {
			filtered = append(filtered, p)
		}
	}

	writeJSON(w, map[string]interface{}{
		"projects": filtered,
		"total":    len(filtered),
	})
}

func (h *SecretsHandler) listSecrets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	projectID := q.Get("project_id")
	env := q.Get("environment")
	path := q.Get("secret_path")

	if projectID == "" || env == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "project_id and environment are required parameters")
		return
	}
	if path == "" {
		path = "/"
	}

	// RBAC: root path "/" is allowed if user has any secret access to the project
	// (list strips values, so metadata-only access is safe). Deeper paths check exact match.
	user := authctx.FromContext(r.Context())
	if path == "/" {
		if user == nil || !h.authService.CanAccessAnySecret(user, projectID) {
			writeError(w, http.StatusForbidden, "forbidden", "You do not have read access to secrets in this project")
			return
		}
	} else if !h.checkAccess(r, projectID, env, path, false) {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have read access to secrets at this path")
		return
	}

	resolved, err := h.resolveProject(r, projectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown project: "+projectID)
		return
	}

	secretsList, err := h.store.List(r.Context(), resolved, env, path)
	if err != nil {
		handleSecretError(w, err)
		return
	}

	// Strip secret values from list response — use secrets-get for full values
	for i := range secretsList {
		secretsList[i].Value = ""
	}

	// Also include folders at this path so users can discover the structure
	folders, err := h.store.ListFolders(r.Context(), resolved, env, path)
	if err != nil {
		// Non-fatal: return secrets without folders
		folders = nil
	}

	// Build full paths for folders
	parentPath := strings.TrimRight(path, "/")
	folderPaths := make([]string, len(folders))
	for i, f := range folders {
		folderPaths[i] = parentPath + "/" + f.Name + "/"
	}

	writeJSON(w, map[string]interface{}{
		"secrets": secretsList,
		"folders": folderPaths,
		"total":   len(secretsList),
	})
}

func (h *SecretsHandler) getSecret(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	projectID := q.Get("project_id")
	env := q.Get("environment")
	path := q.Get("secret_path")
	name := q.Get("name")
	expand := q.Get("expand_references") == "true"

	if projectID == "" || env == "" || path == "" || name == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "project_id, environment, secret_path, and name are required parameters")
		return
	}

	if !h.checkAccess(r, projectID, env, path, false) {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have read access to this secret")
		return
	}

	resolved, err := h.resolveProject(r, projectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown project: "+projectID)
		return
	}

	var readOpts []secrets.ReadOption
	if expand {
		readOpts = append(readOpts, secrets.WithExpandReferences())
	}
	secret, err := h.store.Get(r.Context(), resolved, env, path, name, readOpts...)
	if err != nil {
		handleSecretError(w, err)
		return
	}

	writeJSON(w, map[string]interface{}{
		"secret": secret,
	})
}

type folderReqBody struct {
	ProjectID   string `json:"project_id"`
	Environment string `json:"environment"`
	SecretPath  string `json:"secret_path"`
	Name        string `json:"name"`
}

func parseFolderRequest(r *http.Request) (*folderReqBody, error) {
	var body folderReqBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, err
	}
	return &body, nil
}

type secretReqBody struct {
	ProjectID   string `json:"project_id"`
	Environment string `json:"environment"`
	SecretPath  string `json:"secret_path"`
	Name        string `json:"name"`
	Value       string `json:"value"` // Required for create/update, optional for delete
}

func parseSecretRequest(r *http.Request) (*secretReqBody, error) {
	var body secretReqBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, err
	}
	return &body, nil
}

func (h *SecretsHandler) createSecret(w http.ResponseWriter, r *http.Request) {
	body, err := parseSecretRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}

	if body.ProjectID == "" || body.Environment == "" || body.SecretPath == "" || body.Name == "" || body.Value == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "project_id, environment, secret_path, name, and value are required properties")
		return
	}

	if !h.checkAccess(r, body.ProjectID, body.Environment, body.SecretPath, true) {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have write access to create secrets at this path")
		return
	}

	resolved, err := h.resolveProject(r, body.ProjectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown project: "+body.ProjectID)
		return
	}

	secret, err := h.store.Create(r.Context(), resolved, body.Environment, body.SecretPath, body.Name, body.Value)
	if err != nil {
		handleSecretError(w, err)
		return
	}

	writeJSON(w, map[string]interface{}{
		"secret": secret,
	})
}

func (h *SecretsHandler) updateSecret(w http.ResponseWriter, r *http.Request) {
	body, err := parseSecretRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}

	if body.ProjectID == "" || body.Environment == "" || body.SecretPath == "" || body.Name == "" || body.Value == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "project_id, environment, secret_path, name, and value are required properties")
		return
	}

	if !h.checkAccess(r, body.ProjectID, body.Environment, body.SecretPath, true) {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have write access to update secrets at this path")
		return
	}

	resolved, err := h.resolveProject(r, body.ProjectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown project: "+body.ProjectID)
		return
	}

	secret, err := h.store.Update(r.Context(), resolved, body.Environment, body.SecretPath, body.Name, body.Value)
	if err != nil {
		handleSecretError(w, err)
		return
	}

	writeJSON(w, map[string]interface{}{
		"secret": secret,
	})
}

func (h *SecretsHandler) deleteSecret(w http.ResponseWriter, r *http.Request) {
	body, err := parseSecretRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}

	if body.ProjectID == "" || body.Environment == "" || body.SecretPath == "" || body.Name == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "project_id, environment, secret_path, and name are required properties")
		return
	}

	if !h.checkAccess(r, body.ProjectID, body.Environment, body.SecretPath, true) {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have write access to delete secrets at this path")
		return
	}

	resolved, err := h.resolveProject(r, body.ProjectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown project: "+body.ProjectID)
		return
	}

	err = h.store.Delete(r.Context(), resolved, body.Environment, body.SecretPath, body.Name)
	if err != nil {
		handleSecretError(w, err)
		return
	}

	writeJSON(w, map[string]interface{}{
		"message": "Secret " + body.Name + " deleted successfully",
	})
}

func (h *SecretsHandler) listFolders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	projectID := q.Get("project_id")
	env := q.Get("environment")
	path := q.Get("secret_path")

	if projectID == "" || env == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "project_id and environment are required parameters")
		return
	}
	if path == "" {
		path = "/"
	}

	user := authctx.FromContext(r.Context())
	if user == nil || !h.authService.CanAccessAnySecret(user, projectID) {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have access to secrets in this project")
		return
	}

	resolved, err := h.resolveProject(r, projectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown project: "+projectID)
		return
	}

	folders, err := h.store.ListFolders(r.Context(), resolved, env, path)
	if err != nil {
		handleSecretError(w, err)
		return
	}

	// Return full paths so CLI completion values are directly usable
	parentPath := strings.TrimRight(path, "/")
	for i := range folders {
		folders[i].Name = parentPath + "/" + folders[i].Name + "/"
	}

	writeJSON(w, map[string]interface{}{
		"folders": folders,
		"total":   len(folders),
	})
}

func (h *SecretsHandler) createFolder(w http.ResponseWriter, r *http.Request) {
	body, err := parseFolderRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	if body.ProjectID == "" || body.Environment == "" || body.SecretPath == "" || body.Name == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "project_id, environment, secret_path, and name are required properties")
		return
	}
	if !h.checkAccess(r, body.ProjectID, body.Environment, body.SecretPath, true) {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have write access to create folders at this path")
		return
	}
	resolved, err := h.resolveProject(r, body.ProjectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown project: "+body.ProjectID)
		return
	}
	folder, err := h.store.CreateFolder(r.Context(), resolved, body.Environment, body.SecretPath, body.Name)
	if err != nil {
		handleSecretError(w, err)
		return
	}
	writeJSON(w, map[string]interface{}{
		"folder": folder,
	})
}

func (h *SecretsHandler) deleteFolder(w http.ResponseWriter, r *http.Request) {
	body, err := parseFolderRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	if body.ProjectID == "" || body.Environment == "" || body.SecretPath == "" || body.Name == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "project_id, environment, secret_path, and name are required properties")
		return
	}
	if !h.checkAccess(r, body.ProjectID, body.Environment, body.SecretPath, true) {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have write access to delete folders at this path")
		return
	}
	resolved, err := h.resolveProject(r, body.ProjectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown project: "+body.ProjectID)
		return
	}
	err = h.store.DeleteFolder(r.Context(), resolved, body.Environment, body.SecretPath, body.Name)
	if err != nil {
		handleSecretError(w, err)
		return
	}
	writeJSON(w, map[string]interface{}{
		"message": "Folder " + body.Name + " deleted successfully",
	})
}
