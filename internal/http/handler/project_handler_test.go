package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// loadUpdateProjectConfigSchema loads the update-project-config schema for tests.
func loadUpdateProjectConfigSchema(t *testing.T) []byte {
	t.Helper()
	schema, err := os.ReadFile("../../../schemas/update-project-config.request.schema.json")
	if err != nil {
		t.Fatalf("Failed to read test schema: %v", err)
	}
	return schema
}

// MockProjectService is a mock implementation for testing.
type MockProjectService struct {
	ListAllFunc                 func(ctx context.Context) ([]domain.Project, error)
	ListByGroupFunc             func(ctx context.Context, group string) ([]domain.Project, error)
	GetByIDFunc                 func(ctx context.Context, id string) (*domain.Project, error)
	GetConfigFunc               func(ctx context.Context, input service.GetProjectConfigInput) (string, string, error)
	UpdateConfigFunc            func(ctx context.Context, input service.UpdateProjectConfigInput) (int, string, error)
	GetSchemaFunc               func(ctx context.Context) ([]byte, error)
	ListProjectPullRequestsFunc func(ctx context.Context, input service.ListProjectPullRequestsInput) (*service.ListProjectPullRequestsOutput, error)
}

func (m *MockProjectService) ListAll(ctx context.Context) ([]domain.Project, error) {
	if m.ListAllFunc != nil {
		return m.ListAllFunc(ctx)
	}
	return nil, errors.New("not implemented")
}

func (m *MockProjectService) ListByGroup(ctx context.Context, group string) ([]domain.Project, error) {
	if m.ListByGroupFunc != nil {
		return m.ListByGroupFunc(ctx, group)
	}
	return nil, errors.New("not implemented")
}

func (m *MockProjectService) GetByID(ctx context.Context, id string) (*domain.Project, error) {
	if m.GetByIDFunc != nil {
		return m.GetByIDFunc(ctx, id)
	}
	return nil, errors.New("not implemented")
}

func (m *MockProjectService) GetConfig(ctx context.Context, input service.GetProjectConfigInput) (filePath, content string, err error) {
	if m.GetConfigFunc != nil {
		return m.GetConfigFunc(ctx, input)
	}
	return "", "", errors.New("not implemented")
}

func (m *MockProjectService) UpdateConfig(ctx context.Context, input service.UpdateProjectConfigInput) (prNumber int, prURL string, err error) {
	if m.UpdateConfigFunc != nil {
		return m.UpdateConfigFunc(ctx, input)
	}
	return 0, "", errors.New("not implemented")
}

func (m *MockProjectService) GetSchema(ctx context.Context) ([]byte, error) {
	if m.GetSchemaFunc != nil {
		return m.GetSchemaFunc(ctx)
	}
	return nil, errors.New("not implemented")
}

func (m *MockProjectService) ListProjectPullRequests(ctx context.Context, input service.ListProjectPullRequestsInput) (*service.ListProjectPullRequestsOutput, error) {
	if m.ListProjectPullRequestsFunc != nil {
		return m.ListProjectPullRequestsFunc(ctx, input)
	}
	return nil, errors.New("not implemented")
}

func (m *MockProjectService) AddCacheListener(_ service.CacheListener) {}

func (m *MockProjectService) GetHeadSHA() string { return "" }

