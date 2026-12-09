package handler

import (
	"encoding/json"
	"net/http"
)

// MeHandler returns the caller's resolved identity.
// No RBAC needed — a user can only see their own identity.
type MeHandler struct{}

// NewMeHandler creates a handler for /api/v1/me.
func NewMeHandler() *MeHandler {
	return &MeHandler{}
}

// RegisterRoutes wires up GET /api/v1/me.
func (h *MeHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/me", h.Get)
}

type meResponse struct {
	Email     string   `json:"email"`
	Groups    []string `json:"groups"`
	AdminTier string   `json:"adminTier"`
}

// Get returns the impersonated user's email and groups.
func (h *MeHandler) Get(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}

	groups := user.Groups
	if groups == nil {
		// Ensure JSON serializes as [] instead of null
		groups = []string{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(meResponse{
		Email:  user.Email,
		Groups: groups,
		// Report the tier this credential can actually wield, so a capped service
		// credential does not advertise privileges it will be denied.
		AdminTier: user.MaxEffectiveAdminTier().String(),
	})
}
