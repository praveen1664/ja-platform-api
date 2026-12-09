package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthHandler_ServeHTTP(t *testing.T) {
	tests := []struct {
		name             string
		method           string
		wantStatus       int
		wantBodyContains string
	}{
		{
			name:             "GET request returns OK",
			method:           "GET",
			wantStatus:       http.StatusOK,
			wantBodyContains: "OK",
		},
		{
			name:             "HEAD request returns OK status",
			method:           "HEAD",
			wantStatus:       http.StatusOK,
			wantBodyContains: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewHealthHandler()

			req := httptest.NewRequest(tt.method, "/health", http.NoBody)
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("ServeHTTP() status = %v, want %v", w.Code, tt.wantStatus)
			}

			if tt.wantBodyContains != "" && !strings.Contains(w.Body.String(), tt.wantBodyContains) {
				t.Errorf("ServeHTTP() body = %v, want to contain %v", w.Body.String(), tt.wantBodyContains)
			}
		})
	}
}

func TestNewHealthHandler(t *testing.T) {
	handler := NewHealthHandler()
	if handler == nil {
		t.Error("NewHealthHandler() returned nil")
	}
}
