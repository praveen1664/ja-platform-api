package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// MockK8sAppService is a mock implementation for testing.
type MockK8sAppService struct {
	GetAppConfigFunc        func(ctx context.Context, input service.GetAppConfigInput) (*service.GetAppConfigOutput, error)
	UpdateAppConfigFunc     func(ctx context.Context, input service.UpdateAppConfigInput) (*service.UpdateAppConfigOutput, error)
	ListAppPullRequestsFunc func(ctx context.Context, input service.ListAppPullRequestsInput) (*service.ListAppPullRequestsOutput, error)
}

func (m *MockK8sAppService) GetAppConfig(ctx context.Context, input service.GetAppConfigInput) (*service.GetAppConfigOutput, error) {
	if m.GetAppConfigFunc != nil {
		return m.GetAppConfigFunc(ctx, input)
	}
	return nil, errors.New("not implemented")
}

func (m *MockK8sAppService) UpdateAppConfig(ctx context.Context, input service.UpdateAppConfigInput) (*service.UpdateAppConfigOutput, error) {
	if m.UpdateAppConfigFunc != nil {
		return m.UpdateAppConfigFunc(ctx, input)
	}
	return nil, errors.New("not implemented")
}

func (m *MockK8sAppService) ListAppPullRequests(ctx context.Context, input service.ListAppPullRequestsInput) (*service.ListAppPullRequestsOutput, error) {
	if m.ListAppPullRequestsFunc != nil {
		return m.ListAppPullRequestsFunc(ctx, input)
	}
	return nil, errors.New("not implemented")
}

// MockAuthorizationService is a mock implementation for testing.
type MockAuthorizationService struct {
	CanWriteFunc                 func(user *middleware.User, projectID string) bool
	CanWriteToClusterFunc        func(user *middleware.User, projectID string, cluster string) bool
	CanReadFromClusterFunc       func(user *middleware.User, projectID string, cluster string) bool
	CanReadProjectFunc           func(user *middleware.User, projectID string) bool
	CanReadLogsFunc              func(user *middleware.User, projectID string, cluster string) bool
	CanReadSecretsFunc           func(user *middleware.User, projectID string, cluster string) bool
	CanReadAnyProjectInGroupFunc func(user *middleware.User, group string) bool
	CanAccessSecretFunc          func(user *middleware.User, projectID string, path string, env string, write bool) bool
	CanAccessAnySecretFunc       func(user *middleware.User, projectID string) bool
}

func (m *MockAuthorizationService) CanWrite(user *middleware.User, projectID string) bool {
	if m.CanWriteFunc != nil {
		return m.CanWriteFunc(user, projectID)
	}
	return true // default to allow for backwards compatibility in existing tests
}

func (m *MockAuthorizationService) CanWriteToCluster(user *middleware.User, projectID, cluster string) bool {
	if m.CanWriteToClusterFunc != nil {
		return m.CanWriteToClusterFunc(user, projectID, cluster)
	}
	return true // default to allow for backwards compatibility in existing tests
}

func (m *MockAuthorizationService) CanReadFromCluster(user *middleware.User, projectID, cluster string) bool {
	if m.CanReadFromClusterFunc != nil {
		return m.CanReadFromClusterFunc(user, projectID, cluster)
	}
	return true // default to allow for backwards compatibility
}

func (m *MockAuthorizationService) CanReadProject(user *middleware.User, projectID string) bool {
	if m.CanReadProjectFunc != nil {
		return m.CanReadProjectFunc(user, projectID)
	}
	return true // default to allow
}

func (m *MockAuthorizationService) CanReadSecrets(user *middleware.User, projectID, cluster string) bool {
	if m.CanReadSecretsFunc != nil {
		return m.CanReadSecretsFunc(user, projectID, cluster)
	}
	return false // default to deny secrets
}

func (m *MockAuthorizationService) CanReadLogs(user *middleware.User, projectID, cluster string) bool {
	if m.CanReadLogsFunc != nil {
		return m.CanReadLogsFunc(user, projectID, cluster)
	}
	return true // default to allow for backwards compatibility
}

func (m *MockAuthorizationService) CanReadAnyProjectInGroup(user *middleware.User, group string) bool {
	if m.CanReadAnyProjectInGroupFunc != nil {
		return m.CanReadAnyProjectInGroupFunc(user, group)
	}
	return true // default to allow for backwards compatibility
}

func (m *MockAuthorizationService) CanAccessSecret(user *middleware.User, projectID, path, env string, write bool) bool {
	if m.CanAccessSecretFunc != nil {
		return m.CanAccessSecretFunc(user, projectID, path, env, write)
	}
	return false
}

