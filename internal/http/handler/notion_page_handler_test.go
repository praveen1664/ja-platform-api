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

// MockNotionService implements service.NotionServiceInterface for testing.
type MockNotionService struct {
	GetPageFunc func(ctx context.Context, pageURL string) (*service.NotionPage, error)
}

func (m *MockNotionService) GetPage(ctx context.Context, pageURL string) (*service.NotionPage, error) {
	if m.GetPageFunc != nil {
		return m.GetPageFunc(ctx, pageURL)
	}
	return nil, errors.New("not implemented")
}

var notionPageTestUser = &middleware.User{
	Subject: "user1",
	Email:   "admin@test.com",
	Groups:  []string{"role_ja_platform_devops"},
}

const testNotionPageURL = "https://www.notion.so/example-workspace/Example-Page-Title-00000000000000000000000000000000"

func TestNotionPageHandler_GetPage_Success(t *testing.T) {
	mockService := &MockNotionService{
		GetPageFunc: func(_ context.Context, pageURL string) (*service.NotionPage, error) {
			return &service.NotionPage{URL: pageURL, PageID: "00000000-0000-0000-0000-000000000000", Text: "Page body text"}, nil
		},
	}
	handler := NewNotionPageHandler(mockService)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/notion-pages?url="+testNotionPageURL, http.NoBody)
	req = addUserToContext(req, notionPageTestUser)
	w := httptest.NewRecorder()
	handler.GetPage(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var wrapper struct {
		Data notionPageResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &wrapper); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	resp := wrapper.Data
	if resp.Text != "Page body text" {
		t.Errorf("Text = %q, want %q", resp.Text, "Page body text")
	}
	if resp.PageID != "00000000-0000-0000-0000-000000000000" {
		t.Errorf("PageID = %q, want %q", resp.PageID, "00000000-0000-0000-0000-000000000000")
	}
}

func TestNotionPageHandler_GetPage_Unauthenticated(t *testing.T) {
	handler := NewNotionPageHandler(&MockNotionService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/notion-pages?url="+testNotionPageURL, http.NoBody)
	w := httptest.NewRecorder()
	handler.GetPage(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestNotionPageHandler_GetPage_MissingURL(t *testing.T) {
	handler := NewNotionPageHandler(&MockNotionService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/notion-pages", http.NoBody)
	req = addUserToContext(req, notionPageTestUser)
	w := httptest.NewRecorder()
	handler.GetPage(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestNotionPageHandler_GetPage_InvalidURL(t *testing.T) {
	mockService := &MockNotionService{
		GetPageFunc: func(_ context.Context, _ string) (*service.NotionPage, error) {
			return nil, service.ErrInvalidPageURL
		},
	}
	handler := NewNotionPageHandler(mockService)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/notion-pages?url=not-a-notion-url", http.NoBody)
	req = addUserToContext(req, notionPageTestUser)
	w := httptest.NewRecorder()
	handler.GetPage(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestNotionPageHandler_GetPage_NotFound(t *testing.T) {
	mockService := &MockNotionService{
		GetPageFunc: func(_ context.Context, _ string) (*service.NotionPage, error) {
			return nil, &service.NotionAPIError{StatusCode: http.StatusNotFound, Body: "object_not_found"}
		},
	}
	handler := NewNotionPageHandler(mockService)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/notion-pages?url="+testNotionPageURL, http.NoBody)
	req = addUserToContext(req, notionPageTestUser)
	w := httptest.NewRecorder()
	handler.GetPage(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestNotionPageHandler_GetPage_InternalError(t *testing.T) {
	mockService := &MockNotionService{
		GetPageFunc: func(_ context.Context, _ string) (*service.NotionPage, error) {
			return nil, errors.New("boom")
		},
	}
	handler := NewNotionPageHandler(mockService)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/notion-pages?url="+testNotionPageURL, http.NoBody)
	req = addUserToContext(req, notionPageTestUser)
	w := httptest.NewRecorder()
	handler.GetPage(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestNotionPageHandler_NilService(t *testing.T) {
	handler := NewNotionPageHandler(nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/notion-pages?url="+testNotionPageURL, http.NoBody)
	req = addUserToContext(req, notionPageTestUser)
	w := httptest.NewRecorder()
	handler.GetPage(w, req)

	if w.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501, got %d", w.Code)
	}
}
