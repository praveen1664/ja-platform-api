package handler

import (
	"encoding/json"
	"net/http"

	"github.com/justadvancetechnology/ja-platform-api/internal/skills"
)

// SkillsHandler serves the skills catalog to any authenticated caller.
// Skills are capability documentation, not user data — no RBAC required.
type SkillsHandler struct {
	catalog *skills.Catalog
}

// NewSkillsHandler creates a handler backed by the given catalog.
func NewSkillsHandler(catalog *skills.Catalog) *SkillsHandler {
	return &SkillsHandler{catalog: catalog}
}

// RegisterRoutes wires up GET /api/v1/skills and GET /api/v1/skills/{name}.
func (h *SkillsHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/skills", h.list)
	mux.HandleFunc("GET /api/v1/skills/{name}", h.get)
}

type skillIndexEntry struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Triggers    []string `json:"triggers"`
}

func (h *SkillsHandler) list(w http.ResponseWriter, _ *http.Request) {
	all := h.catalog.List()
	entries := make([]skillIndexEntry, 0, len(all))
	for _, s := range all {
		entries = append(entries, skillIndexEntry{
			Name:        s.Name,
			Description: s.Description,
			Triggers:    s.Triggers,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"skills": entries})
}

func (h *SkillsHandler) get(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	skill, err := h.catalog.Get(name)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(skill)
}
