package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// mockDiagnosticsForFind implements DiagnosticsServiceInterface for find handler tests.
type mockDiagnosticsForFind struct {
	PodsFunc       func(ctx context.Context, input service.PodListInput) (*service.PodListOutput, error)
	SearchPodsFunc func(ctx context.Context, query string, provider, cluster string) ([]service.PodSearchResult, []service.PodSearchError, error)
}

func (m *mockDiagnosticsForFind) Pods(ctx context.Context, input service.PodListInput) (*service.PodListOutput, error) {
	if m.PodsFunc != nil {
		return m.PodsFunc(ctx, input)
	}
	return &service.PodListOutput{Pods: []service.PodInfo{}, Total: 0}, nil
}

func (m *mockDiagnosticsForFind) SearchPods(ctx context.Context, query, provider, cluster string) ([]service.PodSearchResult, []service.PodSearchError, error) {
	if m.SearchPodsFunc != nil {
		return m.SearchPodsFunc(ctx, query, provider, cluster)
	}
	return nil, nil, nil
}

func (m *mockDiagnosticsForFind) Logs(_ context.Context, _ service.LogsInput) (*service.LogsOutput, error) {
	return nil, nil
}

func (m *mockDiagnosticsForFind) Events(_ context.Context, _ service.EventsInput) (*service.EventsOutput, error) {
	return nil, nil
}

func (m *mockDiagnosticsForFind) Describe(_ context.Context, _ service.DescribeInput) (*service.DescribeOutput, error) {
	return nil, nil
}

var adminUser = &middleware.User{
	Email:  "admin@test.com",
	Groups: []string{"role_ja_platform_devops"},
}

