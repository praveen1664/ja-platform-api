package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/justadvancetechnology/ja-platform-api/internal/auth"
)

// useTemporaryHome sets HOME to a temp directory so token config files
// are isolated from the real filesystem.
func useTemporaryHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
}

func writeJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Fatalf("failed to encode JSON: %v", err)
	}
}

func readJSON(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode JSON body: %v", err)
	}
	return body
}

func TestMakeHandlerGET(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Query().Get("group") != "ja" {
			t.Errorf("expected group=ja, got %q", r.URL.Query().Get("group"))
		}
		if r.Header.Get("Authorization") == "" {
			t.Error("expected Authorization header to be set")
		}

		writeJSON(t, w, map[string]any{"data": map[string]any{"projects": []any{}, "total": 0}})
	}))
	defer ts.Close()

	info := operationInfo{
		Method:      "GET",
		PathPattern: "/api/v1/projects",
		QueryParams: []string{"group"},
	}

	tokens := &tokenConfig{AccessToken: "test-access", IDToken: "test-id"}
	handler := makeHandler(info, ts.URL, tokens, ts.Client())

	req := mcp.CallToolRequest{}
	req.Params.Name = "list-projects"
	req.Params.Arguments = map[string]any{"group": "ja"}

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("handler returned error: %v", result.Content)
	}
}

func TestMakeHandlerPOSTBody(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("expected Content-Type application/json, got %q", r.Header.Get("Content-Type"))
		}

		body := readJSON(t, r)
		if body["project"] != "test-project" {
			t.Errorf("expected project=test-project, got %v", body["project"])
		}

		writeJSON(t, w, map[string]any{"data": map[string]any{"pr_url": "https://github.com/test/pr/1"}})
	}))
	defer ts.Close()

	info := operationInfo{
		Method:      "POST",
		PathPattern: "/api/v1/argocd/projects",
		HasBody:     true,
	}

	tokens := &tokenConfig{AccessToken: "tok", IDToken: "id"}
	handler := makeHandler(info, ts.URL, tokens, ts.Client())

	req := mcp.CallToolRequest{}
	req.Params.Name = "create-argocd-project"
	req.Params.Arguments = map[string]any{
		"project":           "test-project",
		"app":               "test-app",
		"provider_clusters": []any{"aws_apps-dev-1"},
		"project_code":      "TEST123",
	}

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("handler returned error: %v", result.Content)
	}
}

func TestMakeHandlerPathParams(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/projects/my-project" {
			t.Errorf("expected path /api/v1/projects/my-project, got %s", r.URL.Path)
		}
		writeJSON(t, w, map[string]any{"data": map[string]any{"id": "my-project"}})
	}))
	defer ts.Close()

	info := operationInfo{
		Method:      "GET",
		PathPattern: "/api/v1/projects/{id}",
		PathParams:  []string{"id"},
	}

	tokens := &tokenConfig{AccessToken: "tok", IDToken: "id"}
	handler := makeHandler(info, ts.URL, tokens, ts.Client())

	req := mcp.CallToolRequest{}
	req.Params.Name = "get-project"
	req.Params.Arguments = map[string]any{"id": "my-project"}

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("handler returned error: %v", result.Content)
	}
}

func TestMakeHandlerAPIError(t *testing.T) {
	// Stub login to fail so 401 is returned as-is.
	orig := loginFunc
	loginFunc = func(string) (*tokenConfig, error) {
		return nil, errors.New("login disabled in test")
	}
	t.Cleanup(func() { loginFunc = orig })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(t, w, map[string]any{"error": "unauthorized"})
	}))
	defer ts.Close()

	info := operationInfo{
		Method:      "GET",
		PathPattern: "/api/v1/projects",
	}

	tokens := &tokenConfig{}
	handler := makeHandler(info, ts.URL, tokens, ts.Client())

	req := mcp.CallToolRequest{}
	req.Params.Name = "list-projects"
	req.Params.Arguments = map[string]any{}

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if !result.IsError {
		t.Error("expected error result for 401 response")
	}
}

func TestDoRequest_401_NoCachedTokens_FallsBackToLogin(t *testing.T) {
	useTemporaryHome(t)

	origRefresh := refreshFunc
	refreshFunc = func(string, string) (*tokenConfig, error) {
		t.Error("refreshFunc should not be called when there is no cached refresh token")
		return nil, errors.New("unexpected refresh call")
	}
	t.Cleanup(func() { refreshFunc = origRefresh })

	origLogin := loginFunc
	var loginCalled bool
	loginFunc = func(string) (*tokenConfig, error) {
		loginCalled = true
		return &tokenConfig{AccessToken: "login-at", IDToken: "login-it"}, nil
	}
	t.Cleanup(func() { loginFunc = origLogin })

	var calls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer login-at" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	req, err := http.NewRequest(http.MethodGet, ts.URL, http.NoBody)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	status, _, err := doRequest(ts.Client(), req, ts.URL, false)
	if err != nil {
		t.Fatalf("doRequest: %v", err)
	}
	if status != http.StatusOK {
		t.Errorf("status = %d, want 200", status)
	}
	if calls != 2 {
		t.Errorf("API called %d times, want 2 (initial 401 + retry)", calls)
	}
	if !loginCalled {
		t.Error("expected loginFunc to be called when no tokens are cached")
	}
}

