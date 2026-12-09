package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDocsHandler_ServeOpenAPISpec(t *testing.T) {
	specContent := []byte("openapi: 3.0.0\ninfo:\n  title: Test API")
	handler := NewDocsHandler(specContent)

	req := httptest.NewRequest(http.MethodGet, "/openapi.yaml", http.NoBody)
	w := httptest.NewRecorder()

	handler.ServeOpenAPISpec(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ServeOpenAPISpec() status = %v, want %v", w.Code, http.StatusOK)
	}

	if contentType := w.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("ServeOpenAPISpec() Content-Type = %v, want application/json", contentType)
	}

	if w.Body.String() != string(specContent) {
		t.Errorf("ServeOpenAPISpec() body = %v, want %v", w.Body.String(), string(specContent))
	}
}

func TestDocsHandler_ServeSwaggerUI(t *testing.T) {
	handler := NewDocsHandler([]byte{})

	req := httptest.NewRequest(http.MethodGet, "/docs", http.NoBody)
	w := httptest.NewRecorder()

	handler.ServeSwaggerUI(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ServeSwaggerUI() status = %v, want %v", w.Code, http.StatusOK)
	}

	if contentType := w.Header().Get("Content-Type"); contentType != "text/html; charset=utf-8" {
		t.Errorf("ServeSwaggerUI() Content-Type = %v, want text/html; charset=utf-8", contentType)
	}

	body := w.Body.String()
	expectedElements := []string{
		"<!doctype html>",
		"swagger-ui",
		"/openapi.yaml",
		"SwaggerUIBundle",
	}

	for _, elem := range expectedElements {
		if !strings.Contains(body, elem) {
			t.Errorf("ServeSwaggerUI() body missing expected element: %v", elem)
		}
	}
}

func TestDocsHandler_ServeAPIInfo(t *testing.T) {
	handler := NewDocsHandler([]byte{})

	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	handler.ServeAPIInfo(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ServeAPIInfo() status = %v, want %v", w.Code, http.StatusOK)
	}

	if contentType := w.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("ServeAPIInfo() Content-Type = %v, want application/json", contentType)
	}

	body := w.Body.String()
	expectedElements := []string{
		"ja-platform-api",
		"1.0.0",
		"/openapi.yaml",
		"/docs",
		"/api/v1/infra/schemas",
	}

	for _, elem := range expectedElements {
		if !strings.Contains(body, elem) {
			t.Errorf("ServeAPIInfo() body missing expected element: %v", elem)
		}
	}
}

func TestNewDocsHandler(t *testing.T) {
	spec := []byte("test spec")
	handler := NewDocsHandler(spec)

	if handler == nil {
		t.Fatal("NewDocsHandler() returned nil")
	}

	if !bytes.Equal(handler.openAPISpec, spec) {
		t.Errorf("NewDocsHandler() spec = %v, want %v", string(handler.openAPISpec), string(spec))
	}
}

func TestDocsHandler_ServeOpenAPISpec_EmptySpec(t *testing.T) {
	handler := NewDocsHandler([]byte{})

	req := httptest.NewRequest(http.MethodGet, "/openapi.yaml", http.NoBody)
	w := httptest.NewRecorder()

	handler.ServeOpenAPISpec(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ServeOpenAPISpec() status = %v, want %v", w.Code, http.StatusOK)
	}

	if w.Body.Len() != 0 {
		t.Errorf("ServeOpenAPISpec() body length = %v, want 0", w.Body.Len())
	}
}
