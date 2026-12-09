package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// MockDiagnosticsService mocks DiagnosticsServiceInterface.
type MockDiagnosticsService struct {
	PodsFunc     func(ctx context.Context, input service.PodListInput) (*service.PodListOutput, error)
	LogsFunc     func(ctx context.Context, input service.LogsInput) (*service.LogsOutput, error)
	EventsFunc   func(ctx context.Context, input service.EventsInput) (*service.EventsOutput, error)
	DescribeFunc func(ctx context.Context, input service.DescribeInput) (*service.DescribeOutput, error)
}

func (m *MockDiagnosticsService) SearchPods(_ context.Context, _, _, _ string) ([]service.PodSearchResult, []service.PodSearchError, error) {
	return nil, nil, nil
}

func (m *MockDiagnosticsService) Pods(ctx context.Context, input service.PodListInput) (*service.PodListOutput, error) {
	if m.PodsFunc != nil {
		return m.PodsFunc(ctx, input)
	}
	return &service.PodListOutput{Pods: []service.PodInfo{}, Total: 0}, nil
}

func (m *MockDiagnosticsService) Logs(ctx context.Context, input service.LogsInput) (*service.LogsOutput, error) {
	if m.LogsFunc != nil {
		return m.LogsFunc(ctx, input)
	}
	return &service.LogsOutput{Lines: []string{}}, nil
}

func (m *MockDiagnosticsService) Events(ctx context.Context, input service.EventsInput) (*service.EventsOutput, error) {
	if m.EventsFunc != nil {
		return m.EventsFunc(ctx, input)
	}
	return &service.EventsOutput{Events: []service.EventInfo{}, Total: 0}, nil
}

func (m *MockDiagnosticsService) Describe(ctx context.Context, input service.DescribeInput) (*service.DescribeOutput, error) {
	if m.DescribeFunc != nil {
		return m.DescribeFunc(ctx, input)
	}
	return &service.DescribeOutput{PodDetail: &service.PodDetail{}}, nil
}

func TestDiagnosticsHandler_NilService(t *testing.T) {
	h := NewDiagnosticsHandler(nil, &MockAuthorizationService{})

	endpoints := []struct {
		name string
		path string
		fn   func(http.ResponseWriter, *http.Request)
	}{
		{"Pods", "/api/v1/deploy/apps/pods", h.Pods},
		{"Events", "/api/v1/deploy/apps/events", h.Events},
		{"Describe", "/api/v1/deploy/apps/describe", h.Describe},
		{"Logs", "/api/v1/deploy/apps/logs", h.Logs},
	}

	for _, ep := range endpoints {
		t.Run(ep.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, ep.path, http.NoBody)
			w := httptest.NewRecorder()
			ep.fn(w, req)

			if w.Code != http.StatusNotImplemented {
				t.Errorf("%s() status = %d, want %d", ep.name, w.Code, http.StatusNotImplemented)
			}
		})
	}
}

