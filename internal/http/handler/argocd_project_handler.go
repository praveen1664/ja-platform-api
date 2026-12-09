package handler

import (
	"errors"
	"net/http"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// ArgoCDProjectHandler handles HTTP requests for ArgoCD project creation.
type ArgoCDProjectHandler struct {
	service      service.ArgoCDProjectServiceInterface
	authzService service.AuthorizationServiceInterface
}

// NewArgoCDProjectHandler creates a new ArgoCD project handler.
func NewArgoCDProjectHandler(svc service.ArgoCDProjectServiceInterface, authzService service.AuthorizationServiceInterface) *ArgoCDProjectHandler {
	return &ArgoCDProjectHandler{service: svc, authzService: authzService}
}

// RegisterRoutes registers ArgoCD project API routes.
func (h *ArgoCDProjectHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/argocd/projects", h.CreateProject)
	mux.HandleFunc("GET /api/v1/argocd/provider-clusters", h.GetProviderClusters)
}

type createArgoCDProjectRequest struct {
	ProviderClusters []string `json:"provider_clusters"`
	Project          string   `json:"project"`
	App              string   `json:"app"`
	ProjectCode      string   `json:"project_code"`
	PRNumber         int      `json:"pr_number,omitempty"`
	Draft            bool     `json:"draft,omitempty"`
}

type createArgoCDProjectResponse struct {
	PRNumber     int      `json:"pr_number"`
	PRURL        string   `json:"pr_url"`
	BranchName   string   `json:"branch_name"`
	BaseBranch   string   `json:"base_branch"`
	FilesCreated []string `json:"files_created"`
}

// CreateProject handles POST /api/v1/argocd/projects.
func (h *ArgoCDProjectHandler) CreateProject(w http.ResponseWriter, r *http.Request) {
	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	var req createArgoCDProjectRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	if !h.authzService.CanWrite(user, req.Project) {
		log.Debug().
			Str("user", user.Email).
			Strs("groups", user.Groups).
			Str("project", req.Project).
			Msg("User not authorized to create ArgoCD project")
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to create projects in this group")
		return
	}

	input := service.CreateArgoCDProjectInput{
		ProviderClusters: req.ProviderClusters,
		Project:          req.Project,
		App:              req.App,
		ProjectCode:      req.ProjectCode,
		PRNumber:         req.PRNumber,
		Draft:            req.Draft,
	}

	output, err := h.service.CreateProject(r.Context(), input)
	if err != nil {
		if errors.Is(err, domainTypes.ErrRepoNotAllowed) {
			writeError(w, http.StatusForbidden, "Repository not allowed", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "Failed to create ArgoCD project", err.Error())
		return
	}

	resp := createArgoCDProjectResponse{
		PRNumber:     output.PRNumber,
		PRURL:        output.PRURL,
		BranchName:   output.BranchName,
		BaseBranch:   output.BaseBranch,
		FilesCreated: output.FilesCreated,
	}
	writeJSON(w, &resp)
}

// GetProviderClusters handles GET /api/v1/argocd/provider-clusters.
func (h *ArgoCDProjectHandler) GetProviderClusters(w http.ResponseWriter, _ *http.Request) {
	// Convert map[string]map[string]bool to map[string][]string
	result := make(map[string][]string, len(service.ValidProviderClusters))
	for provider, clusters := range service.ValidProviderClusters {
		clusterList := make([]string, 0, len(clusters))
		for cluster := range clusters {
			clusterList = append(clusterList, cluster)
		}
		result[provider] = clusterList
	}
	writeJSON(w, result)
}
