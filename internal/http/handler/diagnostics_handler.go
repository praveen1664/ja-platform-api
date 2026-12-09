package handler

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// Default number of log lines returned when the caller does not ask for a specific tail.
const defaultTailLines = 100

// maxStreamDuration is the maximum duration for SSE log streaming connections.
const maxStreamDuration = 30 * time.Minute

// DiagnosticsHandler handles HTTP requests for runtime diagnostics operations.
type DiagnosticsHandler struct {
	service      service.DiagnosticsServiceInterface
	authzService service.AuthorizationServiceInterface
}

// NewDiagnosticsHandler creates a new diagnostics handler.
// service may be nil — handler returns 501 for all endpoints when not configured.
func NewDiagnosticsHandler(svc service.DiagnosticsServiceInterface, authzService service.AuthorizationServiceInterface) *DiagnosticsHandler {
	return &DiagnosticsHandler{
		service:      svc,
		authzService: authzService,
	}
}

// RegisterRoutes registers all diagnostics API routes.
func (h *DiagnosticsHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/deploy/apps/pods", h.Pods)
	mux.HandleFunc("GET /api/v1/deploy/apps/logs", h.Logs)
	mux.HandleFunc("GET /api/v1/deploy/apps/events", h.Events)
	mux.HandleFunc("GET /api/v1/deploy/apps/describe", h.Describe)
}

// requireService checks if the diagnostics service is available.
// Returns false (and writes 501) if the service is nil.
func (h *DiagnosticsHandler) requireService(w http.ResponseWriter) bool {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "not_implemented", "diagnostics not available (KUBE_CONFIG_PATH not configured)")
		return false
	}
	return true
}

// Pods handles GET /api/v1/deploy/apps/pods.
func (h *DiagnosticsHandler) Pods(w http.ResponseWriter, r *http.Request) {
	if !h.requireService(w) {
		return
	}

	input := service.PodListInput{
		Provider:  r.URL.Query().Get("provider"),
		Cluster:   r.URL.Query().Get("cluster"),
		ProjectID: r.URL.Query().Get("project_id"),
		AppName:   r.URL.Query().Get("app_name"),
	}

	if input.Provider == "" || input.Cluster == "" || input.ProjectID == "" || input.AppName == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "provider, cluster, project_id, and app_name are required")
		return
	}

	user := requireUser(w, r)
	if user == nil {
		return
	}

	if !h.authzService.CanReadFromCluster(user, input.ProjectID, input.Cluster) {
		denyClusterAccess(w, user, input.ProjectID, input.Cluster, "view pods")
		return
	}

	output, err := h.service.Pods(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to list pods")
		writeDiagnosticsError(w, err)
		return
	}

	writeJSON(w, output)
}

// Events handles GET /api/v1/deploy/apps/events.
func (h *DiagnosticsHandler) Events(w http.ResponseWriter, r *http.Request) {
	if !h.requireService(w) {
		return
	}

	input := service.EventsInput{
		Provider:  r.URL.Query().Get("provider"),
		Cluster:   r.URL.Query().Get("cluster"),
		ProjectID: r.URL.Query().Get("project_id"),
		AppName:   r.URL.Query().Get("app_name"),
	}

	if input.Provider == "" || input.Cluster == "" || input.ProjectID == "" || input.AppName == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "provider, cluster, project_id, and app_name are required")
		return
	}

	user := requireUser(w, r)
	if user == nil {
		return
	}

	if !h.authzService.CanReadFromCluster(user, input.ProjectID, input.Cluster) {
		denyClusterAccess(w, user, input.ProjectID, input.Cluster, "view events")
		return
	}

	output, err := h.service.Events(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to list events")
		writeDiagnosticsError(w, err)
		return
	}

	writeJSON(w, output)
}

// Describe handles GET /api/v1/deploy/apps/describe.
func (h *DiagnosticsHandler) Describe(w http.ResponseWriter, r *http.Request) {
	if !h.requireService(w) {
		return
	}

	input := service.DescribeInput{
		Provider:  r.URL.Query().Get("provider"),
		Cluster:   r.URL.Query().Get("cluster"),
		ProjectID: r.URL.Query().Get("project_id"),
		AppName:   r.URL.Query().Get("app_name"),
		Pod:       r.URL.Query().Get("pod"),
	}

	if input.Provider == "" || input.Cluster == "" || input.ProjectID == "" || input.AppName == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "provider, cluster, project_id, and app_name are required")
		return
	}

	user := requireUser(w, r)
	if user == nil {
		return
	}

	if !h.authzService.CanReadFromCluster(user, input.ProjectID, input.Cluster) {
		denyClusterAccess(w, user, input.ProjectID, input.Cluster, "describe pods")
		return
	}

	output, err := h.service.Describe(r.Context(), input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to describe pod")
		writeDiagnosticsError(w, err)
		return
	}

	writeJSON(w, output)
}