func TestDiagnosticsHandler_Pods_MissingParams(t *testing.T) {
	h := NewDiagnosticsHandler(&MockDiagnosticsService{}, &MockAuthorizationService{})

	// Missing app_name
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/pods?provider=aws&cluster=apps-dev-1&project_id=ja-testing", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Pods(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Pods() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestDiagnosticsHandler_Pods_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}
	h := NewDiagnosticsHandler(&MockDiagnosticsService{}, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/pods?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()
	h.Pods(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Pods() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDiagnosticsHandler_Pods_Success(t *testing.T) {
	mockSvc := &MockDiagnosticsService{
		PodsFunc: func(ctx context.Context, input service.PodListInput) (*service.PodListOutput, error) {
			return &service.PodListOutput{
				Pods: []service.PodInfo{
					{Name: "echo-abc-123", Namespace: "ja-testing", Status: "Running", Ready: "1/1", Restarts: 0, Age: "2d"},
				},
				Total: 1,
			}, nil
		},
	}
	h := NewDiagnosticsHandler(mockSvc, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/pods?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Pods(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Pods() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDiagnosticsHandler_Events_Success(t *testing.T) {
	mockSvc := &MockDiagnosticsService{
		EventsFunc: func(ctx context.Context, input service.EventsInput) (*service.EventsOutput, error) {
			return &service.EventsOutput{
				Events: []service.EventInfo{
					{Type: "Normal", Reason: "Scheduled", Object: "Pod/echo-abc-123", Message: "assigned to node"},
				},
				Total: 1,
			}, nil
		},
	}
	h := NewDiagnosticsHandler(mockSvc, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/events?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Events(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Events() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDiagnosticsHandler_Describe_Success(t *testing.T) {
	mockSvc := &MockDiagnosticsService{
		DescribeFunc: func(ctx context.Context, input service.DescribeInput) (*service.DescribeOutput, error) {
			return &service.DescribeOutput{
				PodDetail: &service.PodDetail{
					Name:      "echo-abc-123",
					Namespace: "ja-testing",
					Status:    "Running",
				},
			}, nil
		},
	}
	h := NewDiagnosticsHandler(mockSvc, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/describe?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo&pod=echo-abc-123", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Describe(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Describe() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDiagnosticsHandler_Logs_Success(t *testing.T) {
	mockSvc := &MockDiagnosticsService{
		LogsFunc: func(ctx context.Context, input service.LogsInput) (*service.LogsOutput, error) {
			return &service.LogsOutput{
				Lines: []string{"line1", "line2"},
			}, nil
		},
	}
	h := NewDiagnosticsHandler(mockSvc, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/logs?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo&pod=echo-abc123", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Logs(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Logs() status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDiagnosticsHandler_Logs_Forbidden(t *testing.T) {
	mockAuthz := &MockAuthorizationService{
		CanReadLogsFunc: func(user *middleware.User, group, cluster string) bool {
			return false
		},
	}
	h := NewDiagnosticsHandler(&MockDiagnosticsService{}, mockAuthz)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/logs?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo&pod=echo-abc123", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "intern@example.com",
		Groups:  []string{"role_ja_intern"},
	})
	w := httptest.NewRecorder()
	h.Logs(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Logs() status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDiagnosticsHandler_Logs_InvalidTailLines(t *testing.T) {
	h := NewDiagnosticsHandler(&MockDiagnosticsService{}, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/logs?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo&pod=echo-abc123&tail_lines=abc", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Logs(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Logs() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestDiagnosticsHandler_Logs_Follow_SSE(t *testing.T) {
	mockSvc := &MockDiagnosticsService{
		LogsFunc: func(ctx context.Context, input service.LogsInput) (*service.LogsOutput, error) {
			if !input.Follow {
				t.Error("expected Follow=true")
			}
			return &service.LogsOutput{
				Stream: io.NopCloser(strings.NewReader("log line 1\nlog line 2\n")),
			}, nil
		},
	}
	h := NewDiagnosticsHandler(mockSvc, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/logs?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo&pod=echo-abc123&follow=true", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Logs(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Logs() status = %d, want %d", w.Code, http.StatusOK)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}
	body := w.Body.String()
	if !strings.Contains(body, "data: log line 1") {
		t.Errorf("response body missing SSE data, got: %s", body)
	}
}

func TestDiagnosticsHandler_Pods_ServiceError(t *testing.T) {
	mockSvc := &MockDiagnosticsService{
		PodsFunc: func(ctx context.Context, input service.PodListInput) (*service.PodListOutput, error) {
			return nil, errors.New("cluster unreachable")
		},
	}
	h := NewDiagnosticsHandler(mockSvc, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/pods?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Pods(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Pods() status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestDiagnosticsHandler_Pods_Unauthorized(t *testing.T) {
	h := NewDiagnosticsHandler(&MockDiagnosticsService{}, &MockAuthorizationService{})

	// No user in context
	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/pods?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	w := httptest.NewRecorder()
	h.Pods(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Pods() status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDiagnosticsHandler_RegisterRoutes(t *testing.T) {
	h := NewDiagnosticsHandler(nil, &MockAuthorizationService{})
	mux := http.NewServeMux()
	// Should not panic
	h.RegisterRoutes(mux)
}

func TestDiagnosticsHandler_Describe_ServiceError(t *testing.T) {
	mockSvc := &MockDiagnosticsService{
		DescribeFunc: func(ctx context.Context, input service.DescribeInput) (*service.DescribeOutput, error) {
			return nil, errors.New("pod not found")
		},
	}
	h := NewDiagnosticsHandler(mockSvc, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/describe?provider=aws&cluster=apps-dev-1&project_id=ja-testing&app_name=echo", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Describe(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Describe() status = %d, want %d", w.Code, http.StatusInternalServerError)
	}

	var errResp map[string]string
	_ = json.NewDecoder(w.Body).Decode(&errResp)
	if errResp["message"] != "pod not found" {
		t.Errorf("error message = %q, want %q", errResp["message"], "pod not found")
	}
}

func TestDiagnosticsHandler_Pods_AmbiguousApp(t *testing.T) {
	mockSvc := &MockDiagnosticsService{
		PodsFunc: func(ctx context.Context, input service.PodListInput) (*service.PodListOutput, error) {
			return nil, errors.New(`ambiguous: 3 applications match "backend" on cluster "eks-jatproj81-apps-dev-euwe1-1": [apps-dev-1-nmipmd01-backend-a apps-dev-1-nmipmd01-backend-b apps-dev-1-nmipmd01-backend-c]`)
		},
	}
	h := NewDiagnosticsHandler(mockSvc, &MockAuthorizationService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/deploy/apps/pods?provider=aws&cluster=apps-dev-1&project_id=advancetechie1-pm-dash&app_name=backend", http.NoBody)
	req = addUserToContext(req, &middleware.User{
		Subject: "user1",
		Email:   "dev@example.com",
		Groups:  []string{"role_ja_devops"},
	})
	w := httptest.NewRecorder()
	h.Pods(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Pods() status = %d, want %d (ambiguous app should be 400 not 500)", w.Code, http.StatusBadRequest)
	}

	var errResp map[string]string
	_ = json.NewDecoder(w.Body).Decode(&errResp)
	if errResp["error"] != "bad_request" {
		t.Errorf("error code = %q, want %q", errResp["error"], "bad_request")
	}
	if !strings.Contains(errResp["message"], "ambiguous") {
		t.Errorf("error message = %q, want containing 'ambiguous'", errResp["message"])
	}
}

func TestWriteDiagnosticsError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"not found", errors.New("no application found matching foo"), http.StatusNotFound, "not_found"},
		{"ambiguous is bad request", errors.New("ambiguous: 2 applications match"), http.StatusBadRequest, "bad_request"},
		{"unknown is internal error", errors.New("cluster unreachable"), http.StatusInternalServerError, "internal_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeDiagnosticsError(w, tt.err)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}

			var resp map[string]string
			if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if resp["error"] != tt.wantCode {
				t.Errorf("error code = %q, want %q", resp["error"], tt.wantCode)
			}
			if resp["message"] != tt.err.Error() {
				t.Errorf("message = %q, want %q", resp["message"], tt.err.Error())
			}
		})
	}
}

func TestDenyClusterAccess(t *testing.T) {
	tests := []struct {
		name        string
		action      string
		wantMessage string
	}{
		{"view pods", "view pods", "you don't have permission to view pods in this project/cluster"},
		{"view events", "view events", "you don't have permission to view events in this project/cluster"},
		{"describe pods", "describe pods", "you don't have permission to describe pods in this project/cluster"},
		{"read logs", "read logs", "you don't have permission to read logs in this project/cluster"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			denyClusterAccess(w, &middleware.User{Email: "dev@example.com"}, "ja-testing", "apps-dev-1", tt.action)

			if w.Code != http.StatusForbidden {
				t.Errorf("status = %d, want %d", w.Code, http.StatusForbidden)
			}

			var resp map[string]string
			if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if resp["error"] != "Forbidden" {
				t.Errorf("error code = %q, want %q", resp["error"], "Forbidden")
			}
			if resp["message"] != tt.wantMessage {
				t.Errorf("message = %q, want %q", resp["message"], tt.wantMessage)
			}
		})
	}
}
