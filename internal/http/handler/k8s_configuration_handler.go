package handler

import (
	"errors"
	"net/http"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// K8sConfigurationHandler handles HTTP requests for K8s configuration endpoints.
type K8sConfigurationHandler struct {
	service      service.K8sConfigurationServiceInterface
	authzService service.AuthorizationServiceInterface
}

// NewK8sConfigurationHandler creates a new K8s configuration handler.
func NewK8sConfigurationHandler(svc service.K8sConfigurationServiceInterface, authzService service.AuthorizationServiceInterface) *K8sConfigurationHandler {
	return &K8sConfigurationHandler{
		service:      svc,
		authzService: authzService,
	}
}

// RegisterRoutes registers the K8s configuration routes on the given mux.
func (h *K8sConfigurationHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/k8s/configurations", h.ListK8sConfigurations)
	mux.HandleFunc("GET /api/v1/k8s/configurations/{id}", h.GetK8sConfiguration)
}

// ListK8sConfigurationsResponse is the response for listing K8s configurations.
type ListK8sConfigurationsResponse struct {
	Configurations []domain.K8sConfiguration `json:"configurations"`
	Total          int                       `json:"total"`
}

// ListK8sConfigurations handles GET /api/v1/k8s/configurations
// Query params: group (optional) - filter by group.
func (h *K8sConfigurationHandler) ListK8sConfigurations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	group := r.URL.Query().Get("group")

	var configurations []domain.K8sConfiguration
	var err error

	if group != "" {
		configurations, err = h.service.ListByGroup(ctx, group)
		if err != nil {
			log.Error().Err(err).Str("group", group).Msg("Failed to list K8s configurations by group")
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to list K8s configurations")
			return
		}
		log.Debug().Str("group", group).Int("count", len(configurations)).Msg("Listed K8s configurations by group")
	} else {
		configurations, err = h.service.ListAll(ctx)
		if err != nil {
			log.Error().Err(err).Msg("Failed to list all K8s configurations")
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to list K8s configurations")
			return
		}
		log.Debug().Int("count", len(configurations)).Msg("Listed all K8s configurations")
	}

	// Filter configurations by user's project access
	var accessible []domain.K8sConfiguration
	for _, c := range configurations {
		if h.authzService.CanReadProject(user, c.ID) {
			accessible = append(accessible, c)
		}
	}
	configurations = accessible

	// Ensure configurations is never nil
	if configurations == nil {
		configurations = []domain.K8sConfiguration{}
	}

	response := ListK8sConfigurationsResponse{
		Configurations: configurations,
		Total:          len(configurations),
	}

	writeJSON(w, response)
}

// GetK8sConfiguration handles GET /api/v1/k8s/configurations/{id}
// ID format: group-name (e.g., "ja-testing").
func (h *K8sConfigurationHandler) GetK8sConfiguration(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "K8s configuration ID is required")
		return
	}

	if !h.authzService.CanReadProject(user, id) {
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to access this resource")
		return
	}

	configuration, err := h.service.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, domainTypes.ErrNotFound) {
			log.Debug().Str("id", id).Err(err).Msg("K8s configuration not found")
			writeError(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		log.Error().Str("id", id).Err(err).Msg("Failed to get K8s configuration")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to get K8s configuration")
		return
	}

	writeJSON(w, configuration)
}
