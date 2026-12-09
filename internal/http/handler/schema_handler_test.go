package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// MockProjectServiceForSchema implements ProjectServiceInterface for schema handler tests.
type MockProjectServiceForSchema struct {
	GetSchemaFunc func(ctx context.Context) ([]byte, error)
}

func (m *MockProjectServiceForSchema) ListAll(ctx context.Context) ([]domain.Project, error) {
	return nil, nil
}

func (m *MockProjectServiceForSchema) ListByGroup(ctx context.Context, group string) ([]domain.Project, error) {
	return nil, nil
}

func (m *MockProjectServiceForSchema) GetByID(ctx context.Context, id string) (*domain.Project, error) {
	return nil, nil
}

func (m *MockProjectServiceForSchema) GetConfig(ctx context.Context, input service.GetProjectConfigInput) (filePath, content string, err error) {
	return "", "", nil
}

func (m *MockProjectServiceForSchema) UpdateConfig(ctx context.Context, input service.UpdateProjectConfigInput) (prNumber int, prURL string, err error) {
	return 0, "", nil
}

func (m *MockProjectServiceForSchema) GetSchema(ctx context.Context) ([]byte, error) {
	if m.GetSchemaFunc != nil {
		return m.GetSchemaFunc(ctx)
	}
	return nil, errors.New("not implemented")
}

func (m *MockProjectServiceForSchema) ListProjectPullRequests(ctx context.Context, input service.ListProjectPullRequestsInput) (*service.ListProjectPullRequestsOutput, error) {
	return nil, nil
}

func (m *MockProjectServiceForSchema) AddCacheListener(_ service.CacheListener) {}

func (m *MockProjectServiceForSchema) GetHeadSHA() string { return "" }