func TestAppFindHandler_Unauthenticated(t *testing.T) {
	h := NewAppFindHandler(&MockDeploymentService{}, &mockDiagnosticsForFind{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=nginx", http.NoBody)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
}

func TestAppFindHandler_MissingQuery(t *testing.T) {
	h := NewAppFindHandler(&MockDeploymentService{}, &mockDiagnosticsForFind{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestAppFindHandler_QueryTooShort(t *testing.T) {
	h := NewAppFindHandler(&MockDeploymentService{}, &mockDiagnosticsForFind{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=a", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestAppFindHandler_AppNameMatch(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "nginx-ingress", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "ja-platform", Group: "ja"},
					{Name: "cert-manager", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "ja-platform", Group: "ja"},
				},
				Total: 2,
			}, nil
		},
	}

	h := NewAppFindHandler(mockDeploy, &mockDiagnosticsForFind{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=nginx", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var resp struct {
		Data struct {
			Query        string `json:"query"`
			Total        int    `json:"total"`
			AppsSearched int    `json:"apps_searched"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Total != 1 {
		t.Errorf("total = %d, want 1", resp.Data.Total)
	}
	if resp.Data.AppsSearched != 2 {
		t.Errorf("apps_searched = %d, want 2", resp.Data.AppsSearched)
	}
}

func TestAppFindHandler_PodSearch(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "api-gateway", Cluster: "apps-prod-1", Provider: "ovh", ProjectID: "alpha-lima", Group: "alpha"},
				},
				Total: 1,
			}, nil
		},
	}
	mockDiag := &mockDiagnosticsForFind{
		SearchPodsFunc: func(_ context.Context, query string, provider, cluster string) ([]service.PodSearchResult, []service.PodSearchError, error) {
			return []service.PodSearchResult{
				{PodInfo: service.PodInfo{Name: "nginx-proxy-7c5b8f-xk2mn", Namespace: "alpha-lima", Status: "Running", Node: "worker-3"}, Context: "ovh-apps-prod-1"},
			}, nil, nil
		},
	}

	h := NewAppFindHandler(mockDeploy, mockDiag, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=nginx", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var resp struct {
		Data struct {
			Total int `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Total != 1 {
		t.Errorf("total = %d, want 1 (only nginx pod)", resp.Data.Total)
	}
}

func TestAppFindHandler_PodOnlyFlag(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "nginx-ingress", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "ja-platform", Group: "ja"},
				},
				Total: 1,
			}, nil
		},
	}
	mockDiag := &mockDiagnosticsForFind{
		SearchPodsFunc: func(_ context.Context, query string, provider, cluster string) ([]service.PodSearchResult, []service.PodSearchError, error) {
			return nil, nil, nil
		},
	}

	h := NewAppFindHandler(mockDeploy, mockDiag, &MockAuthorizationService{})
	// With --pod flag, should skip app name matching even though "nginx" matches app name
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=nginx&pod=true", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var resp struct {
		Data struct {
			Total int `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// --pod flag means no app matches, and SearchPods returned nothing
	if resp.Data.Total != 0 {
		t.Errorf("total = %d, want 0 (pod-only mode, no pod matches)", resp.Data.Total)
	}
}

func TestAppFindHandler_ListAppsError(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return nil, errors.New("argocd unavailable")
		},
	}

	h := NewAppFindHandler(mockDeploy, &mockDiagnosticsForFind{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=nginx", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", w.Code)
	}
}

func TestAppFindHandler_FiltersAppliedInMemory(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, input service.ListAppsInput) (*service.ListAppsOutput, error) {
			// ListApps is called unfiltered — verify no filters are passed
			if input.Provider != "" || input.Cluster != "" || input.ProjectID != "" {
				t.Errorf("ListApps should be called unfiltered, got provider=%q cluster=%q project=%q",
					input.Provider, input.Cluster, input.ProjectID)
			}
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "nginx-ingress", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "ja-platform", Group: "ja"},
					{Name: "nginx-proxy", Cluster: "apps-prod-1", Provider: "aws", ProjectID: "alpha-lima", Group: "alpha"},
				},
				Total: 2,
			}, nil
		},
	}

	h := NewAppFindHandler(mockDeploy, &mockDiagnosticsForFind{}, &MockAuthorizationService{})
	// Filter to ovh provider only — should exclude the aws app
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=nginx&provider=ovh", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var resp struct {
		Data struct {
			Total        int `json:"total"`
			AppsSearched int `json:"apps_searched"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// Only the ovh app should match
	if resp.Data.Total != 1 {
		t.Errorf("total = %d, want 1 (only ovh app)", resp.Data.Total)
	}
	if resp.Data.AppsSearched != 1 {
		t.Errorf("apps_searched = %d, want 1 (filtered to ovh)", resp.Data.AppsSearched)
	}
}

func TestAppFindHandler_NilDiagnostics(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "nginx-ingress", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "ja-platform", Group: "ja"},
				},
				Total: 1,
			}, nil
		},
	}

	h := NewAppFindHandler(mockDeploy, nil, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=nginx", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestAppFindHandler_NoResults(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "cert-manager", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "ja-platform", Group: "ja"},
				},
				Total: 1,
			}, nil
		},
	}

	h := NewAppFindHandler(mockDeploy, &mockDiagnosticsForFind{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=nonexistent", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var resp struct {
		Data struct {
			Total int `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Total != 0 {
		t.Errorf("total = %d, want 0", resp.Data.Total)
	}
}

func TestAppFindHandler_ProjectIDMatch(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "api", Cluster: "tools-prod-1", Provider: "aws", ProjectID: "ja-hosting-services", Group: "ja"},
					{Name: "cert-manager", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "ja-platform", Group: "ja"},
				},
				Total: 2,
			}, nil
		},
	}
	h := NewAppFindHandler(mockDeploy, &mockDiagnosticsForFind{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=ja-hosting", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var resp struct {
		Data struct {
			Total   int          `json:"total"`
			Results []findResult `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Total != 1 {
		t.Errorf("total = %d, want 1 (project ID match)", resp.Data.Total)
	}
	if len(resp.Data.Results) > 0 && resp.Data.Results[0].AppName != "api" {
		t.Errorf("app_name = %q, want %q", resp.Data.Results[0].AppName, "api")
	}
}

func TestAppFindHandler_RBACFiltersResults(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "nginx-ja", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "ja-platform", Group: "ja"},
					{Name: "nginx-alpha", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "alpha-lima", Group: "alpha"},
				},
				Total: 2,
			}, nil
		},
	}

	// Only allow reads for alpha-lima project
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, projectID string, cluster string) bool {
			return projectID == "alpha-lima"
		},
	}

	h := NewAppFindHandler(mockDeploy, &mockDiagnosticsForFind{}, mockAuthz)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=nginx", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var resp struct {
		Data struct {
			Total int `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// Only alpha app should pass RBAC
	if resp.Data.Total != 1 {
		t.Errorf("total = %d, want 1 (only alpha app passes RBAC)", resp.Data.Total)
	}
}

func TestParseContext(t *testing.T) {
	tests := []struct {
		input        string
		wantProvider string
		wantCluster  string
	}{
		{"ovh-apps-dev-1", "ovh", "apps-dev-1"},
		{"aws-apps-prod-1", "aws", "apps-prod-1"},
		{"standalone", "standalone", ""},
	}
	for _, tt := range tests {
		provider, cluster := parseContext(tt.input)
		if provider != tt.wantProvider {
			t.Errorf("parseContext(%q) provider = %q, want %q", tt.input, provider, tt.wantProvider)
		}
		if cluster != tt.wantCluster {
			t.Errorf("parseContext(%q) cluster = %q, want %q", tt.input, cluster, tt.wantCluster)
		}
	}
}

// TestAppFindHandler_SkipsPodScanWhenAppMatches verifies the fast path: when an
// app matches by name, the expensive cross-cluster pod scan is not run.
func TestAppFindHandler_SkipsPodScanWhenAppMatches(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "mike-api", Cluster: "apps-prod-1", Provider: "aws", ProjectID: "alpha-lima", Group: "alpha"},
				},
				Total: 1,
			}, nil
		},
	}
	podScanCalled := false
	mockDiag := &mockDiagnosticsForFind{
		SearchPodsFunc: func(_ context.Context, _ string, _, _ string) ([]service.PodSearchResult, []service.PodSearchError, error) {
			podScanCalled = true
			return nil, nil, nil
		},
	}
	h := NewAppFindHandler(mockDeploy, mockDiag, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=mike", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if podScanCalled {
		t.Error("SearchPods was called even though an app matched by name; the pod scan should be skipped on the fast path")
	}
}

// TestAppFindHandler_PodTrueForcesScan verifies pod=true runs the pod scan even
// when the query would otherwise match an app name.
func TestAppFindHandler_PodTrueForcesScan(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "mike-api", Cluster: "apps-prod-1", Provider: "aws", ProjectID: "alpha-lima", Group: "alpha"},
				},
				Total: 1,
			}, nil
		},
	}
	podScanCalled := false
	mockDiag := &mockDiagnosticsForFind{
		SearchPodsFunc: func(_ context.Context, _ string, _, _ string) ([]service.PodSearchResult, []service.PodSearchError, error) {
			podScanCalled = true
			return nil, nil, nil
		},
	}
	h := NewAppFindHandler(mockDeploy, mockDiag, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=mike&pod=true", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if !podScanCalled {
		t.Error("SearchPods was not called despite pod=true")
	}
}

// TestAppFindHandler_PerClusterErrorsSurfaced verifies per-cluster pod-search
// failures are returned in the response Errors field (partial results), with
// the context parsed back into provider/cluster.
func TestAppFindHandler_PerClusterErrorsSurfaced(t *testing.T) {
	mockDeploy := &MockDeploymentService{
		ListAppsFunc: func(_ context.Context, _ service.ListAppsInput) (*service.ListAppsOutput, error) {
			// No app matches "mike" → pod scan runs as fallback.
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "cert-manager", Cluster: "apps-dev-1", Provider: "ovh", ProjectID: "ja-platform", Group: "ja"},
				},
				Total: 1,
			}, nil
		},
	}
	mockDiag := &mockDiagnosticsForFind{
		SearchPodsFunc: func(_ context.Context, _ string, _, _ string) ([]service.PodSearchResult, []service.PodSearchError, error) {
			return nil, []service.PodSearchError{{Context: "ovh-apps-prod-1", Message: "context deadline exceeded"}}, nil
		},
	}
	h := NewAppFindHandler(mockDeploy, mockDiag, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/find?query=mike", http.NoBody)
	req = addUserToContext(req, adminUser)
	w := httptest.NewRecorder()
	h.Find(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var resp struct {
		Data struct {
			Errors []findError `json:"errors"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Data.Errors) != 1 {
		t.Fatalf("errors = %d, want 1 (per-cluster failure surfaced)", len(resp.Data.Errors))
	}
	if resp.Data.Errors[0].Provider != "ovh" || resp.Data.Errors[0].Cluster != "apps-prod-1" {
		t.Errorf("error provider/cluster = %q/%q, want ovh/apps-prod-1",
			resp.Data.Errors[0].Provider, resp.Data.Errors[0].Cluster)
	}
}
