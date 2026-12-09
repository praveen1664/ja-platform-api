package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORS(t *testing.T) {
	tests := []struct {
		name             string
		method           string
		wantStatus       int
		wantAllowOrigin  string
		wantAllowMethods string
		wantAllowHeaders string
		wantNextCalled   bool
	}{
		{
			name:             "OPTIONS request returns 204 and doesn't call next handler",
			method:           http.MethodOptions,
			wantStatus:       http.StatusNoContent,
			wantAllowOrigin:  "*",
			wantAllowMethods: "GET, POST, PUT, DELETE, OPTIONS",
			wantAllowHeaders: "Content-Type, Authorization, X-Request-ID, X-Client-Type",
			wantNextCalled:   false,
		},
		{
			name:             "GET request sets CORS headers and calls next handler",
			method:           http.MethodGet,
			wantStatus:       http.StatusOK,
			wantAllowOrigin:  "*",
			wantAllowMethods: "GET, POST, PUT, DELETE, OPTIONS",
			wantAllowHeaders: "Content-Type, Authorization, X-Request-ID, X-Client-Type",
			wantNextCalled:   true,
		},
		{
			name:             "POST request sets CORS headers and calls next handler",
			method:           http.MethodPost,
			wantStatus:       http.StatusOK,
			wantAllowOrigin:  "*",
			wantAllowMethods: "GET, POST, PUT, DELETE, OPTIONS",
			wantAllowHeaders: "Content-Type, Authorization, X-Request-ID, X-Client-Type",
			wantNextCalled:   true,
		},
		{
			name:             "PUT request sets CORS headers and calls next handler",
			method:           http.MethodPut,
			wantStatus:       http.StatusOK,
			wantAllowOrigin:  "*",
			wantAllowMethods: "GET, POST, PUT, DELETE, OPTIONS",
			wantAllowHeaders: "Content-Type, Authorization, X-Request-ID, X-Client-Type",
			wantNextCalled:   true,
		},
		{
			name:             "DELETE request sets CORS headers and calls next handler",
			method:           http.MethodDelete,
			wantStatus:       http.StatusOK,
			wantAllowOrigin:  "*",
			wantAllowMethods: "GET, POST, PUT, DELETE, OPTIONS",
			wantAllowHeaders: "Content-Type, Authorization, X-Request-ID, X-Client-Type",
			wantNextCalled:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Track if next handler was called
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusOK)
			})

			// Create test request
			req := httptest.NewRequest(tt.method, "/test", http.NoBody)
			rec := httptest.NewRecorder()

			// Apply CORS middleware
			handler := CORS(next)
			handler.ServeHTTP(rec, req)

			// Check status code
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			// Check CORS headers
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tt.wantAllowOrigin {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tt.wantAllowOrigin)
			}
			if got := rec.Header().Get("Access-Control-Allow-Methods"); got != tt.wantAllowMethods {
				t.Errorf("Access-Control-Allow-Methods = %q, want %q", got, tt.wantAllowMethods)
			}
			if got := rec.Header().Get("Access-Control-Allow-Headers"); got != tt.wantAllowHeaders {
				t.Errorf("Access-Control-Allow-Headers = %q, want %q", got, tt.wantAllowHeaders)
			}

			// Check if next handler was called
			if nextCalled != tt.wantNextCalled {
				t.Errorf("next handler called = %v, want %v", nextCalled, tt.wantNextCalled)
			}
		})
	}
}

func TestCORS_MaxAge(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodOptions, "/test", http.NoBody)
	rec := httptest.NewRecorder()

	handler := CORS(next)
	handler.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Max-Age"); got != "86400" {
		t.Errorf("Access-Control-Max-Age = %q, want %q", got, "86400")
	}
}
