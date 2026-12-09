package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// MockPullRequestService implements PullRequestServiceInterface for testing.
type MockPullRequestService struct {
	ListPullRequestsFunc     func(ctx context.Context, input service.ListPullRequestsInput) ([]service.PullRequestStatus, error)
	GetPullRequestStatusFunc func(ctx context.Context, input service.GetPullRequestStatusInput) (*service.PullRequestStatus, error)
	MarkPullRequestReadyFunc func(ctx context.Context, input service.MarkPullRequestReadyInput) (*service.PullRequestStatus, error)
}

func (m *MockPullRequestService) ListPullRequests(ctx context.Context, input service.ListPullRequestsInput) ([]service.PullRequestStatus, error) {
	if m.ListPullRequestsFunc != nil {
		return m.ListPullRequestsFunc(ctx, input)
	}
	return nil, errors.New("not implemented")
}

func (m *MockPullRequestService) GetPullRequestStatus(ctx context.Context, input service.GetPullRequestStatusInput) (*service.PullRequestStatus, error) {
	if m.GetPullRequestStatusFunc != nil {
		return m.GetPullRequestStatusFunc(ctx, input)
	}
	return nil, errors.New("not implemented")
}

func (m *MockPullRequestService) MarkPullRequestReady(ctx context.Context, input service.MarkPullRequestReadyInput) (*service.PullRequestStatus, error) {
	if m.MarkPullRequestReadyFunc != nil {
		return m.MarkPullRequestReadyFunc(ctx, input)
	}
	return nil, nil
}

var prTestUser = &middleware.User{
	Subject: "user1",
	Email:   "admin@test.com",
	Groups:  []string{"role_ja_platform_devops"},
}

func TestPullRequestHandler_ListPullRequests_Success(t *testing.T) {
	mockService := &MockPullRequestService{
		ListPullRequestsFunc: func(ctx context.Context, input service.ListPullRequestsInput) ([]service.PullRequestStatus, error) {
			return []service.PullRequestStatus{
				{
					Number:    1,
					Title:     "Test PR",
					URL:       "https://github.com/org/repo/pull/1",
					State:     "open",
					UpdatedAt: time.Now(),
				},
			}, nil
		},
	}
	handler := NewPullRequestMonitorHandler(mockService, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests", http.NoBody)
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.ListPullRequests(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestPullRequestHandler_ListPullRequests_Unauthenticated(t *testing.T) {
	handler := NewPullRequestMonitorHandler(&MockPullRequestService{}, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests", http.NoBody)
	// No user context
	w := httptest.NewRecorder()
	handler.ListPullRequests(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestPullRequestHandler_ListPullRequests_ForbiddenGroup(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadAnyProjectInGroupFunc: func(user *middleware.User, group string) bool {
			return false
		},
	}
	handler := NewPullRequestMonitorHandler(&MockPullRequestService{}, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests?group=alpha", http.NoBody)
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.ListPullRequests(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestPullRequestHandler_ListPullRequests_WithFilters(t *testing.T) {
	mockService := &MockPullRequestService{
		ListPullRequestsFunc: func(ctx context.Context, input service.ListPullRequestsInput) ([]service.PullRequestStatus, error) {
			if input.Group != "ja" {
				t.Errorf("expected group 'ja', got %q", input.Group)
			}
			if input.State != "closed" {
				t.Errorf("expected state 'closed', got %q", input.State)
			}
			return []service.PullRequestStatus{}, nil
		},
	}
	handler := NewPullRequestMonitorHandler(mockService, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests?group=ja&state=closed", http.NoBody)
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.ListPullRequests(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestPullRequestHandler_ListPullRequests_Error(t *testing.T) {
	mockService := &MockPullRequestService{
		ListPullRequestsFunc: func(ctx context.Context, input service.ListPullRequestsInput) ([]service.PullRequestStatus, error) {
			return nil, errors.New("github error")
		},
	}
	handler := NewPullRequestMonitorHandler(mockService, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests", http.NoBody)
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.ListPullRequests(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestPullRequestHandler_GetPullRequestStatus_Success(t *testing.T) {
	mockService := &MockPullRequestService{
		GetPullRequestStatusFunc: func(ctx context.Context, input service.GetPullRequestStatusInput) (*service.PullRequestStatus, error) {
			return &service.PullRequestStatus{
				Number: input.Number,
				Title:  "Test PR",
				State:  "open",
			}, nil
		},
	}
	handler := NewPullRequestMonitorHandler(mockService, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests/42", http.NoBody)
	req.SetPathValue("number", "42")
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.GetPullRequestStatus(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestPullRequestHandler_GetPullRequestStatus_Unauthenticated(t *testing.T) {
	handler := NewPullRequestMonitorHandler(nil, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests/42", http.NoBody)
	req.SetPathValue("number", "42")
	// No user context
	w := httptest.NewRecorder()
	handler.GetPullRequestStatus(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestPullRequestHandler_GetPullRequestStatus_MissingNumber(t *testing.T) {
	handler := NewPullRequestMonitorHandler(nil, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests/", http.NoBody)
	req.SetPathValue("number", "")
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.GetPullRequestStatus(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestPullRequestHandler_GetPullRequestStatus_InvalidNumber(t *testing.T) {
	handler := NewPullRequestMonitorHandler(nil, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests/abc", http.NoBody)
	req.SetPathValue("number", "abc")
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.GetPullRequestStatus(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestPullRequestHandler_GetPullRequestStatus_Error(t *testing.T) {
	mockService := &MockPullRequestService{
		GetPullRequestStatusFunc: func(ctx context.Context, input service.GetPullRequestStatusInput) (*service.PullRequestStatus, error) {
			return nil, errors.New("github error")
		},
	}
	handler := NewPullRequestMonitorHandler(mockService, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pull-requests/42", http.NoBody)
	req.SetPathValue("number", "42")
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.GetPullRequestStatus(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestMarkPullRequestReady_Success(t *testing.T) {
	mockService := &MockPullRequestService{
		MarkPullRequestReadyFunc: func(ctx context.Context, input service.MarkPullRequestReadyInput) (*service.PullRequestStatus, error) {
			return &service.PullRequestStatus{
				Number: input.Number,
				Title:  "Test PR",
				State:  "open",
				Draft:  false,
			}, nil
		},
	}
	handler := NewPullRequestMonitorHandler(mockService, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/pull-requests/42/ready", http.NoBody)
	req.SetPathValue("number", "42")
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.MarkPullRequestReady(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestMarkPullRequestReady_Unauthenticated(t *testing.T) {
	handler := NewPullRequestMonitorHandler(nil, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/pull-requests/42/ready", http.NoBody)
	req.SetPathValue("number", "42")
	// No user context
	w := httptest.NewRecorder()
	handler.MarkPullRequestReady(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestMarkPullRequestReady_InvalidNumber(t *testing.T) {
	handler := NewPullRequestMonitorHandler(nil, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/pull-requests/abc/ready", http.NoBody)
	req.SetPathValue("number", "abc")
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.MarkPullRequestReady(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestMarkPullRequestReady_ServiceError(t *testing.T) {
	mockService := &MockPullRequestService{
		MarkPullRequestReadyFunc: func(ctx context.Context, input service.MarkPullRequestReadyInput) (*service.PullRequestStatus, error) {
			return nil, errors.New("github error")
		},
	}
	handler := NewPullRequestMonitorHandler(mockService, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/pull-requests/42/ready", http.NoBody)
	req.SetPathValue("number", "42")
	req = addUserToContext(req, prTestUser)
	w := httptest.NewRecorder()
	handler.MarkPullRequestReady(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}
