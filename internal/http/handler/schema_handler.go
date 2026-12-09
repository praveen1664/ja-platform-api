package handler

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// SchemaHandler handles HTTP requests for schema endpoints.
type SchemaHandler struct {
	projectService service.ProjectServiceInterface
	schemas        map[string][]byte
}

// NewSchemaHandler creates a new schema handler.
func NewSchemaHandler(projectService service.ProjectServiceInterface, schemas map[string][]byte) *SchemaHandler {
	return &SchemaHandler{
		projectService: projectService,
		schemas:        schemas,
	}
}

// RegisterRoutes registers the schema routes on the given mux.
func (h *SchemaHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/infra/schemas", h.ListSchemas)
	mux.HandleFunc("GET /api/v1/infra/schemas/{name}", h.GetSchema)
}

// ListSchemas handles GET /api/v1/infra/schemas.
func (h *SchemaHandler) ListSchemas(w http.ResponseWriter, _ *http.Request) {
	names := make([]string, 0, len(h.schemas)+1)
	// Add dynamically-loaded project schema
	names = append(names, "project")
	for name := range h.schemas {
		names = append(names, name)
	}
	sort.Strings(names)

	writeJSON(w, map[string]interface{}{
		"schemas": names,
		"total":   len(names),
	})
}

// GetSchema handles GET /api/v1/infra/schemas/{name}.
func (h *SchemaHandler) GetSchema(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	name := r.PathValue("name")

	if name == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "schema name is required")
		return
	}

	var schema []byte
	var err error

	switch name {
	case "project":
		schema, err = h.projectService.GetSchema(ctx)
	default:
		// Check embedded schemas
		s, ok := h.schemas[name]
		if !ok {
			log.Debug().Str("name", name).Msg("Schema not found")
			writeError(w, http.StatusNotFound, "not_found", "schema not found: "+name)
			return
		}
		schema = s
	}

	if err != nil {
		log.Error().Err(err).Str("name", name).Msg("Failed to get schema")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to get schema")
		return
	}

	// Strip non-standard fields (method, path, response) that are only used
	// for OpenAPI generation and would cause strict JSON Schema validators (like AJV) to reject the schema.
	cleaned, stripErr := stripOpenAPIMetadata(schema)
	if stripErr != nil {
		log.Error().Err(stripErr).Str("name", name).Msg("Failed to strip metadata from schema")
		cleaned = schema // fall back to raw schema
	}

	// Return raw JSON schema with proper content type
	w.Header().Set("Content-Type", "application/schema+json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(cleaned); err != nil {
		log.Error().Err(err).Msg("Failed to write schema response")
	}
}

// SchemaVersion is the version of the schema envelope format.
// Bump major for breaking changes, minor for additive changes.
const SchemaVersion = "2.0.0"

// schemaGroups defines the CLI command group descriptions.
// This is the single source of truth — the CLI reads these from the API.
var schemaGroups = map[string]map[string]string{
	"app":      {"description": "Manage deployed applications"},
	"platform": {"description": "Manage infrastructure projects and cloud resources"},
	"changes":  {"description": "Review and approve pending changes"},
	"config":   {"description": "Manage configuration files"},
	"rbac":     {"description": "RBAC and access control"},
	"secrets":  {"description": "Secrets management"},
}

// schemaCompletions defines envelope-level completion directives shared across all schemas.
// Keyed by snake_case parameter name. Individual schema properties can still override
// with inline "completion" blocks.
var schemaCompletions = map[string]interface{}{
	"cluster": map[string]interface{}{
		"endpoint": "/api/v1/argocd/provider-clusters",
		"path":     "data",
		"map_key":  "provider",
		"params":   map[string]interface{}{},
	},
	"project_id": map[string]interface{}{
		"endpoint": "/api/v1/deploy/apps",
		"path":     "data.apps",
		"field":    "project_id",
		"params": map[string]interface{}{
			"provider": "provider",
			"cluster":  "cluster",
		},
	},
	"app_name": map[string]interface{}{
		"endpoint": "/api/v1/deploy/apps",
		"path":     "data.apps",
		"field":    "name",
		"params": map[string]interface{}{
			"provider":   "provider",
			"cluster":    "cluster",
			"project_id": "project-id",
		},
	},
	"container": map[string]interface{}{
		"endpoint": "/api/v1/deploy/apps/describe",
		"path":     "data.containers",
		"field":    "name",
		"params": map[string]interface{}{
			"provider":   "provider",
			"cluster":    "cluster",
			"project_id": "project-id",
			"app_name":   "app-name",
			"pod":        "pod",
		},
	},
	"pod": map[string]interface{}{
		"endpoint": "/api/v1/deploy/apps/pods",
		"path":     "data.pods",
		"field":    "name",
		"params": map[string]interface{}{
			"provider":   "provider",
			"cluster":    "cluster",
			"project_id": "project-id",
			"app_name":   "app-name",
		},
	},
	"group": map[string]interface{}{
		"endpoint": "/api/v1/deploy/apps",
		"path":     "data.apps",
		"field":    "group",
		"params":   map[string]interface{}{},
	},
	"app": map[string]interface{}{
		"endpoint": "/api/v1/deploy/apps",
		"path":     "data.apps",
		"field":    "name",
		"params": map[string]interface{}{
			"provider":   "provider",
			"cluster":    "cluster",
			"project_id": "project-id",
		},
	},
	"file": map[string]interface{}{
		"endpoint": "/api/v1/deploy/apps/files",
		"path":     "data.files",
		"field":    "path",
		"params": map[string]interface{}{
			"provider":   "provider",
			"cluster":    "cluster",
			"project_id": "project-id",
			"app_name":   "app-name",
		},
	},
}

// GetAllSchemas handles GET /api/v1/infra/schemas/all
// Returns a versioned envelope with schema_version, groups, and schemas.
// Writes raw JSON directly (not via writeJSON) to avoid the {"data":...} wrapper,
// since this endpoint is consumed by the CLI for dynamic command generation.
// NOTE: This is registered on the protectedMux in main.go (not via RegisterRoutes);
// the CLI sends its stored tokens after `jas login`, so auth is required here.
func (h *SchemaHandler) GetAllSchemas(w http.ResponseWriter, r *http.Request) {
	schemas := make(map[string]json.RawMessage, len(h.schemas))
	for name, raw := range h.schemas {
		schemas[name] = json.RawMessage(raw)
	}

	// Include the dynamic project schema if available
	if h.projectService != nil {
		if ps, err := h.projectService.GetSchema(r.Context()); err == nil {
			schemas["project"] = json.RawMessage(ps)
		}
	}

	envelope := map[string]interface{}{
		"schema_version": SchemaVersion,
		"groups":         schemaGroups,
		"schemas":        schemas,
		"completions":    schemaCompletions,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(envelope); err != nil {
		log.Error().Err(err).Msg("Failed to encode bulk schemas response")
	}
}

// stripOpenAPIMetadata removes non-standard JSON Schema fields that are only used for OpenAPI generation.
// This ensures the schema is valid for strict validators like AJV.
func stripOpenAPIMetadata(raw []byte) ([]byte, error) {
	var schema map[string]interface{}
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, err
	}

	delete(schema, "method")
	delete(schema, "path")
	delete(schema, "response")
	delete(schema, "parameters")

	return json.Marshal(schema)
}
