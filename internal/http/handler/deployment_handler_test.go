package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// MockDeploymentService mocks DeploymentServiceInterface.
type MockDeploymentService struct {
	ListAppsFunc       func(ctx context.Context, input service.ListAppsInput) (*service.ListAppsOutput, error)
	GetAppDetailFunc   func(ctx context.Context, input service.GetAppDetailInput) (*service.GetAppDetailOutput, error)
	CreateAppFunc      func(ctx context.Context, input service.CreateAppInput) (*service.CreateAppOutput, error)
	UpdateAppFunc      func(ctx context.Context, input service.UpdateAppInput) (*service.UpdateAppOutput, error)
	SyncAppFunc        func(ctx context.Context, input service.SyncAppInput) (*service.SyncAppOutput, error)
	ReleaseListFunc    func(ctx context.Context, input service.ReleaseListInput) (*service.ReleaseListOutput, error)
	ReleaseGetFunc     func(ctx context.Context, input service.ReleaseGetInput) (*service.ReleaseGetOutput, error)
	InspectFunc        func(ctx context.Context, input service.InspectInput) (*service.InspectOutput, error)
	StatusFunc         func(ctx context.Context, input service.StatusInput) (*service.StatusOutput, error)
	ResourceListFunc   func(ctx context.Context, input service.ResourceListInput) (*service.ResourceListOutput, error)
	ResourceGetFunc    func(ctx context.Context, input service.ResourceGetInput) (*service.ResourceGetOutput, error)
	ResourceUpdateFunc func(ctx context.Context, input service.ResourceUpdateInput) (*service.ResourceUpdateOutput, error)
	ResourceCreateFunc func(ctx context.Context, input service.ResourceCreateInput) (*service.ResourceCreateOutput, error)
	FileGetFunc        func(ctx context.Context, input service.FileGetInput) (*service.FileGetOutput, error)
	FileUpdateFunc     func(ctx context.Context, input service.FileUpdateInput) (*service.FileUpdateOutput, error)
	FileCreateFunc     func(ctx context.Context, input service.FileCreateInput) (*service.FileCreateOutput, error)
	FileDeleteFunc     func(ctx context.Context, input service.FileDeleteInput) (*service.FileDeleteOutput, error)
}

func (m *MockDeploymentService) ListApps(ctx context.Context, input service.ListAppsInput) (*service.ListAppsOutput, error) {
	if m.ListAppsFunc != nil {
		return m.ListAppsFunc(ctx, input)
	}
	return &service.ListAppsOutput{Apps: []service.AppSummary{}, Total: 0}, nil
}

