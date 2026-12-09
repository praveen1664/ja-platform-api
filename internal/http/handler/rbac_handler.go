package handler

import (
	"net/http"

	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

// ProjectSummary is the API-facing subset of domain.Project (no Data or FilePath).
type ProjectSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
}

// PolicyProjectAccess is the API-facing version of rbac.ProjectAccess.
type PolicyProjectAccess struct {
	Project      ProjectSummary                         `json:"project"`
	AccessLevel  rbac.AccessLevel                       `json:"access_level"`
	Environments map[string]rbac.EnvironmentPermissions `json:"environments"`
}

// PolicySecretPathAccess is the API-facing version of rbac.SecretPathAccess.
type PolicySecretPathAccess struct {
	Paths        []string                          `json:"paths"`
	Environments map[string]rbac.SecretPermissions `json:"environments"`
}

// PolicySecretProjectAccess is the API-facing version of rbac.SecretProjectAccess.
type PolicySecretProjectAccess struct {
	Project ProjectSummary           `json:"project"`
	Paths   []PolicySecretPathAccess `json:"paths"`
}

// PolicyRoleEntry is the API-facing version of rbac.RolePolicy.
type PolicyRoleEntry struct {
	RoleName      string                      `json:"role_name"`
	SourceProject ProjectSummary              `json:"source_project"`
	Projects      []PolicyProjectAccess       `json:"projects"`
	Secrets       []PolicySecretProjectAccess `json:"secrets,omitempty"`
}

// PolicyResponse is the JSON response for GET /api/v1/rbac/policy.
type PolicyResponse struct {
	Roles map[string]PolicyRoleEntry `json:"roles"`
}

// RBACHandler handles RBAC policy endpoints.
type RBACHandler struct {
	rbacService *rbac.Service
}

// NewRBACHandler creates a new RBAC handler.
func NewRBACHandler(rbacService *rbac.Service) *RBACHandler {
	return &RBACHandler{rbacService: rbacService}
}

// RegisterRoutes registers RBAC routes on the given mux.
func (h *RBACHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/rbac/policy", h.GetPolicy)
}

// GetPolicy returns the computed RBAC policy.
// Non-admin users see only their own roles. Admin users see the full policy.
// Supports query filters: ?role=<name> and ?project=<id>.
func (h *RBACHandler) GetPolicy(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	policy := h.rbacService.GetPolicy()
	if policy == nil {
		writeJSON(w, PolicyResponse{Roles: map[string]PolicyRoleEntry{}})
		return
	}

	// Query filters
	filterRole := r.URL.Query().Get("role")
	filterProject := r.URL.Query().Get("project")

	// Determine which roles the user can see. Uses the capped tier so a service
	// credential forbidden from admin cannot read the full cross-project policy.
	isAdmin := user.AdminMode && user.MaxEffectiveAdminTier() > rbac.AdminTierNone

	result := PolicyResponse{Roles: make(map[string]PolicyRoleEntry)}

	for roleName, rp := range policy.Roles {
		// Non-admin: only show roles the user has
		if !isAdmin && !userHasRole(user.Groups, roleName) {
			continue
		}

		// Apply role filter
		if filterRole != "" && roleName != filterRole {
			continue
		}

		entry := PolicyRoleEntry{
			RoleName: rp.RoleName,
		}
		if rp.SourceProject != nil {
			entry.SourceProject = ProjectSummary{
				ID:    rp.SourceProject.ID,
				Name:  rp.SourceProject.Name,
				Group: rp.SourceProject.Group,
			}
		}

		for _, pa := range rp.Projects {
			// Apply project filter
			if filterProject != "" && pa.Project != nil && pa.Project.ID != filterProject {
				continue
			}

			ppa := PolicyProjectAccess{
				AccessLevel:  pa.AccessLevel,
				Environments: pa.Environments,
			}
			if pa.Project != nil {
				ppa.Project = ProjectSummary{
					ID:    pa.Project.ID,
					Name:  pa.Project.Name,
					Group: pa.Project.Group,
				}
			}
			entry.Projects = append(entry.Projects, ppa)
		}

		// Populate secrets
		for _, sa := range rp.Secrets {
			psa := PolicySecretProjectAccess{}
			if sa.Project != nil {
				psa.Project = ProjectSummary{
					ID:    sa.Project.ID,
					Name:  sa.Project.Name,
					Group: sa.Project.Group,
				}
			}
			for _, pa := range sa.Paths {
				psa.Paths = append(psa.Paths, PolicySecretPathAccess{
					Paths:        pa.Paths,
					Environments: pa.Environments,
				})
			}
			entry.Secrets = append(entry.Secrets, psa)
		}

		// Only include if projects remain after filtering
		if len(entry.Projects) > 0 || filterProject == "" {
			result.Roles[roleName] = entry
		}
	}

	writeJSON(w, result)
}

// userHasRole checks if the user has a specific role in their groups.
func userHasRole(groups []string, role string) bool {
	for _, g := range groups {
		if g == role {
			return true
		}
	}
	return false
}