func (m *MockAuthorizationService) CanAccessAnySecret(user *middleware.User, projectID string) bool {
	if m.CanAccessAnySecretFunc != nil {
		return m.CanAccessAnySecretFunc(user, projectID)
	}
	return false
}

// addUserToContext adds a user to the request context for testing.
func addUserToContext(req *http.Request, user *middleware.User) *http.Request {
	ctx := middleware.SetUserInContext(req.Context(), user)
	return req.WithContext(ctx)
}

func TestK8sAppHandler_GetK8sApp(t *testing.T) {
	authorizedUser := &middleware.User{
		Subject: "user1",
		Email:   "admin@test.com",
		Groups:  []string{"role_ja_platform_devops"},
	}

	tests := []struct {
		name           string
		queryParams    string
		user           *middleware.User
		mockSetup      func(*MockK8sAppService)
		wantStatus     int
		wantErrMessage string
	}{
		{
			name:        "successful get",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing&app=echo",
			user:        authorizedUser,
			mockSetup: func(m *MockK8sAppService) {
				m.GetAppConfigFunc = func(ctx context.Context, input service.GetAppConfigInput) (*service.GetAppConfigOutput, error) {
					return &service.GetAppConfigOutput{
						Provider:       "aws",
						Cluster:        input.Cluster,
						Group:          "ja",
						Project:        "testing",
						ProjectID:      input.ProjectID,
						AppName:        input.AppName,
						Files:          []service.K8sAppFile{{Path: "values.yaml", Content: "# test yaml"}},
						DirectoryPath:  "aws/clusters/apps-dev-1/ja-testing/echo",
						AppFilePath:    "aws/clusters/apps-dev-1/ja-testing/app-echo.yaml",
						AppFileContent: "apiVersion: argoproj.io/v1alpha1\nkind: Application",
					}, nil
				}
			},
			wantStatus: http.StatusOK,
		},
		{
			name:        "unauthenticated request",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing&app=echo",
			user:        nil,
			mockSetup: func(m *MockK8sAppService) {
				// should not be called
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:        "forbidden - user lacks read permission",
			queryParams: "cluster=apps-dev-1&project_id=alpha-lima&app=echo",
			user:        authorizedUser,
			mockSetup: func(m *MockK8sAppService) {
				// should not be called
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:        "repository not allowed",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing&app=echo",
			user:        authorizedUser,
			mockSetup: func(m *MockK8sAppService) {
				m.GetAppConfigFunc = func(ctx context.Context, input service.GetAppConfigInput) (*service.GetAppConfigOutput, error) {
					return nil, domainTypes.ErrRepoNotAllowed
				}
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:        "missing parameters",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing",
			user:        authorizedUser,
			mockSetup: func(m *MockK8sAppService) {
				// should not be called
			},
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockService := &MockK8sAppService{}
			mockAuthz := &MockAuthorizationService{}
			if tt.name == "forbidden - user lacks read permission" {
				mockAuthz.CanReadFromClusterFunc = func(user *middleware.User, group string, cluster string) bool {
					return false
				}
			}
			tt.mockSetup(mockService)

			handler := NewK8sAppHandler(mockService, mockAuthz)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/apps?"+tt.queryParams, http.NoBody)
			if tt.user != nil {
				req = addUserToContext(req, tt.user)
			}

			w := httptest.NewRecorder()
			handler.GetK8sApp(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("GetK8sApp() status = %v, want %v, body = %s", w.Code, tt.wantStatus, w.Body.String())
			}
		})
	}
}

func TestK8sAppHandler_GetK8sAppPermissions(t *testing.T) {
	tests := []struct {
		name        string
		queryParams string
		user        *middleware.User
		authzSetup  func(*MockAuthorizationService)
		wantStatus  int
		wantBody    string
	}{
		{
			name:        "authorized user",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing",
			user: &middleware.User{
				Subject: "user1",
				Email:   "dev@example.com",
				Groups:  []string{"role_ja_devops"},
			},
			authzSetup: func(m *MockAuthorizationService) {
				m.CanWriteToClusterFunc = func(user *middleware.User, group string, cluster string) bool {
					return true
				}
			},
			wantStatus: http.StatusOK,
			wantBody:   `{"data":{"can_write":true}}`,
		},
		{
			name:        "unauthorized user",
			queryParams: "cluster=apps-dev-1&project_id=alpha-lima",
			user: &middleware.User{
				Subject: "user2",
				Email:   "intern@example.com",
				Groups:  []string{"role_alpha_intern"},
			},
			authzSetup: func(m *MockAuthorizationService) {
				m.CanWriteToClusterFunc = func(user *middleware.User, group string, cluster string) bool {
					return false
				}
			},
			wantStatus: http.StatusOK,
			wantBody:   `{"data":{"can_write":false}}`,
		},
		{
			name:        "missing parameters",
			queryParams: "cluster=apps-dev-1",
			user: &middleware.User{
				Subject: "user1",
				Email:   "dev@example.com",
				Groups:  []string{"role_ja_devops"},
			},
			authzSetup: nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "unauthenticated request",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing",
			user:        nil,
			authzSetup:  nil,
			wantStatus:  http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockService := &MockK8sAppService{}
			mockAuthz := &MockAuthorizationService{}
			if tt.authzSetup != nil {
				tt.authzSetup(mockAuthz)
			}

			handler := NewK8sAppHandler(mockService, mockAuthz)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/apps/permissions?"+tt.queryParams, http.NoBody)
			if tt.user != nil {
				req = addUserToContext(req, tt.user)
			}

			w := httptest.NewRecorder()
			handler.GetK8sAppPermissions(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("GetK8sAppPermissions() status = %v, want %v, body = %s", w.Code, tt.wantStatus, w.Body.String())
			}

			if tt.wantBody != "" {
				got := strings.TrimSpace(w.Body.String())
				if got != tt.wantBody {
					t.Errorf("GetK8sAppPermissions() body = %v, want %v", got, tt.wantBody)
				}
			}
		})
	}
}

func TestK8sAppHandler_UpdateK8sApp(t *testing.T) {
	// Default authorized user for tests
	authorizedUser := &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	}

	tests := []struct {
		name        string
		queryParams string
		body        *types.UpdateK8sAppRequest
		user        *middleware.User
		mockSetup   func(*MockK8sAppService)
		authzSetup  func(*MockAuthorizationService)
		wantStatus  int
	}{
		{
			name:        "successful update",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing&app=echo",
			body: &types.UpdateK8sAppRequest{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []types.K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "# updated yaml"},
				},
				Title:       "Test PR",
				Description: "Test description",
			},
			user: authorizedUser,
			mockSetup: func(m *MockK8sAppService) {
				m.UpdateAppConfigFunc = func(ctx context.Context, input service.UpdateAppConfigInput) (*service.UpdateAppConfigOutput, error) {
					return &service.UpdateAppConfigOutput{
						PRNumber:     123,
						PRURL:        "https://github.com/justadvancetechnology/argocd/pull/123",
						BranchName:   "platform/ja-testing/echo/abc12",
						BaseBranch:   "main",
						FilesUpdated: []string{"aws/clusters/apps-dev-1/ja-testing/echo/values.yaml"},
					}, nil
				}
			},
			authzSetup: func(m *MockAuthorizationService) {
				m.CanWriteToClusterFunc = func(user *middleware.User, group string, cluster string) bool {
					return true
				}
			},
			wantStatus: http.StatusOK,
		},
		{
			name:        "unauthorized - no user in context",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing&app=echo",
			body: &types.UpdateK8sAppRequest{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []types.K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "# updated yaml"},
				},
				Title: "Test PR",
			},
			user: nil, // no user
			mockSetup: func(m *MockK8sAppService) {
				// should not be called
			},
			authzSetup: nil,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:        "forbidden - user lacks permission",
			queryParams: "cluster=apps-dev-1&project_id=alpha-lima&app=echo",
			body: &types.UpdateK8sAppRequest{
				Cluster:   "apps-dev-1",
				ProjectID: "alpha-lima",
				AppName:   "echo",
				Files: []types.K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "# updated yaml"},
				},
				Title: "Test PR",
			},
			user: authorizedUser, // has ja role, not alpha
			mockSetup: func(m *MockK8sAppService) {
				// should not be called
			},
			authzSetup: func(m *MockAuthorizationService) {
				m.CanWriteToClusterFunc = func(user *middleware.User, group string, cluster string) bool {
					return false // deny access
				}
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:        "repository not allowed",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing&app=echo",
			body: &types.UpdateK8sAppRequest{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []types.K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "# updated yaml"},
				},
				Title: "Test PR",
			},
			user: authorizedUser,
			mockSetup: func(m *MockK8sAppService) {
				m.UpdateAppConfigFunc = func(ctx context.Context, input service.UpdateAppConfigInput) (*service.UpdateAppConfigOutput, error) {
					return nil, domainTypes.ErrRepoNotAllowed
				}
			},
			authzSetup: func(m *MockAuthorizationService) {
				m.CanWriteToClusterFunc = func(user *middleware.User, group string, cluster string) bool {
					return true
				}
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:        "invalid json",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing&app=echo",
			body:        nil, // will cause json decode error
			user:        authorizedUser,
			mockSetup: func(m *MockK8sAppService) {
				// should not be called
			},
			authzSetup: func(m *MockAuthorizationService) {
				m.CanWriteToClusterFunc = func(user *middleware.User, group string, cluster string) bool {
					return true
				}
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:        "missing parameters",
			queryParams: "cluster=apps-dev-1&project_id=ja-testing",
			body: &types.UpdateK8sAppRequest{
				Cluster:   "apps-dev-1",
				ProjectID: "ja-testing",
				AppName:   "echo",
				Files: []types.K8sAppFileUpdate{
					{FilePath: "values.yaml", Content: "# updated yaml"},
				},
				Title: "Test PR",
			},
			user: authorizedUser,
			mockSetup: func(m *MockK8sAppService) {
				// should not be called
			},
			authzSetup: nil,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockService := &MockK8sAppService{}
			mockAuthz := &MockAuthorizationService{}
			tt.mockSetup(mockService)
			if tt.authzSetup != nil {
				tt.authzSetup(mockAuthz)
			}

			handler := NewK8sAppHandler(mockService, mockAuthz)

			var reqBody *bytes.Buffer
			if tt.body != nil {
				bodyBytes, _ := json.Marshal(tt.body)
				reqBody = bytes.NewBuffer(bodyBytes)
			} else {
				reqBody = bytes.NewBuffer([]byte("{invalid json"))
			}

			req := httptest.NewRequest(http.MethodPut, "/api/v1/k8s/apps?"+tt.queryParams, reqBody)
			if tt.user != nil {
				req = addUserToContext(req, tt.user)
			}

			w := httptest.NewRecorder()
			handler.UpdateK8sApp(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("UpdateK8sApp() status = %v, want %v, body = %s", w.Code, tt.wantStatus, w.Body.String())
			}
		})
	}
}

