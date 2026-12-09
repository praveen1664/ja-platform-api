package handler

import (
	"errors"
	"net/http"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// HelmChartHandler handles HTTP requests for Helm chart schema endpoints.
type HelmChartHandler struct {
	helmChartService service.HelmChartServiceInterface
}

// NewHelmChartHandler creates a new Helm chart handler.
func NewHelmChartHandler(helmChartService service.HelmChartServiceInterface) *HelmChartHandler {
	return &HelmChartHandler{
		helmChartService: helmChartService,
	}
}

// RegisterRoutes registers the Helm chart routes on the given mux.
func (h *HelmChartHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/helm/chart-schema", h.GetChartSchema)
}

// GetChartSchema handles GET /api/v1/helm/chart-schema?repo=<url>&chart=<name>&version=<ver>.
func (h *HelmChartHandler) GetChartSchema(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	repo := r.URL.Query().Get("repo")
	chart := r.URL.Query().Get("chart")
	version := r.URL.Query().Get("version") // optional

	if repo == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "repo query parameter is required")
		return
	}
	if chart == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "chart query parameter is required")
		return
	}

	schema, err := h.helmChartService.GetValuesSchema(ctx, repo, chart, version)
	if err != nil {
		var helmErr *service.HelmChartError
		if errors.As(err, &helmErr) {
			writeError(w, helmErr.Code, "helm_chart_error", helmErr.Message)
			return
		}
		log.Error().Err(err).
			Str("repo", repo).
			Str("chart", chart).
			Str("version", version).
			Msg("Failed to get chart schema")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to get chart schema")
		return
	}

	w.Header().Set("Content-Type", "application/schema+json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(schema); err != nil { //nolint:gosec // G705: writes a JSON schema with Content-Type application/schema+json; no HTML context
		log.Error().Err(err).Msg("Failed to write schema response")
	}
}