func TestListProjectPullRequests_MissingProjectID(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/pull-requests", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()

	handler.ListProjectPullRequests(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestListProjectPullRequests_Success(t *testing.T) {
	mockService := &MockProjectService{
		ListProjectPullRequestsFunc: func(ctx context.Context, input service.ListProjectPullRequestsInput) (*service.ListProjectPullRequestsOutput, error) {
			return &service.ListProjectPullRequestsOutput{
				PullRequests: []service.PullRequestRef{
					{Number: 123, Title: "Test PR", URL: "https://github.com/org/repo/pull/123"},
				},
				Total: 1,
			}, nil
		},
	}

	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/pull-requests?project_id=ja-testing", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()

	handler.ListProjectPullRequests(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	// Response is wrapped in APIResponse envelope
	var apiResp types.APIResponse
	if err := json.NewDecoder(w.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode API response: %v", err)
	}

	// Re-encode and decode the data field
	dataBytes, err := json.Marshal(apiResp.Data)
	if err != nil {
		t.Fatalf("failed to marshal data field: %v", err)
	}

	var response types.ListProjectPullRequestsResponse
	if err := json.Unmarshal(dataBytes, &response); err != nil {
		t.Fatalf("failed to decode response data: %v", err)
	}

	if response.Total != 1 {
		t.Errorf("expected total 1, got %d", response.Total)
	}

	if len(response.PullRequests) != 1 {
		t.Errorf("expected 1 pull request, got %d", len(response.PullRequests))
	}

	if response.PullRequests[0].Number != 123 {
		t.Errorf("expected PR number 123, got %d", response.PullRequests[0].Number)
	}
}

func TestListProjectPullRequests_ServiceError(t *testing.T) {
	mockService := &MockProjectService{
		ListProjectPullRequestsFunc: func(ctx context.Context, input service.ListProjectPullRequestsInput) (*service.ListProjectPullRequestsOutput, error) {
			return nil, errors.New("github api error")
		},
	}

	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/pull-requests?project_id=ja-testing", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()

	handler.ListProjectPullRequests(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", w.Code)
	}
}

func TestListProjects_Success(t *testing.T) {
	mockService := &MockProjectService{
		ListAllFunc: func(ctx context.Context) ([]domain.Project, error) {
			return []domain.Project{
				{ID: "ja", Name: "Ja", Group: "ja"},
				{ID: "alpha", Name: "Alpha", Group: "alpha"},
			}, nil
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.ListProjects(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestListProjects_ByGroup(t *testing.T) {
	mockService := &MockProjectService{
		ListByGroupFunc: func(ctx context.Context, group string) ([]domain.Project, error) {
			if group != "ja" {
				t.Errorf("expected group 'ja', got %q", group)
			}
			return []domain.Project{{ID: "ja", Name: "Ja", Group: "ja"}}, nil
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects?group=ja", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.ListProjects(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestListProjects_Error(t *testing.T) {
	mockService := &MockProjectService{
		ListAllFunc: func(ctx context.Context) ([]domain.Project, error) {
			return nil, errors.New("cache error")
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.ListProjects(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestListProjects_ByGroupError(t *testing.T) {
	mockService := &MockProjectService{
		ListByGroupFunc: func(ctx context.Context, group string) ([]domain.Project, error) {
			return nil, errors.New("cache error")
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects?group=ja", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.ListProjects(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestListProjects_NilProjectsReturnsEmptyArray(t *testing.T) {
	mockService := &MockProjectService{
		ListAllFunc: func(ctx context.Context) ([]domain.Project, error) {
			return nil, nil
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.ListProjects(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestGetProject_Success(t *testing.T) {
	mockService := &MockProjectService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.Project, error) {
			return &domain.Project{ID: "ja", Name: "Ja", Group: "ja"}, nil
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/ja", http.NoBody)
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.GetProject(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestGetProject_NotFound(t *testing.T) {
	mockService := &MockProjectService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.Project, error) {
			return nil, fmt.Errorf("project xyz: %w", domainTypes.ErrNotFound)
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/xyz", http.NoBody)
	req.SetPathValue("id", "xyz")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.GetProject(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestGetProject_EmptyID(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/", http.NoBody)
	req.SetPathValue("id", "")
	w := httptest.NewRecorder()
	handler.GetProject(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGetProject_InternalError(t *testing.T) {
	mockService := &MockProjectService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.Project, error) {
			return nil, errors.New("unexpected error")
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/ja", http.NoBody)
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.GetProject(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

// decodeProjectData decodes the APIResponse envelope from a recorder and
// returns the wrapped data object as a generic map.
func decodeProjectData(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var apiResp types.APIResponse
	if err := json.NewDecoder(w.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode API response: %v", err)
	}
	dataBytes, err := json.Marshal(apiResp.Data)
	if err != nil {
		t.Fatalf("failed to marshal data field: %v", err)
	}
	var data map[string]interface{}
	if err := json.Unmarshal(dataBytes, &data); err != nil {
		t.Fatalf("failed to decode data field: %v", err)
	}
	return data
}

func TestGetProject_RawIncludesContent(t *testing.T) {
	mockService := &MockProjectService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.Project, error) {
			return &domain.Project{ID: "ja", Name: "ja", Group: "ja", FilePath: "config/project_ja.yaml"}, nil
		},
		GetConfigFunc: func(ctx context.Context, input service.GetProjectConfigInput) (string, string, error) {
			return "config/project_ja.yaml", "name: ja\nreplicas: 3\n", nil
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/ja?raw=true", http.NoBody)
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.GetProject(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body: %s", w.Code, w.Body.String())
	}

	data := decodeProjectData(t, w)
	content, ok := data["content"].(string)
	if !ok {
		t.Fatalf("expected content field in response, got: %s", w.Body.String())
	}
	if content != "name: ja\nreplicas: 3\n" {
		t.Errorf("expected raw config content, got: %q", content)
	}
}

func TestGetProject_NoRawOmitsContent(t *testing.T) {
	mockService := &MockProjectService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.Project, error) {
			return &domain.Project{ID: "ja", Name: "ja", Group: "ja", FilePath: "config/project_ja.yaml"}, nil
		},
		GetConfigFunc: func(ctx context.Context, input service.GetProjectConfigInput) (string, string, error) {
			return "config/project_ja.yaml", "name: ja\n", nil
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/ja", http.NoBody)
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.GetProject(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	data := decodeProjectData(t, w)
	if _, present := data["content"]; present {
		t.Errorf("expected content field to be omitted without raw=true, got: %s", w.Body.String())
	}
}

func TestGetProjectConfig_Success(t *testing.T) {
	mockService := &MockProjectService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.Project, error) {
			return &domain.Project{ID: "ja", Name: "ja", Group: "ja", FilePath: "config/project_ja.yaml"}, nil
		},
		GetConfigFunc: func(ctx context.Context, input service.GetProjectConfigInput) (string, string, error) {
			return "config/project_ja.yaml", "name: ja\n", nil
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/ja/config", http.NoBody)
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.GetProjectConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestGetProjectConfig_NotFound(t *testing.T) {
	mockService := &MockProjectService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.Project, error) {
			return nil, fmt.Errorf("project xyz: %w", domainTypes.ErrNotFound)
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/xyz/config", http.NoBody)
	req.SetPathValue("id", "xyz")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.GetProjectConfig(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestGetProjectConfig_EmptyID(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects//config", http.NoBody)
	req.SetPathValue("id", "")
	w := httptest.NewRecorder()
	handler.GetProjectConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGetProjectConfig_InternalError(t *testing.T) {
	mockService := &MockProjectService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.Project, error) {
			return nil, errors.New("unexpected error")
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/ja/config", http.NoBody)
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.GetProjectConfig(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestUpdateProjectConfig_Success(t *testing.T) {
	mockService := &MockProjectService{
		UpdateConfigFunc: func(ctx context.Context, input service.UpdateProjectConfigInput) (int, string, error) {
			return 42, "https://github.com/org/repo/pull/42", nil
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	body := `{"file_path":"config/project_ja.yaml","content":"name: ja\n","title":"Update config"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/ja/config", bytes.NewBufferString(body))
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body: %s", w.Code, w.Body.String())
	}
}

func TestUpdateProjectConfig_EmptyID(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	body := `{"file_path":"f","content":"c","title":"t"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects//config", bytes.NewBufferString(body))
	req.SetPathValue("id", "")
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestUpdateProjectConfig_InvalidJSON(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/ja/config", bytes.NewBufferString("{bad json"))
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestUpdateProjectConfig_MissingFilePath(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	body := `{"content":"c","title":"t"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/ja/config", bytes.NewBufferString(body))
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "file_path") && !strings.Contains(w.Body.String(), "content") {
		t.Errorf("expected error about file_path or content, got: %s", w.Body.String())
	}
}

func TestUpdateProjectConfig_MissingTitle(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	body := `{"file_path":"f","content":"c"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/ja/config", bytes.NewBufferString(body))
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "title") {
		t.Errorf("expected error about title, got: %s", w.Body.String())
	}
}

func TestUpdateProjectConfig_NotFound(t *testing.T) {
	mockService := &MockProjectService{
		UpdateConfigFunc: func(ctx context.Context, input service.UpdateProjectConfigInput) (int, string, error) {
			return 0, "", fmt.Errorf("project xyz: %w", domainTypes.ErrNotFound)
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	body := `{"file_path":"f","content":"c","title":"t"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/xyz/config", bytes.NewBufferString(body))
	req.SetPathValue("id", "xyz")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestUpdateProjectConfig_ValidationFailed(t *testing.T) {
	mockService := &MockProjectService{
		UpdateConfigFunc: func(ctx context.Context, input service.UpdateProjectConfigInput) (int, string, error) {
			return 0, "", errors.New("schema validation failed: bad content")
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	body := `{"file_path":"f","content":"c","title":"t"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/ja/config", bytes.NewBufferString(body))
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestUpdateProjectConfig_InternalError(t *testing.T) {
	mockService := &MockProjectService{
		UpdateConfigFunc: func(ctx context.Context, input service.UpdateProjectConfigInput) (int, string, error) {
			return 0, "", errors.New("github api error")
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	body := `{"file_path":"f","content":"c","title":"t"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/ja/config", bytes.NewBufferString(body))
	req.SetPathValue("id", "ja")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestUpdateProjectConfig_Unauthorized_NoUser(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	body := `{"file_path":"f","content":"c","title":"t"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/ja/config", bytes.NewBufferString(body))
	req.SetPathValue("id", "ja")
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestUpdateProjectConfig_Forbidden_WrongGroup(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanWriteFunc: func(user *middleware.User, group string) bool {
			return false
		},
	}
	handler := NewProjectHandler(nil, mockAuthz, loadUpdateProjectConfigSchema(t))

	body := `{"file_path":"f","content":"c","title":"t"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/alpha-lima/config", bytes.NewBufferString(body))
	req.SetPathValue("id", "alpha-lima")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestUpdateProjectConfig_Forbidden_Intern(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanWriteFunc: func(user *middleware.User, group string) bool {
			return false
		},
	}
	handler := NewProjectHandler(nil, mockAuthz, loadUpdateProjectConfigSchema(t))

	body := `{"file_path":"f","content":"c","title":"t"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/ja-testing/config", bytes.NewBufferString(body))
	req.SetPathValue("id", "ja-testing")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "intern@example.com", Groups: []string{"role_ja_intern"}})
	w := httptest.NewRecorder()
	handler.UpdateProjectConfig(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestListProjects_Unauthorized_NoUser(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody)
	w := httptest.NewRecorder()
	handler.ListProjects(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestGetProject_Unauthorized_NoUser(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/ja", http.NoBody)
	req.SetPathValue("id", "ja")
	w := httptest.NewRecorder()
	handler.GetProject(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestGetProjectConfig_Unauthorized_NoUser(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/ja/config", http.NoBody)
	req.SetPathValue("id", "ja")
	w := httptest.NewRecorder()
	handler.GetProjectConfig(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestListProjectPullRequests_Unauthorized_NoUser(t *testing.T) {
	handler := NewProjectHandler(nil, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/pull-requests?project_id=ja-testing", http.NoBody)
	w := httptest.NewRecorder()
	handler.ListProjectPullRequests(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestGetProject_Forbidden_WrongGroup(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadProjectFunc: func(user *middleware.User, projectID string) bool {
			return false
		},
	}
	handler := NewProjectHandler(nil, mockAuthz, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/alpha-lima", http.NoBody)
	req.SetPathValue("id", "alpha-lima")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.GetProject(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestListProjectPullRequests_Forbidden_WrongGroup(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadProjectFunc: func(user *middleware.User, projectID string) bool {
			return false
		},
	}
	handler := NewProjectHandler(nil, mockAuthz, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/pull-requests?project_id=alpha-lima", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.ListProjectPullRequests(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestListProjects_FiltersProjectsByGroup(t *testing.T) {
	mockService := &MockProjectService{
		ListAllFunc: func(ctx context.Context) ([]domain.Project, error) {
			return []domain.Project{
				{ID: "ja-testing", Name: "Ja Testing", Group: "ja"},
				{ID: "alpha-prod", Name: "Alpha Prod", Group: "alpha"},
				{ID: "ja-prod", Name: "Ja Prod", Group: "ja"},
			}, nil
		},
	}
	mockAuthz := &MockAuthorizationService{
		CanReadProjectFunc: func(user *middleware.User, projectID string) bool {
			return strings.HasPrefix(projectID, "ja")
		},
	}
	handler := NewProjectHandler(mockService, mockAuthz, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody)
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "dev@example.com", Groups: []string{"role_ja_devops"}})
	w := httptest.NewRecorder()
	handler.ListProjects(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var apiResp struct {
		Data struct {
			Projects []domain.Project `json:"projects"`
			Total    int              `json:"total"`
		} `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if apiResp.Data.Total != 2 {
		t.Errorf("expected total 2, got %d", apiResp.Data.Total)
	}
	for _, p := range apiResp.Data.Projects {
		if p.Group != "ja" {
			t.Errorf("expected all projects to have group 'ja', got %q", p.Group)
		}
	}
}

// The service interface permits (nil, nil). Before the guard the handler dereferenced it
// and panicked, turning a missing project into a dead worker instead of a 404.
func TestGetProject_NilProjectWithNilErrorIs404(t *testing.T) {
	mockService := &MockProjectService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.Project, error) {
			return nil, nil //nolint:nilnil // exercising exactly the contract the guard defends
		},
	}
	handler := NewProjectHandler(mockService, &MockAuthorizationService{}, loadUpdateProjectConfigSchema(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/ghost", http.NoBody)
	req.SetPathValue("id", "ghost")
	req = addUserToContext(req, &middleware.User{Subject: "user1", Email: "admin@test.com", Groups: []string{"read"}})
	w := httptest.NewRecorder()
	handler.GetProject(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for a nil project with no error, got %d", w.Code)
	}
}