func TestK8sAppHandler_UpdateK8sApp_ParameterMismatch(t *testing.T) {
	authorizedUser := &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	}

	mockService := &MockK8sAppService{}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group string, cluster string) bool { return true },
	}
	handler := NewK8sAppHandler(mockService, mockAuthz)

	// Body has different cluster than query param
	body := types.UpdateK8sAppRequest{
		Cluster:   "apps-prod-1",
		ProjectID: "ja-testing",
		AppName:   "echo",
		Files:     []types.K8sAppFileUpdate{{FilePath: "values.yaml", Content: "test"}},
		Title:     "Test PR",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/k8s/apps?cluster=apps-dev-1&project_id=ja-testing&app=echo", bytes.NewBuffer(bodyBytes))
	req = addUserToContext(req, authorizedUser)
	w := httptest.NewRecorder()
	handler.UpdateK8sApp(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for parameter mismatch, got %d", w.Code)
	}
}

func TestK8sAppHandler_UpdateK8sApp_ProviderMismatch(t *testing.T) {
	authorizedUser := &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	}

	mockService := &MockK8sAppService{}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group string, cluster string) bool { return true },
	}
	handler := NewK8sAppHandler(mockService, mockAuthz)

	body := types.UpdateK8sAppRequest{
		Provider:  "ovh",
		Cluster:   "apps-dev-1",
		ProjectID: "ja-testing",
		AppName:   "echo",
		Files:     []types.K8sAppFileUpdate{{FilePath: "values.yaml", Content: "test"}},
		Title:     "Test PR",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/k8s/apps?cluster=apps-dev-1&project_id=ja-testing&app=echo&provider=aws", bytes.NewBuffer(bodyBytes))
	req = addUserToContext(req, authorizedUser)
	w := httptest.NewRecorder()
	handler.UpdateK8sApp(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for provider mismatch, got %d", w.Code)
	}
}

