package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// writeJSON writes a JSON response wrapped in a data field with HTTP 200 OK status.
func writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	wrapped := types.APIResponse{Data: data}
	if err := json.NewEncoder(w).Encode(wrapped); err != nil {
		log.Error().Err(err).Msg("Failed to encode JSON response")
	}
}

// writeJSONCreated writes a JSON response wrapped in a data field with HTTP 201 Created status.
func writeJSONCreated(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	wrapped := types.APIResponse{Data: data}
	if err := json.NewEncoder(w).Encode(wrapped); err != nil {
		log.Error().Err(err).Msg("Failed to encode JSON response")
	}
}

// requireUser extracts the authenticated user from the request context.
// If no user is present it writes a 401 Unauthorized response and returns nil;
// callers must return immediately when the result is nil.
func requireUser(w http.ResponseWriter, r *http.Request) *middleware.User {
	user := middleware.GetUserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "Unauthorized", "authentication required")
		return nil
	}
	return user
}

// decodeJSONBody decodes the JSON request body into dst.
// On failure it writes a 400 Bad Request response and returns false;
// callers must return immediately when the result is false.
func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON", err.Error())
		return false
	}
	return true
}

// requireClusterAppParams verifies the core cluster/project/app query parameters
// are all present. On a missing parameter it writes a 400 Bad Request response and
// returns false; callers must return immediately when the result is false.
func requireClusterAppParams(w http.ResponseWriter, cluster, projectID, appName string) bool {
	if cluster == "" || projectID == "" || appName == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "cluster, project_id, and app_name are required")
		return false
	}
	return true
}

// requireClusterRead verifies the user has cluster-level read access to the given
// project/cluster. On denial it writes a 403 Forbidden response and returns false;
// callers must return immediately when the result is false.
func requireClusterRead(w http.ResponseWriter, authz service.AuthorizationServiceInterface, user *middleware.User, projectID, cluster string) bool {
	if !authz.CanReadFromCluster(user, projectID, cluster) {
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to access this resource")
		return false
	}
	return true
}

// requireSecretsRead verifies the user may view secret values when showSecrets is
// requested. It is a no-op when showSecrets is false. On denial it writes a 403
// Forbidden response and returns false; callers must return immediately when the
// result is false.
func requireSecretsRead(w http.ResponseWriter, authz service.AuthorizationServiceInterface, user *middleware.User, projectID, cluster string, showSecrets bool) bool {
	if showSecrets && !authz.CanReadSecrets(user, projectID, cluster) {
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to view secrets")
		return false
	}
	return true
}

// writeClusterForbidden writes a 403 Forbidden response for an action denied at the
// project/cluster scope, weaving the action verb into the shared permission-denied
// message template ("you don't have permission to <action> in this project/cluster").
// Callers invoke it after their own authz check has failed, then return immediately.
func writeClusterForbidden(w http.ResponseWriter, action string) {
	writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to "+action+" in this project/cluster")
}

// writeArgoDiscoveryError classifies an error returned by ArgoCD app-name
// discovery: a types.ArgoAppNotFoundError (app has no ArgoCD-backed release)
// becomes 404/"not_found", everything else stays a generic 400/"bad_request".
// Keeps the status/code mapping in one place for the deployment handlers that
// resolve an ArgoCD app before acting (AppStatus, Inspect, SyncApp).
func writeArgoDiscoveryError(w http.ResponseWriter, err error) {
	var notFoundErr *domainTypes.ArgoAppNotFoundError
	if errors.As(err, &notFoundErr) {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeError(w, http.StatusBadRequest, "bad_request", err.Error())
}

// writeError writes an error JSON response (not wrapped in data field).
func writeError(w http.ResponseWriter, status int, errType, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	errResponse := types.ErrorResponse{
		Error:   errType,
		Message: message,
	}
	if err := json.NewEncoder(w).Encode(errResponse); err != nil {
		log.Error().Err(err).Msg("Failed to encode error response")
	}
}
