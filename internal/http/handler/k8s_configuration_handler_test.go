package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// mockK8sConfigurationService is a mock implementation of K8sConfigurationServiceInterface.
type mockK8sConfigurationService struct {
	configurations []domain.K8sConfiguration
}

func (m *mockK8sConfigurationService) ListAll(ctx context.Context) ([]domain.K8sConfiguration, error) {
	return m.configurations, nil
}

func (m *mockK8sConfigurationService) ListAllStale(ctx context.Context) ([]domain.K8sConfiguration, error) {
	return m.ListAll(ctx)
}

func (m *mockK8sConfigurationService) ListByGroup(ctx context.Context, group string) ([]domain.K8sConfiguration, error) {
	var filtered []domain.K8sConfiguration
	for _, c := range m.configurations {
		if c.Group == group {
			filtered = append(filtered, c)
		}
	}
	return filtered, nil
}

func (m *mockK8sConfigurationService) GetByID(ctx context.Context, id string) (*domain.K8sConfiguration, error) {
	for _, c := range m.configurations {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, fmt.Errorf("K8s configuration %s: %w", id, domainTypes.ErrNotFound)
}

func (m *mockK8sConfigurationService) GetByName(ctx context.Context, name string) (*domain.K8sConfiguration, error) {
	for _, c := range m.configurations {
		if c.Name == name {
			return &c, nil
		}
	}
	return nil, fmt.Errorf("K8s configuration %s: %w", name, domainTypes.ErrNotFound)
}

func (m *mockK8sConfigurationService) GetApp(ctx context.Context, configurationID, appName string) (*domain.K8sApp, error) {
	configuration, err := m.GetByID(ctx, configurationID)
	if err != nil {
		return nil, err
	}

	for _, app := range configuration.Apps {
		if app.Name == appName {
			return &app, nil
		}
	}

	return nil, fmt.Errorf("app %s in K8s configuration %s: %w", appName, configurationID, domainTypes.ErrNotFound)
}

var k8sConfigTestUser = &middleware.User{
	Subject: "user1",
	Email:   "admin@test.com",
	Groups:  []string{"role_ja_platform_devops"},
}

func TestNewK8sConfigurationHandler(t *testing.T) {
	mock := &mockK8sConfigurationService{}
	handler := NewK8sConfigurationHandler(mock, &MockAuthorizationService{})
	if handler == nil {
		t.Fatal("NewK8sConfigurationHandler returned nil")
	}
}

func TestK8sConfigurationHandler_ListK8sConfigurations(t *testing.T) {
	mock := &mockK8sConfigurationService{
		configurations: []domain.K8sConfiguration{
			{
				ID:    "ja-testing",
				Name:  "testing",
				Group: "ja",
				Apps: []domain.K8sApp{
					{Name: "echo", Cluster: "apps-dev-1", Provider: "aws"},
				},
			},
			{
				ID:    "platform-prod",
				Name:  "prod",
				Group: "platform",
				Apps: []domain.K8sApp{
					{Name: "api", Cluster: "apps-prod-1", Provider: "gcp"},
				},
			},
		},
	}

	handler := NewK8sConfigurationHandler(mock, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations", http.NoBody)
	req = addUserToContext(req, k8sConfigTestUser)
	rec := httptest.NewRecorder()

	handler.ListK8sConfigurations(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var apiResponse types.APIResponse
	if err := json.NewDecoder(rec.Body).Decode(&apiResponse); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	// Re-encode and decode the data field
	dataBytes, _ := json.Marshal(apiResponse.Data)
	var response ListK8sConfigurationsResponse
	if err := json.Unmarshal(dataBytes, &response); err != nil {
		t.Fatalf("Failed to decode data field: %v", err)
	}

	if response.Total != 2 {
		t.Errorf("Expected total 2, got %d", response.Total)
	}
	if len(response.Configurations) != 2 {
		t.Errorf("Expected 2 K8s configurations, got %d", len(response.Configurations))
	}
}

func TestK8sConfigurationHandler_ListK8sConfigurations_Unauthenticated(t *testing.T) {
	handler := NewK8sConfigurationHandler(&mockK8sConfigurationService{}, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations", http.NoBody)
	// No user context
	rec := httptest.NewRecorder()

	handler.ListK8sConfigurations(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestK8sConfigurationHandler_ListK8sConfigurations_FiltersInaccessibleGroups(t *testing.T) {
	mock := &mockK8sConfigurationService{
		configurations: []domain.K8sConfiguration{
			{ID: "ja-testing", Name: "testing", Group: "ja"},
			{ID: "alpha-prod", Name: "prod", Group: "alpha"},
		},
	}

	// Only allow reading ja-* configurations
	mockAuthz := &MockAuthorizationService{
		CanReadProjectFunc: func(user *middleware.User, projectID string) bool {
			return projectID == "ja-testing"
		},
	}

	handler := NewK8sConfigurationHandler(mock, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations", http.NoBody)
	req = addUserToContext(req, k8sConfigTestUser)
	rec := httptest.NewRecorder()

	handler.ListK8sConfigurations(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var apiResponse types.APIResponse
	if err := json.NewDecoder(rec.Body).Decode(&apiResponse); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	dataBytes, _ := json.Marshal(apiResponse.Data)
	var response ListK8sConfigurationsResponse
	if err := json.Unmarshal(dataBytes, &response); err != nil {
		t.Fatalf("Failed to decode data field: %v", err)
	}

	if response.Total != 1 {
		t.Errorf("Expected total 1 (only ja), got %d", response.Total)
	}
	if len(response.Configurations) != 1 {
		t.Errorf("Expected 1 configuration, got %d", len(response.Configurations))
	}
	if response.Configurations[0].Group != "ja" {
		t.Errorf("Expected group 'ja', got %s", response.Configurations[0].Group)
	}
}

func TestK8sConfigurationHandler_ListK8sConfigurations_FilterByGroup(t *testing.T) {
	mock := &mockK8sConfigurationService{
		configurations: []domain.K8sConfiguration{
			{ID: "ja-testing", Name: "testing", Group: "ja"},
			{ID: "ja-staging", Name: "staging", Group: "ja"},
			{ID: "platform-prod", Name: "prod", Group: "platform"},
		},
	}

	handler := NewK8sConfigurationHandler(mock, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations?group=ja", http.NoBody)
	req = addUserToContext(req, k8sConfigTestUser)
	rec := httptest.NewRecorder()

	handler.ListK8sConfigurations(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var apiResponse types.APIResponse
	if err := json.NewDecoder(rec.Body).Decode(&apiResponse); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	// Re-encode and decode the data field
	dataBytes, _ := json.Marshal(apiResponse.Data)
	var response ListK8sConfigurationsResponse
	if err := json.Unmarshal(dataBytes, &response); err != nil {
		t.Fatalf("Failed to decode data field: %v", err)
	}

	if response.Total != 2 {
		t.Errorf("Expected total 2 for ja group, got %d", response.Total)
	}

	for _, c := range response.Configurations {
		if c.Group != "ja" {
			t.Errorf("Expected all K8s configurations to be in 'ja' group, got %s", c.Group)
		}
	}
}

func TestK8sConfigurationHandler_GetK8sConfiguration(t *testing.T) {
	mock := &mockK8sConfigurationService{
		configurations: []domain.K8sConfiguration{
			{
				ID:    "ja-testing",
				Name:  "testing",
				Group: "ja",
				Apps: []domain.K8sApp{
					{Name: "echo", Cluster: "apps-dev-1", Provider: "aws"},
				},
			},
		},
	}

	handler := NewK8sConfigurationHandler(mock, &MockAuthorizationService{})

	// Create a new mux and register routes to properly handle path parameters
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Test with new ID-based path format
	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations/ja-testing", http.NoBody)
	req = addUserToContext(req, k8sConfigTestUser)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var apiResponse types.APIResponse
	if err := json.NewDecoder(rec.Body).Decode(&apiResponse); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	// Re-encode and decode the data field
	dataBytes, _ := json.Marshal(apiResponse.Data)
	var configuration domain.K8sConfiguration
	if err := json.Unmarshal(dataBytes, &configuration); err != nil {
		t.Fatalf("Failed to decode data field: %v", err)
	}

	if configuration.ID != "ja-testing" {
		t.Errorf("Expected K8s configuration ID 'ja-testing', got %s", configuration.ID)
	}
	if configuration.Name != "testing" {
		t.Errorf("Expected K8s configuration name 'testing', got %s", configuration.Name)
	}
	if configuration.Group != "ja" {
		t.Errorf("Expected group 'ja', got %s", configuration.Group)
	}
	if len(configuration.Apps) != 1 {
		t.Errorf("Expected 1 app, got %d", len(configuration.Apps))
	}
}

func TestK8sConfigurationHandler_GetK8sConfiguration_Unauthenticated(t *testing.T) {
	handler := NewK8sConfigurationHandler(&mockK8sConfigurationService{}, &MockAuthorizationService{})

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations/ja-testing", http.NoBody)
	// No user context
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestK8sConfigurationHandler_GetK8sConfiguration_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadProjectFunc: func(user *middleware.User, projectID string) bool {
			return false
		},
	}

	handler := NewK8sConfigurationHandler(&mockK8sConfigurationService{}, mockAuthz)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations/alpha-prod", http.NoBody)
	req = addUserToContext(req, k8sConfigTestUser)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("Expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
}

func TestK8sConfigurationHandler_GetK8sConfiguration_NotFound(t *testing.T) {
	mock := &mockK8sConfigurationService{
		configurations: []domain.K8sConfiguration{},
	}

	handler := NewK8sConfigurationHandler(mock, &MockAuthorizationService{})

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations/nonexistent-configuration", http.NoBody)
	req = addUserToContext(req, k8sConfigTestUser)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("Expected status %d, got %d", http.StatusNotFound, rec.Code)
	}

	var response types.ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if response.Error != "not_found" {
		t.Errorf("Expected error 'not_found', got %s", response.Error)
	}
}

func TestK8sConfigurationHandler_RegisterRoutes(t *testing.T) {
	mock := &mockK8sConfigurationService{
		configurations: []domain.K8sConfiguration{
			{ID: "test-configuration", Name: "configuration", Group: "test"},
		},
	}

	handler := NewK8sConfigurationHandler(mock, &MockAuthorizationService{})

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Test list endpoint
	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations", http.NoBody)
	req = addUserToContext(req, k8sConfigTestUser)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("GET /api/v1/k8s/configurations: expected status %d, got %d", http.StatusOK, rec.Code)
	}

	// Test get by ID endpoint (new format)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/k8s/configurations/test-configuration", http.NoBody)
	req = addUserToContext(req, k8sConfigTestUser)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("GET /api/v1/k8s/configurations/test-configuration: expected status %d, got %d", http.StatusOK, rec.Code)
	}
}