func TestK8sAppHandler_ListK8sAppPullRequests_Success(t *testing.T) {
	authorizedUser := &middleware.User{
		Subject: "user1",
		Email:   "admin@test.com",
		Groups:  []string{"role_ja_platform_devops"},
	}

	mockService := &MockK8sAppService{
		ListAppPullRequestsFunc: func(ctx context.Context, input service.ListAppPullRequestsInput) (*service.ListAppPullRequestsOutput, error) {
			return &service.ListAppPullRequestsOutput{
				PullRequests: []service.PullRequestRef{
					{Number: 10, Title: "PR 1", URL: "https://github.com/org/repo/pull/10"},
					{Number: 11, Title: "PR 2", URL: "https://github.com/org/repo/pull/11"},
				},
				Total: 2,
			}, nil
		},
	}
	mockAuthz := &MockAuthorizationService{}
	handler := NewK8sAppHandler(mockService, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/apps/pull-requests?cluster=apps-dev-1&project_id=ja-testing&app=echo", http.NoBody)
	req = addUserToContext(req, authorizedUser)
	w := httptest.NewRecorder()
	handler.ListK8sAppPullRequests(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body = %s", w.Code, w.Body.String())
	}
}

func TestK8sAppHandler_ListK8sAppPullRequests_MissingParams(t *testing.T) {
	mockService := &MockK8sAppService{}
	mockAuthz := &MockAuthorizationService{}
	handler := NewK8sAppHandler(mockService, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/apps/pull-requests?cluster=apps-dev-1", http.NoBody)
	w := httptest.NewRecorder()
	handler.ListK8sAppPullRequests(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestK8sAppHandler_ListK8sAppPullRequests_Unauthenticated(t *testing.T) {
	mockService := &MockK8sAppService{}
	mockAuthz := &MockAuthorizationService{}
	handler := NewK8sAppHandler(mockService, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/apps/pull-requests?cluster=apps-dev-1&project_id=ja-testing&app=echo", http.NoBody)
	w := httptest.NewRecorder()
	handler.ListK8sAppPullRequests(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestK8sAppHandler_ListK8sAppPullRequests_Forbidden(t *testing.T) {
	authorizedUser := &middleware.User{
		Subject: "user1",
		Email:   "admin@test.com",
		Groups:  []string{"role_ja_platform_devops"},
	}

	mockService := &MockK8sAppService{}
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group string, cluster string) bool {
			return false
		},
	}
	handler := NewK8sAppHandler(mockService, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/apps/pull-requests?cluster=apps-dev-1&project_id=alpha-lima&app=echo", http.NoBody)
	req = addUserToContext(req, authorizedUser)
	w := httptest.NewRecorder()
	handler.ListK8sAppPullRequests(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestK8sAppHandler_ListK8sAppPullRequests_RepoNotAllowed(t *testing.T) {
	authorizedUser := &middleware.User{
		Subject: "user1",
		Email:   "admin@test.com",
		Groups:  []string{"role_ja_platform_devops"},
	}

	mockService := &MockK8sAppService{
		ListAppPullRequestsFunc: func(ctx context.Context, input service.ListAppPullRequestsInput) (*service.ListAppPullRequestsOutput, error) {
			return nil, domainTypes.ErrRepoNotAllowed
		},
	}
	mockAuthz := &MockAuthorizationService{}
	handler := NewK8sAppHandler(mockService, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/apps/pull-requests?cluster=apps-dev-1&project_id=ja-testing&app=echo", http.NoBody)
	req = addUserToContext(req, authorizedUser)
	w := httptest.NewRecorder()
	handler.ListK8sAppPullRequests(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestK8sAppHandler_ListK8sAppPullRequests_ServiceError(t *testing.T) {
	authorizedUser := &middleware.User{
		Subject: "user1",
		Email:   "admin@test.com",
		Groups:  []string{"role_ja_platform_devops"},
	}

	mockService := &MockK8sAppService{
		ListAppPullRequestsFunc: func(ctx context.Context, input service.ListAppPullRequestsInput) (*service.ListAppPullRequestsOutput, error) {
			return nil, errors.New("github error")
		},
	}
	mockAuthz := &MockAuthorizationService{}
	handler := NewK8sAppHandler(mockService, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/apps/pull-requests?cluster=apps-dev-1&project_id=ja-testing&app=echo", http.NoBody)
	req = addUserToContext(req, authorizedUser)
	w := httptest.NewRecorder()
	handler.ListK8sAppPullRequests(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestK8sAppHandler_UpdateK8sApp_ServiceError(t *testing.T) {
	authorizedUser := &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	}

	mockService := &MockK8sAppService{
		UpdateAppConfigFunc: func(ctx context.Context, input service.UpdateAppConfigInput) (*service.UpdateAppConfigOutput, error) {
			return nil, errors.New("generic error")
		},
	}
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group string, cluster string) bool { return true },
	}
	handler := NewK8sAppHandler(mockService, mockAuthz)

	body := types.UpdateK8sAppRequest{
		Cluster:   "apps-dev-1",
		ProjectID: "ja-testing",
		AppName:   "echo",
		Files:     []types.K8sAppFileUpdate{{FilePath: "values.yaml", Content: "test"}},
		Title:     "Test PR",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/k8s/apps?cluster=apps-dev-1&project_id=ja-testing&app=echo", bytes.NewBuffer(bodyBytes))
	req = addUserToContext(req, authorizedUser)
	w := httptest.NewRecorder()
	handler.UpdateK8sApp(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}
