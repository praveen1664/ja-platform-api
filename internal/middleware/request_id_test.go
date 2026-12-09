package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestID(t *testing.T) {
	tests := []struct {
		name            string
		headerRequestID string
		wantGenerated   bool
	}{
		{
			name:            "no request ID provided",
			headerRequestID: "",
			wantGenerated:   true,
		},
		{
			name:            "request ID provided",
			headerRequestID: "test-request-id-123",
			wantGenerated:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedRequestID string
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				capturedRequestID = GetRequestID(r.Context())
				w.WriteHeader(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
			if tt.headerRequestID != "" {
				req.Header.Set("X-Request-ID", tt.headerRequestID)
			}
			w := httptest.NewRecorder()

			// Wrap handler with RequestID middleware
			RequestID(handler).ServeHTTP(w, req)

			// Check response header
			responseID := w.Header().Get("X-Request-ID")
			if responseID == "" {
				t.Error("RequestID() did not set X-Request-ID header in response")
			}

			// Check context value
			if capturedRequestID == "" {
				t.Error("RequestID() did not set request ID in context")
			}

			// Verify request ID matches expectations
			if tt.wantGenerated {
				if responseID == tt.headerRequestID {
					t.Error("RequestID() should have generated a new ID but used provided one")
				}
			} else {
				if responseID != tt.headerRequestID {
					t.Errorf("RequestID() response ID = %v, want %v", responseID, tt.headerRequestID)
				}
				if capturedRequestID != tt.headerRequestID {
					t.Errorf("RequestID() context ID = %v, want %v", capturedRequestID, tt.headerRequestID)
				}
			}
		})
	}
}

func TestGetRequestID_NoID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	requestID := GetRequestID(req.Context())

	if requestID != "" {
		t.Errorf("GetRequestID() with empty context = %v, want empty string", requestID)
	}
}

func TestGetRequestID_WithID(t *testing.T) {
	var capturedRequestID string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedRequestID = GetRequestID(r.Context())
	})

	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	req.Header.Set("X-Request-ID", "test-id-456")
	w := httptest.NewRecorder()

	RequestID(handler).ServeHTTP(w, req)

	if capturedRequestID != "test-id-456" {
		t.Errorf("GetRequestID() = %v, want %v", capturedRequestID, "test-id-456")
	}
}