func TestDoRequest_401_RefreshSucceeds_SkipsLogin(t *testing.T) {
	useTemporaryHome(t)

	if err := auth.SaveTokenConfig(&auth.TokenConfig{
		AccessToken:  "expired-at",
		IDToken:      "expired-it",
		RefreshToken: "valid-rt",
	}); err != nil {
		t.Fatalf("seed token config: %v", err)
	}

	origRefresh := refreshFunc
	var refreshCalled bool
	refreshFunc = func(_, refreshToken string) (*tokenConfig, error) {
		refreshCalled = true
		if refreshToken != "valid-rt" {
			t.Errorf("refreshToken = %q, want valid-rt", refreshToken)
		}
		return &tokenConfig{AccessToken: "refreshed-at", IDToken: "refreshed-it", RefreshToken: "refreshed-rt"}, nil
	}
	t.Cleanup(func() { refreshFunc = origRefresh })

	origLogin := loginFunc
	loginFunc = func(string) (*tokenConfig, error) {
		t.Error("loginFunc should not be called when refresh succeeds")
		return nil, errors.New("unexpected login call")
	}
	t.Cleanup(func() { loginFunc = origLogin })

	var calls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer refreshed-at" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	req, err := http.NewRequest(http.MethodGet, ts.URL, http.NoBody)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	status, _, err := doRequest(ts.Client(), req, ts.URL, false)
	if err != nil {
		t.Fatalf("doRequest: %v", err)
	}
	if status != http.StatusOK {
		t.Errorf("status = %d, want 200", status)
	}
	if calls != 2 {
		t.Errorf("API called %d times, want 2 (initial 401 + retry)", calls)
	}
	if !refreshCalled {
		t.Error("expected refreshFunc to be called")
	}
}

func TestDoRequest_401_RefreshFails_FallsBackToLogin(t *testing.T) {
	useTemporaryHome(t)

	if err := auth.SaveTokenConfig(&auth.TokenConfig{
		AccessToken:  "expired-at",
		IDToken:      "expired-it",
		RefreshToken: "dead-rt",
	}); err != nil {
		t.Fatalf("seed token config: %v", err)
	}

	origRefresh := refreshFunc
	refreshFunc = func(string, string) (*tokenConfig, error) {
		return nil, errors.New("refresh token rejected by provider")
	}
	t.Cleanup(func() { refreshFunc = origRefresh })

	origLogin := loginFunc
	var loginCalled bool
	loginFunc = func(string) (*tokenConfig, error) {
		loginCalled = true
		return &tokenConfig{AccessToken: "full-login-at", IDToken: "full-login-it"}, nil
	}
	t.Cleanup(func() { loginFunc = origLogin })

	var calls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer full-login-at" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	req, err := http.NewRequest(http.MethodGet, ts.URL, http.NoBody)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	status, _, err := doRequest(ts.Client(), req, ts.URL, false)
	if err != nil {
		t.Fatalf("doRequest: %v", err)
	}
	if status != http.StatusOK {
		t.Errorf("status = %d, want 200", status)
	}
	if calls != 2 {
		t.Errorf("API called %d times, want 2 (initial 401 + retry after full login)", calls)
	}
	if !loginCalled {
		t.Error("expected loginFunc to be called as fallback")
	}
}

func TestMakeHandler204NoContent(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()

	info := operationInfo{
		Method:      "PUT",
		PathPattern: "/api/v1/k8s/apps",
	}

	tokens := &tokenConfig{AccessToken: "tok", IDToken: "id"}
	handler := makeHandler(info, ts.URL, tokens, ts.Client())

	req := mcp.CallToolRequest{}
	req.Params.Name = "update-k8s-app"
	req.Params.Arguments = map[string]any{}

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Error("expected success for 204")
	}
}

func TestMakeHandlerBodyExcludesParams(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readJSON(t, r)

		if _, ok := body["cluster"]; ok {
			t.Error("query param 'cluster' should not be in request body")
		}
		if body["title"] != "my title" {
			t.Errorf("expected body title='my title', got %v", body["title"])
		}

		writeJSON(t, w, map[string]any{"data": "ok"})
	}))
	defer ts.Close()

	info := operationInfo{
		Method:      "PUT",
		PathPattern: "/api/v1/k8s/apps",
		QueryParams: []string{"cluster"},
		HasBody:     true,
	}

	tokens := &tokenConfig{AccessToken: "tok", IDToken: "id"}
	handler := makeHandler(info, ts.URL, tokens, ts.Client())

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{
		"cluster": "apps-dev-1",
		"title":   "my title",
	}

	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("handler returned error: %v", result.Content)
	}
}

func TestMakeHandlerClientTypeHeader(t *testing.T) {
	var gotClientType string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotClientType = r.Header.Get("X-Client-Type")
		writeJSON(t, w, map[string]any{"data": map[string]any{}})
	}))
	defer ts.Close()

	info := operationInfo{
		Method:      "GET",
		PathPattern: "/api/v1/projects",
	}

	tokens := &tokenConfig{AccessToken: "tok", IDToken: "id"}
	handler := makeHandler(info, ts.URL, tokens, ts.Client())

	req := mcp.CallToolRequest{}
	req.Params.Name = "list-projects"
	req.Params.Arguments = map[string]any{}

	_, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}

	if gotClientType != "mcp" {
		t.Errorf("X-Client-Type = %q, want %q", gotClientType, "mcp")
	}
}