func (m *MockDeploymentService) GetAppDetail(ctx context.Context, input service.GetAppDetailInput) (*service.GetAppDetailOutput, error) {
	if m.GetAppDetailFunc != nil {
		return m.GetAppDetailFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) CreateApp(ctx context.Context, input service.CreateAppInput) (*service.CreateAppOutput, error) {
	if m.CreateAppFunc != nil {
		return m.CreateAppFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) UpdateApp(ctx context.Context, input service.UpdateAppInput) (*service.UpdateAppOutput, error) {
	if m.UpdateAppFunc != nil {
		return m.UpdateAppFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) SyncApp(ctx context.Context, input service.SyncAppInput) (*service.SyncAppOutput, error) {
	if m.SyncAppFunc != nil {
		return m.SyncAppFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) ReleaseList(ctx context.Context, input service.ReleaseListInput) (*service.ReleaseListOutput, error) {
	if m.ReleaseListFunc != nil {
		return m.ReleaseListFunc(ctx, input)
	}
	return &service.ReleaseListOutput{Releases: []service.ReleaseInfo{}}, nil
}

func (m *MockDeploymentService) ReleaseGet(ctx context.Context, input service.ReleaseGetInput) (*service.ReleaseGetOutput, error) {
	if m.ReleaseGetFunc != nil {
		return m.ReleaseGetFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) Inspect(ctx context.Context, input service.InspectInput) (*service.InspectOutput, error) {
	if m.InspectFunc != nil {
		return m.InspectFunc(ctx, input)
	}
	return &service.InspectOutput{Manifests: []service.InspectManifest{}}, nil
}

func (m *MockDeploymentService) Status(ctx context.Context, input service.StatusInput) (*service.StatusOutput, error) {
	if m.StatusFunc != nil {
		return m.StatusFunc(ctx, input)
	}
	return &service.StatusOutput{SyncStatus: "Synced", HealthStatus: "Healthy"}, nil
}

func (m *MockDeploymentService) ResourceList(ctx context.Context, input service.ResourceListInput) (*service.ResourceListOutput, error) {
	if m.ResourceListFunc != nil {
		return m.ResourceListFunc(ctx, input)
	}
	return &service.ResourceListOutput{Resources: []service.ResourceInfo{}}, nil
}

func (m *MockDeploymentService) ResourceGet(ctx context.Context, input service.ResourceGetInput) (*service.ResourceGetOutput, error) {
	if m.ResourceGetFunc != nil {
		return m.ResourceGetFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) ResourceUpdate(ctx context.Context, input service.ResourceUpdateInput) (*service.ResourceUpdateOutput, error) {
	if m.ResourceUpdateFunc != nil {
		return m.ResourceUpdateFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) ResourceCreate(ctx context.Context, input service.ResourceCreateInput) (*service.ResourceCreateOutput, error) {
	if m.ResourceCreateFunc != nil {
		return m.ResourceCreateFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) FileGet(ctx context.Context, input service.FileGetInput) (*service.FileGetOutput, error) {
	if m.FileGetFunc != nil {
		return m.FileGetFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) FileUpdate(ctx context.Context, input service.FileUpdateInput) (*service.FileUpdateOutput, error) {
	if m.FileUpdateFunc != nil {
		return m.FileUpdateFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) FileCreate(ctx context.Context, input service.FileCreateInput) (*service.FileCreateOutput, error) {
	if m.FileCreateFunc != nil {
		return m.FileCreateFunc(ctx, input)
	}
	return nil, nil
}

func (m *MockDeploymentService) FileDelete(ctx context.Context, input service.FileDeleteInput) (*service.FileDeleteOutput, error) {
	if m.FileDeleteFunc != nil {
		return m.FileDeleteFunc(ctx, input)
	}
	return nil, nil
}

func TestDeploymentHandler_ListApps(t *testing.T) {
	mockSvc := &MockDeploymentService{
		ListAppsFunc: func(ctx context.Context, input service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "echo", Cluster: "apps-dev-1", Provider: "aws", ProjectID: "ja-testing", Group: "ja"},
				},
				Total: 1,
			}, nil
		},
	}

	h := NewDeploymentHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps?group=ja", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.ListApps(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ListApps() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDeploymentHandler_ListApps_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps", http.NoBody)
	// No user in context
	w := httptest.NewRecorder()

	h.ListApps(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("ListApps() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_ListApps_Forbidden(t *testing.T) {
	mockSvc := &MockDeploymentService{
		ListAppsFunc: func(ctx context.Context, input service.ListAppsInput) (*service.ListAppsOutput, error) {
			return &service.ListAppsOutput{
				Apps: []service.AppSummary{
					{Name: "echo", Cluster: "apps-dev-1", Provider: "aws", ProjectID: "ja-testing", Group: "ja"},
					{Name: "allowed", Cluster: "apps-dev-2", Provider: "aws", ProjectID: "other-project", Group: "other"},
				},
				Total: 2,
			}, nil
		},
	}

	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group, cluster string) bool {
			// Only allow access to apps-dev-2
			return cluster == "apps-dev-2"
		},
	}

	h := NewDeploymentHandler(mockSvc, mockAuthz)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.ListApps(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ListApps() status = %d, want %d", w.Code, http.StatusOK)
	}

	var envelope struct {
		Data struct {
			Apps  []service.AppSummary `json:"apps"`
			Total int                  `json:"total"`
		} `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&envelope); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	if envelope.Data.Total != 1 {
		t.Errorf("ListApps() total = %d, want 1 (filtered)", envelope.Data.Total)
	}
	if len(envelope.Data.Apps) != 1 || envelope.Data.Apps[0].Name != "allowed" {
		t.Errorf("ListApps() filtered apps = %v, want only 'allowed'", envelope.Data.Apps)
	}
}

func TestDeploymentHandler_ListApps_ServiceError(t *testing.T) {
	mockSvc := &MockDeploymentService{
		ListAppsFunc: func(ctx context.Context, input service.ListAppsInput) (*service.ListAppsOutput, error) {
			return nil, errors.New("argocd unavailable")
		},
	}

	h := NewDeploymentHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.ListApps(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("ListApps() status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestDeploymentHandler_CreateApp_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	body, _ := json.Marshal(map[string]string{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps", bytes.NewReader(body))
	// No user in context
	w := httptest.NewRecorder()

	h.CreateApp(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("CreateApp() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_CreateApp_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)

	body, _ := json.Marshal(map[string]string{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.CreateApp(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("CreateApp() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_CreateApp_InvalidJSON(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps", bytes.NewReader([]byte("{invalid json")))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.CreateApp(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("CreateApp() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestDeploymentHandler_CreateApp_Success(t *testing.T) {
	mockSvc := &MockDeploymentService{
		CreateAppFunc: func(ctx context.Context, input service.CreateAppInput) (*service.CreateAppOutput, error) {
			return &service.CreateAppOutput{
				PRNumber:     42,
				PRURL:        "https://github.com/org/repo/pull/42",
				BranchName:   "platform/ja-testing/echo/abc123",
				BaseBranch:   "main",
				FilesCreated: []string{"aws/clusters/apps-dev-1/ja-testing/echo/values.yaml"},
			}, nil
		},
	}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return true
		},
	}

	h := NewDeploymentHandler(mockSvc, mockAuthz)

	body, _ := json.Marshal(map[string]interface{}{
		"cluster":       "apps-dev-1",
		"project_id":    "ja-testing",
		"app_name":      "echo",
		"chart_repo":    "https://charts.example.com",
		"chart_name":    "echo",
		"chart_version": "1.0.0",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.CreateApp(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("CreateApp() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}

func TestDeploymentHandler_CreateApp_RepoNotAllowed(t *testing.T) {
	mockSvc := &MockDeploymentService{
		CreateAppFunc: func(ctx context.Context, input service.CreateAppInput) (*service.CreateAppOutput, error) {
			return nil, domainTypes.ErrRepoNotAllowed
		},
	}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return true
		},
	}

	h := NewDeploymentHandler(mockSvc, mockAuthz)

	body, _ := json.Marshal(map[string]string{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.CreateApp(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("CreateApp() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_UpdateApp_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	body, _ := json.Marshal(map[string]interface{}{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
		"set":        []string{"image.tag=v1.2.3"},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/deploy/apps/values", bytes.NewReader(body))
	w := httptest.NewRecorder()

	h.UpdateApp(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("UpdateApp() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_UpdateApp_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)

	body, _ := json.Marshal(map[string]interface{}{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
		"set":        []string{"image.tag=v1.2.3"},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/deploy/apps/values", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.UpdateApp(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("UpdateApp() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_UpdateApp_Success(t *testing.T) {
	mockSvc := &MockDeploymentService{
		UpdateAppFunc: func(ctx context.Context, input service.UpdateAppInput) (*service.UpdateAppOutput, error) {
			return &service.UpdateAppOutput{
				PRNumber:   43,
				PRURL:      "https://github.com/org/repo/pull/43",
				BranchName: "deploy/ja-testing/echo/abc123",
				BaseBranch: "main",
				ValuesFile: "values.yaml",
				Changes: []fileformat.ValueChange{
					{Path: "image.tag", Previous: "v1.0.0", New: "v1.2.3"},
				},
			}, nil
		},
	}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return true
		},
	}

	h := NewDeploymentHandler(mockSvc, mockAuthz)

	body, _ := json.Marshal(map[string]interface{}{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
		"set":        []string{"image.tag=v1.2.3"},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/deploy/apps/values", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.UpdateApp(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("UpdateApp() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}

func TestDeploymentHandler_UpdateApp_RepoNotAllowed(t *testing.T) {
	mockSvc := &MockDeploymentService{
		UpdateAppFunc: func(ctx context.Context, input service.UpdateAppInput) (*service.UpdateAppOutput, error) {
			return nil, domainTypes.ErrRepoNotAllowed
		},
	}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return true
		},
	}

	h := NewDeploymentHandler(mockSvc, mockAuthz)

	body, _ := json.Marshal(map[string]interface{}{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
		"set":        []string{"image.tag=v1.2.3"},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/deploy/apps/values", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.UpdateApp(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("UpdateApp() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_SyncApp_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	body, _ := json.Marshal(map[string]string{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps/sync", bytes.NewReader(body))
	// No user in context
	w := httptest.NewRecorder()

	h.SyncApp(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("SyncApp() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_SyncApp_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)

	body, _ := json.Marshal(map[string]string{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps/sync", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.SyncApp(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("SyncApp() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_SyncApp_Success(t *testing.T) {
	mockSvc := &MockDeploymentService{
		SyncAppFunc: func(ctx context.Context, input service.SyncAppInput) (*service.SyncAppOutput, error) {
			return &service.SyncAppOutput{
				Status:   "synced",
				Message:  "application synced successfully",
				Revision: "abc123def456",
			}, nil
		},
	}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return true
		},
	}

	h := NewDeploymentHandler(mockSvc, mockAuthz)

	body, _ := json.Marshal(map[string]string{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps/sync", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.SyncApp(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("SyncApp() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}

func TestDeploymentHandler_SyncApp_ServiceError(t *testing.T) {
	mockSvc := &MockDeploymentService{
		SyncAppFunc: func(ctx context.Context, input service.SyncAppInput) (*service.SyncAppOutput, error) {
			return nil, errors.New("argocd sync failed")
		},
	}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return true
		},
	}

	h := NewDeploymentHandler(mockSvc, mockAuthz)

	body, _ := json.Marshal(map[string]string{
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps/sync", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.SyncApp(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("SyncApp() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

// --- GetAppDetail RBAC tests ---

func TestDeploymentHandler_GetAppDetail_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/detail?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	w := httptest.NewRecorder()

	h.GetAppDetail(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("GetAppDetail() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_GetAppDetail_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/detail?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.GetAppDetail(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("GetAppDetail() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_GetAppDetail_Success(t *testing.T) {
	mockSvc := &MockDeploymentService{
		GetAppDetailFunc: func(ctx context.Context, input service.GetAppDetailInput) (*service.GetAppDetailOutput, error) {
			return &service.GetAppDetailOutput{
				Name:      "echo",
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
			}, nil
		},
	}

	h := NewDeploymentHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/detail?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.GetAppDetail(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetAppDetail() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}

// --- Inspect RBAC tests ---

func TestDeploymentHandler_Inspect_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/inspect?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	w := httptest.NewRecorder()

	h.Inspect(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Inspect() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_Inspect_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/inspect?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.Inspect(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Inspect() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_Inspect_SecretsForbidden(t *testing.T) {
	// CanReadFromCluster allows, but CanReadSecrets denies (default in mock)
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/inspect?cluster=apps-dev-1&project_id=ja-testing&app_name=echo&show_secrets=true", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.Inspect(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Inspect() with show_secrets status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_Inspect_Success(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/inspect?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.Inspect(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Inspect() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}

// --- AppStatus RBAC tests ---

func TestDeploymentHandler_AppStatus_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/status?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	w := httptest.NewRecorder()

	h.AppStatus(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("AppStatus() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_AppStatus_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/status?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.AppStatus(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("AppStatus() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_AppStatus_Success(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/status?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.AppStatus(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("AppStatus() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}

// --- ArgoCD discovery error classification (JA-2891) ---
//
// An app with no ArgoCD-backed release (e.g. a decommissioned one) fails
// discovery with types.ArgoAppNotFoundError. The three handlers that go
// through discovery must surface that as 404/"not_found", while every other
// error stays a generic 400/"bad_request".

// errorCodeFromBody decodes the {"error","message"} envelope and returns the
// short error code, so tests assert on the stable code rather than the text.
func errorCodeFromBody(t *testing.T, body []byte) string {
	t.Helper()
	var resp struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("failed to decode error body %q: %v", body, err)
	}
	return resp.Error
}

func devopsUser(req *http.Request) *http.Request {
	return addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
}

func TestDeploymentHandler_AppStatus_ArgoAppNotFound(t *testing.T) {
	mockSvc := &MockDeploymentService{
		StatusFunc: func(ctx context.Context, input service.StatusInput) (*service.StatusOutput, error) {
			return nil, domainTypes.NewArgoAppNotFoundError(`no application found matching "echo" on cluster "eks-x" (searched 3 apps)`)
		},
	}
	h := NewDeploymentHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/status?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = devopsUser(req)
	w := httptest.NewRecorder()

	h.AppStatus(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("AppStatus() status = %d, want %d, body = %s", w.Code, http.StatusNotFound, w.Body.String())
	}
	if code := errorCodeFromBody(t, w.Body.Bytes()); code != "not_found" {
		t.Errorf("AppStatus() error code = %q, want %q", code, "not_found")
	}
}

func TestDeploymentHandler_AppStatus_GenericErrorStays400(t *testing.T) {
	mockSvc := &MockDeploymentService{
		StatusFunc: func(ctx context.Context, input service.StatusInput) (*service.StatusOutput, error) {
			return nil, errors.New("argocd unreachable")
		},
	}
	h := NewDeploymentHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/status?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = devopsUser(req)
	w := httptest.NewRecorder()

	h.AppStatus(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("AppStatus() status = %d, want %d, body = %s", w.Code, http.StatusBadRequest, w.Body.String())
	}
	if code := errorCodeFromBody(t, w.Body.Bytes()); code != "bad_request" {
		t.Errorf("AppStatus() error code = %q, want %q", code, "bad_request")
	}
}

func TestDeploymentHandler_Inspect_ArgoAppNotFound(t *testing.T) {
	mockSvc := &MockDeploymentService{
		InspectFunc: func(ctx context.Context, input service.InspectInput) (*service.InspectOutput, error) {
			return nil, domainTypes.NewArgoAppNotFoundError(`no application found matching "echo" on cluster "eks-x" (searched 3 apps)`)
		},
	}
	h := NewDeploymentHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/inspect?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = devopsUser(req)
	w := httptest.NewRecorder()

	h.Inspect(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Inspect() status = %d, want %d, body = %s", w.Code, http.StatusNotFound, w.Body.String())
	}
	if code := errorCodeFromBody(t, w.Body.Bytes()); code != "not_found" {
		t.Errorf("Inspect() error code = %q, want %q", code, "not_found")
	}
}

func TestDeploymentHandler_SyncApp_ArgoAppNotFound(t *testing.T) {
	mockSvc := &MockDeploymentService{
		SyncAppFunc: func(ctx context.Context, input service.SyncAppInput) (*service.SyncAppOutput, error) {
			return nil, domainTypes.NewArgoAppNotFoundError(`no application found matching "echo" on cluster "eks-x" (searched 3 apps)`)
		},
	}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return true
		},
	}
	h := NewDeploymentHandler(mockSvc, mockAuthz)
	body, _ := json.Marshal(map[string]string{
		"provider":   "aws",
		"cluster":    "apps-dev-1",
		"project_id": "ja-testing",
		"app_name":   "echo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps/sync", bytes.NewReader(body))
	req = devopsUser(req)
	w := httptest.NewRecorder()

	h.SyncApp(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("SyncApp() status = %d, want %d, body = %s", w.Code, http.StatusNotFound, w.Body.String())
	}
	if code := errorCodeFromBody(t, w.Body.Bytes()); code != "not_found" {
		t.Errorf("SyncApp() error code = %q, want %q", code, "not_found")
	}
}

// --- ReleaseList RBAC tests ---

func TestDeploymentHandler_ReleaseList_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/releases?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	w := httptest.NewRecorder()

	h.ReleaseList(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("ReleaseList() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_ReleaseList_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/releases?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.ReleaseList(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("ReleaseList() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_ReleaseList_Success(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/releases?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.ReleaseList(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ReleaseList() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}

// --- ReleaseGet RBAC tests ---

func TestDeploymentHandler_ReleaseGet_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/releases/values?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	w := httptest.NewRecorder()

	h.ReleaseGet(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("ReleaseGet() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_ReleaseGet_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/releases/values?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.ReleaseGet(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("ReleaseGet() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_ReleaseGet_SecretsForbidden(t *testing.T) {
	// CanReadFromCluster allows, but CanReadSecrets denies (default in mock)
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/releases/values?cluster=apps-dev-1&project_id=ja-testing&app_name=echo&show_secrets=true", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.ReleaseGet(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("ReleaseGet() with show_secrets status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_ReleaseGet_Success(t *testing.T) {
	mockSvc := &MockDeploymentService{
		ReleaseGetFunc: func(ctx context.Context, input service.ReleaseGetInput) (*service.ReleaseGetOutput, error) {
			return &service.ReleaseGetOutput{}, nil
		},
	}

	h := NewDeploymentHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/releases/values?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.ReleaseGet(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ReleaseGet() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}

// --- ResourceList RBAC tests ---

func TestDeploymentHandler_ResourceList_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/resources?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	w := httptest.NewRecorder()

	h.ResourceList(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("ResourceList() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_ResourceList_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/resources?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.ResourceList(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("ResourceList() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_ResourceList_Success(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/resources?cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.ResourceList(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ResourceList() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}

// --- ResourceGet RBAC tests ---

func TestDeploymentHandler_ResourceGet_Unauthorized(t *testing.T) {
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/resources/content?cluster=apps-dev-1&project_id=ja-testing&app_name=echo&file=values.yaml", http.NoBody)
	w := httptest.NewRecorder()

	h.ResourceGet(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("ResourceGet() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentHandler_ResourceGet_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}

	h := NewDeploymentHandler(&MockDeploymentService{}, mockAuthz)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/resources/content?cluster=apps-dev-1&project_id=ja-testing&app_name=echo&file=values.yaml", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()

	h.ResourceGet(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("ResourceGet() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_ResourceGet_SecretsForbidden(t *testing.T) {
	// CanReadFromCluster allows, but CanReadSecrets denies (default in mock)
	h := NewDeploymentHandler(&MockDeploymentService{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/resources/content?cluster=apps-dev-1&project_id=ja-testing&app_name=echo&file=values.yaml&show_secrets=true", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.ResourceGet(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("ResourceGet() with show_secrets status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentHandler_ResourceGet_Success(t *testing.T) {
	mockSvc := &MockDeploymentService{
		ResourceGetFunc: func(ctx context.Context, input service.ResourceGetInput) (*service.ResourceGetOutput, error) {
			return &service.ResourceGetOutput{}, nil
		},
	}

	h := NewDeploymentHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/resources/content?cluster=apps-dev-1&project_id=ja-testing&app_name=echo&file=values.yaml", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()

	h.ResourceGet(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ResourceGet() status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}
}