// Logs handles GET /api/v1/deploy/apps/logs.
func (h *DiagnosticsHandler) Logs(w http.ResponseWriter, r *http.Request) {
	if !h.requireService(w) {
		return
	}

	follow := r.URL.Query().Get("follow") == "true"

	tailLines := int64(defaultTailLines)
	if tl := r.URL.Query().Get("tail_lines"); tl != "" {
		parsed, err := strconv.ParseInt(tl, 10, 64)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "bad_request", "tail_lines must be a positive integer")
			return
		}
		tailLines = parsed
	}

	var limitBytes int64
	if lb := r.URL.Query().Get("limit_bytes"); lb != "" {
		parsed, err := strconv.ParseInt(lb, 10, 64)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "bad_request", "limit_bytes must be a positive integer")
			return
		}
		limitBytes = parsed
	}

	input := service.LogsInput{
		Provider:   r.URL.Query().Get("provider"),
		Cluster:    r.URL.Query().Get("cluster"),
		ProjectID:  r.URL.Query().Get("project_id"),
		AppName:    r.URL.Query().Get("app_name"),
		Pod:        r.URL.Query().Get("pod"),
		Container:  r.URL.Query().Get("container"),
		Follow:     follow,
		TailLines:  tailLines,
		Since:      r.URL.Query().Get("since"),
		LimitBytes: limitBytes,
	}

	if input.Since != "" {
		if _, err := time.ParseDuration(input.Since); err != nil {
			if _, err := time.Parse(time.RFC3339, input.Since); err != nil {
				writeError(w, http.StatusBadRequest, "bad_request", "since must be a duration (e.g., 5m, 1h) or RFC3339 timestamp")
				return
			}
		}
	}

	if input.Provider == "" || input.Cluster == "" || input.ProjectID == "" || input.AppName == "" || input.Pod == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "provider, cluster, project_id, app_name, and pod are required")
		return
	}

	user := requireUser(w, r)
	if user == nil {
		return
	}

	if !h.authzService.CanReadLogs(user, input.ProjectID, input.Cluster) {
		denyClusterAccess(w, user, input.ProjectID, input.Cluster, "read logs")
		return
	}

	// For follow mode, enforce a max stream duration to prevent indefinite connections
	ctx := r.Context()
	if input.Follow {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, maxStreamDuration)
		defer cancel()
	}

	output, err := h.service.Logs(ctx, input)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get logs")
		writeDiagnosticsError(w, err)
		return
	}
	if output == nil {
		log.Error().Msg("Logs returned no result and no error")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to get logs")
		return
	}

	// SSE streaming for follow mode
	if input.Follow && output.Stream != nil {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		flusher, ok := w.(http.Flusher)
		if !ok {
			writeError(w, http.StatusInternalServerError, "internal_error", "streaming not supported")
			return
		}
		defer func() { _ = output.Stream.Close() }()
		scanner := bufio.NewScanner(output.Stream)
		for scanner.Scan() {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", scanner.Text())
			flusher.Flush()
		}
		return
	}

	writeJSON(w, output)
}

// denyClusterAccess logs a diagnostics authorization failure and writes the
// standard 403 Forbidden response. The action (e.g. "view pods") is woven into
// both the debug log and the message so the four diagnostics endpoints share a
// single denial contract. Callers invoke it only when their own authz check has
// already failed, then return immediately.
func denyClusterAccess(w http.ResponseWriter, user *middleware.User, projectID, cluster, action string) {
	log.Debug().
		Str("user", user.Email).
		Str("project_id", projectID).
		Str("cluster", cluster).
		Msg("User not authorized to " + action)
	writeClusterForbidden(w, action)
}

// writeDiagnosticsError classifies a diagnostics service error and writes the
// corresponding HTTP error response, keeping the status/code/message mapping in
// a single place so the four diagnostics endpoints stay consistent.
func writeDiagnosticsError(w http.ResponseWriter, err error) {
	status := classifyDiagnosticsError(err)
	writeError(w, status, diagnosticsErrorCode(status), err.Error())
}

// classifyDiagnosticsError returns the appropriate HTTP status for a service error.
func classifyDiagnosticsError(err error) int {
	msg := err.Error()
	switch {
	// 404: resource not found
	case strings.Contains(msg, "no application found matching"):
		return http.StatusNotFound
	// 400: user-input errors — wrong cluster (app exists on other clusters)
	case strings.Contains(msg, "check --cluster"),
		strings.Contains(msg, "ambiguous:"),
		strings.Contains(msg, "specify one with --pod"),
		strings.Contains(msg, "not found, available pods"),
		strings.Contains(msg, "no pods found"),
		strings.Contains(msg, "diagnostics not available for cluster context"),
		strings.Contains(msg, "provider is required"):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

// diagnosticsErrorCode returns the error code string for a given HTTP status.
func diagnosticsErrorCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "bad_request"
	case http.StatusNotFound:
		return "not_found"
	default:
		return "internal_error"
	}
}
