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
)

// --- GetFiles tests ---

func TestDeploymentFileHandler_GetFiles_Unauthorized(t *testing.T) {
	h := NewDeploymentFileHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/files?provider=ovh&cluster=apps-dev-1&project_id=ja-platform&app_name=cert-manager", http.NoBody)
	w := httptest.NewRecorder()
	h.GetFiles(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("GetFiles() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentFileHandler_GetFiles_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group string, cluster string) bool {
			return false
		},
	}
	h := NewDeploymentFileHandler(&MockDeploymentService{}, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/files?provider=ovh&cluster=apps-dev-1&project_id=ja-platform&app_name=cert-manager", http.NoBody)
	req = addUserToContext(req, &middleware.User{Email: "test@test.com"})
	w := httptest.NewRecorder()
	h.GetFiles(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("GetFiles() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentFileHandler_GetFiles_MissingParams(t *testing.T) {
	h := NewDeploymentFileHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	tests := []struct {
		name string
		url  string
	}{
		{"missing all", "/api/v1/deploy/apps/files"},
		{"missing cluster", "/api/v1/deploy/apps/files?provider=ovh&project_id=p&app_name=a"},
		{"missing provider", "/api/v1/deploy/apps/files?cluster=c&project_id=p&app_name=a"},
		{"missing project_id", "/api/v1/deploy/apps/files?provider=ovh&cluster=c&app_name=a"},
		{"missing app_name", "/api/v1/deploy/apps/files?provider=ovh&cluster=c&project_id=p"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, http.NoBody)
			req = addUserToContext(req, &middleware.User{Email: "test@test.com"})
			w := httptest.NewRecorder()
			h.GetFiles(w, req)

			if w.Code != http.StatusBadRequest {
				t.Errorf("GetFiles() status = %d, want %d", w.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestDeploymentFileHandler_GetFiles_Success(t *testing.T) {
	mockSvc := &MockDeploymentService{}
	mockSvc.FileGetFunc = func(ctx context.Context, input service.FileGetInput) (*service.FileGetOutput, error) {
		if input.Provider != "ovh" || input.Cluster != "apps-dev-1" || input.ProjectID != "ja-platform" || input.AppName != "cert-manager" {
			t.Errorf("unexpected input: %+v", input)
		}
		return &service.FileGetOutput{
			Name:    "cert-manager",
			Cluster: "apps-dev-1",
		}, nil
	}

	h := NewDeploymentFileHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/files?provider=ovh&cluster=apps-dev-1&project_id=ja-platform&app_name=cert-manager", http.NoBody)
	req = addUserToContext(req, &middleware.User{Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	h.GetFiles(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetFiles() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDeploymentFileHandler_GetFiles_ServiceError(t *testing.T) {
	mockSvc := &MockDeploymentService{}
	mockSvc.FileGetFunc = func(ctx context.Context, input service.FileGetInput) (*service.FileGetOutput, error) {
		return nil, errors.New("github api error")
	}

	h := NewDeploymentFileHandler(mockSvc, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/files?provider=ovh&cluster=apps-dev-1&project_id=ja-platform&app_name=cert-manager", http.NoBody)
	req = addUserToContext(req, &middleware.User{Email: "admin@test.com", Groups: []string{"role_ja_platform_devops"}})
	w := httptest.NewRecorder()
	h.GetFiles(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("GetFiles() status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

// --- UpdateFile tests ---

func TestDeploymentFileHandler_UpdateFile_Unauthorized(t *testing.T) {
	h := NewDeploymentFileHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	body, _ := json.Marshal(fileUpdateRequest{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "ja-platform", AppName: "cert-manager", File: "values.yaml",
		Set: []string{"replicaCount=3"},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/deploy/apps/files", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateFile(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("UpdateFile() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentFileHandler_UpdateFile_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group string, cluster string) bool {
			return false
		},
	}
	h := NewDeploymentFileHandler(&MockDeploymentService{}, mockAuthz)

	body, _ := json.Marshal(fileUpdateRequest{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "ja-platform", AppName: "cert-manager", File: "values.yaml",
		Set: []string{"replicaCount=3"},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/deploy/apps/files", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{Email: "test@test.com"})
	w := httptest.NewRecorder()
	h.UpdateFile(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("UpdateFile() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeploymentFileHandler_UpdateFile_MissingFields(t *testing.T) {
	h := NewDeploymentFileHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	body, _ := json.Marshal(fileUpdateRequest{
		Provider: "ovh", Cluster: "apps-dev-1",
		// missing project_id, app_name, file
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/deploy/apps/files", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{Email: "test@test.com"})
	w := httptest.NewRecorder()
	h.UpdateFile(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("UpdateFile() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

// --- CreateFile tests ---

func TestDeploymentFileHandler_CreateFile_Unauthorized(t *testing.T) {
	h := NewDeploymentFileHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	body, _ := json.Marshal(fileCreateRequest{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "ja-platform", AppName: "cert-manager",
		File: "new.yaml", Content: "apiVersion: v1", Type: "resource",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps/files", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.CreateFile(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("CreateFile() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentFileHandler_CreateFile_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group string, cluster string) bool {
			return false
		},
	}
	h := NewDeploymentFileHandler(&MockDeploymentService{}, mockAuthz)

	body, _ := json.Marshal(fileCreateRequest{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "ja-platform", AppName: "cert-manager",
		File: "new.yaml", Content: "apiVersion: v1", Type: "resource",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploy/apps/files", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{Email: "test@test.com"})
	w := httptest.NewRecorder()
	h.CreateFile(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("CreateFile() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

// --- DeleteFiles tests ---

func TestDeploymentFileHandler_DeleteFiles_Unauthorized(t *testing.T) {
	h := NewDeploymentFileHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	body, _ := json.Marshal(fileDeleteRequest{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "ja-platform", AppName: "cert-manager",
		Files: []string{"old.yaml"},
	})
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/deploy/apps/files", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.DeleteFiles(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("DeleteFiles() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeploymentFileHandler_DeleteFiles_MissingFiles(t *testing.T) {
	h := NewDeploymentFileHandler(&MockDeploymentService{}, &MockAuthorizationService{})

	body, _ := json.Marshal(fileDeleteRequest{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "ja-platform", AppName: "cert-manager",
		// missing files array
	})
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/deploy/apps/files", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{Email: "test@test.com"})
	w := httptest.NewRecorder()
	h.DeleteFiles(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("DeleteFiles() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestDeploymentFileHandler_DeleteFiles_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanWriteToClusterFunc: func(user *middleware.User, group string, cluster string) bool {
			return false
		},
	}
	h := NewDeploymentFileHandler(&MockDeploymentService{}, mockAuthz)

	body, _ := json.Marshal(fileDeleteRequest{
		Provider: "ovh", Cluster: "apps-dev-1", ProjectID: "ja-platform", AppName: "cert-manager",
		Files: []string{"old.yaml"},
	})
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/deploy/apps/files", bytes.NewReader(body))
	req = addUserToContext(req, &middleware.User{Email: "test@test.com"})
	w := httptest.NewRecorder()
	h.DeleteFiles(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("DeleteFiles() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}