func TestSchemaHandler_ListSchemas(t *testing.T) {
	schemas := map[string][]byte{
		"create-argocd-project": []byte(`{"title":"test"}`),
		"get-k8s-app":           []byte(`{"title":"test2"}`),
	}
	mock := &MockProjectServiceForSchema{}
	handler := NewSchemaHandler(mock, schemas)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/infra/schemas", http.NoBody)
	w := httptest.NewRecorder()
	handler.ListSchemas(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp struct {
		Data struct {
			Schemas []string `json:"schemas"`
			Total   int      `json:"total"`
		} `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}

	// Should include "project" (dynamic) + 2 embedded = 3
	if resp.Data.Total != 3 {
		t.Errorf("expected total 3, got %d", resp.Data.Total)
	}

	// Verify all expected schemas are present
	found := map[string]bool{}
	for _, name := range resp.Data.Schemas {
		found[name] = true
	}
	for _, expected := range []string{"project", "create-argocd-project", "get-k8s-app"} {
		if !found[expected] {
			t.Errorf("expected schema %q in list", expected)
		}
	}
}

func TestSchemaHandler_GetSchema_Embedded(t *testing.T) {
	schemaContent := []byte(`{"title":"ArgoCD Schema"}`)
	schemas := map[string][]byte{
		"create-argocd-project": schemaContent,
	}
	mock := &MockProjectServiceForSchema{}
	handler := NewSchemaHandler(mock, schemas)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/infra/schemas/create-argocd-project", http.NoBody)
	req.SetPathValue("name", "create-argocd-project")
	w := httptest.NewRecorder()
	handler.GetSchema(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/schema+json" {
		t.Errorf("expected Content-Type application/schema+json, got %s", ct)
	}
	if w.Body.String() != string(schemaContent) {
		t.Errorf("unexpected body: %s", w.Body.String())
	}
}

func TestSchemaHandler_GetSchema_Project(t *testing.T) {
	projectSchema := []byte(`{"title":"Project Schema"}`)
	mock := &MockProjectServiceForSchema{
		GetSchemaFunc: func(ctx context.Context) ([]byte, error) {
			return projectSchema, nil
		},
	}
	handler := NewSchemaHandler(mock, map[string][]byte{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/infra/schemas/project", http.NoBody)
	req.SetPathValue("name", "project")
	w := httptest.NewRecorder()
	handler.GetSchema(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if w.Body.String() != string(projectSchema) {
		t.Errorf("unexpected body: %s", w.Body.String())
	}
}

func TestSchemaHandler_GetSchema_ProjectError(t *testing.T) {
	mock := &MockProjectServiceForSchema{
		GetSchemaFunc: func(ctx context.Context) ([]byte, error) {
			return nil, errors.New("github api error")
		},
	}
	handler := NewSchemaHandler(mock, map[string][]byte{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/infra/schemas/project", http.NoBody)
	req.SetPathValue("name", "project")
	w := httptest.NewRecorder()
	handler.GetSchema(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestSchemaHandler_GetSchema_NotFound(t *testing.T) {
	mock := &MockProjectServiceForSchema{}
	handler := NewSchemaHandler(mock, map[string][]byte{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/infra/schemas/nonexistent", http.NoBody)
	req.SetPathValue("name", "nonexistent")
	w := httptest.NewRecorder()
	handler.GetSchema(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestSchemaHandler_GetSchema_StripsOpenAPIMetadata(t *testing.T) {
	// Schema with method/path/response metadata that should be stripped for AJV compatibility
	schemaWithMeta := []byte(`{"$schema":"http://json-schema.org/draft-07/schema#","title":"Test","method":"POST","path":"/api/v1/test","type":"object","properties":{"name":{"type":"string"}},"response":{"type":"object"}}`)
	schemas := map[string][]byte{
		"test-schema": schemaWithMeta,
	}
	mock := &MockProjectServiceForSchema{}
	handler := NewSchemaHandler(mock, schemas)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/infra/schemas/test-schema", http.NoBody)
	req.SetPathValue("name", "test-schema")
	w := httptest.NewRecorder()
	handler.GetSchema(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	// These metadata fields should be stripped
	for _, field := range []string{"method", "path", "response", "parameters"} {
		if _, ok := result[field]; ok {
			t.Errorf("expected %q to be stripped from schema", field)
		}
	}

	// Standard JSON Schema fields should be preserved
	if result["title"] != "Test" {
		t.Errorf("expected title 'Test', got %v", result["title"])
	}
	if result["type"] != "object" {
		t.Errorf("expected type 'object', got %v", result["type"])
	}
	if result["$schema"] == nil {
		t.Error("expected $schema to be preserved")
	}
}

func TestSchemaHandler_GetSchema_EmptyName(t *testing.T) {
	mock := &MockProjectServiceForSchema{}
	handler := NewSchemaHandler(mock, map[string][]byte{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/infra/schemas/", http.NoBody)
	req.SetPathValue("name", "")
	w := httptest.NewRecorder()
	handler.GetSchema(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestSchemaHandler_GetAllSchemas(t *testing.T) {
	schemas := map[string][]byte{
		"list-apps": []byte(`{"$id":"list-apps","title":"List Apps","cli":{"path":"app list"},"method":"GET","path":"/api/v1/deploy/apps","parameters":{"query":{"properties":{"group":{"type":"string"}}}}}`),
		"sync-app":  []byte(`{"$id":"sync-app","title":"Sync App","cli":{"path":"app sync"},"method":"POST","path":"/api/v1/deploy/apps/sync","properties":{"cluster":{"type":"string"}}}`),
	}

	h := NewSchemaHandler(nil, schemas)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/infra/schemas/all", http.NoBody)
	w := httptest.NewRecorder()
	h.GetAllSchemas(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	ct := w.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	// Response should be an envelope with schema_version, groups, schemas
	var envelope struct {
		SchemaVersion string                     `json:"schema_version"`
		Groups        map[string]json.RawMessage `json:"groups"`
		Schemas       map[string]json.RawMessage `json:"schemas"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("failed to parse envelope: %v", err)
	}

	if envelope.SchemaVersion == "" {
		t.Error("schema_version is empty")
	}

	// Should contain both schemas
	if len(envelope.Schemas) != 2 {
		t.Errorf("schema count = %d, want 2", len(envelope.Schemas))
	}

	// Verify CLI metadata is preserved in schemas (not stripped)
	listApps := string(envelope.Schemas["list-apps"])
	if !strings.Contains(listApps, `"method"`) {
		t.Error("list-apps missing method field — raw schema fields must be preserved")
	}
	if !strings.Contains(listApps, `"cli"`) {
		t.Error("list-apps missing cli field — raw schema fields must be preserved")
	}

	// Should NOT have a top-level "data" wrapper
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("failed to parse raw: %v", err)
	}
	if _, hasData := raw["data"]; hasData {
		t.Fatal("response is wrapped in {\"data\":...}")
	}
}

func TestSchemaHandler_GetAllSchemas_IncludesProjectSchema(t *testing.T) {
	schemas := map[string][]byte{
		"list-apps": []byte(`{"$id":"list-apps","title":"List Apps","cli":{"path":"app list"}}`),
	}

	mockProjectSvc := &MockProjectServiceForSchema{
		GetSchemaFunc: func(ctx context.Context) ([]byte, error) {
			return []byte(`{"$id":"project","title":"Project","cli":{"path":"platform config"}}`), nil
		},
	}

	h := NewSchemaHandler(mockProjectSvc, schemas)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/infra/schemas/all", http.NoBody)
	w := httptest.NewRecorder()
	h.GetAllSchemas(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var envelope struct {
		SchemaVersion string                     `json:"schema_version"`
		Groups        map[string]json.RawMessage `json:"groups"`
		Schemas       map[string]json.RawMessage `json:"schemas"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("failed to parse envelope: %v", err)
	}

	// Should contain both the static schema AND the dynamic project schema
	if len(envelope.Schemas) != 2 {
		t.Errorf("schema count = %d, want 2 (1 static + 1 project)", len(envelope.Schemas))
	}
	if _, ok := envelope.Schemas["project"]; !ok {
		t.Error("response missing dynamic 'project' schema from projectService")
	}

	// Should have groups
	if len(envelope.Groups) == 0 {
		t.Error("expected groups in envelope, got none")
	}
	// The "app" group should exist (from the "app list" cli path)
	if _, ok := envelope.Groups["app"]; !ok {
		t.Error("expected 'app' group in envelope")
	}
}
