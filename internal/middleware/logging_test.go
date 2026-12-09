package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func TestLogging(t *testing.T) {
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		wantStatus int
	}{
		{
			name: "successful request",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "not found request",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "default status code",
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("response"))
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
			w := httptest.NewRecorder()

			// Wrap handler with Logging middleware
			handler := Logging(tt.handler)
			handler.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("Logging() status = %v, want %v", w.Code, tt.wantStatus)
			}
		})
	}
}

func TestLoggingWithMultipleWrites(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("first"))
		_, _ = w.Write([]byte("second"))
	})

	req := httptest.NewRequest(http.MethodPost, "/test", http.NoBody)
	w := httptest.NewRecorder()

	Logging(handler).ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Logging() status = %v, want %v", w.Code, http.StatusCreated)
	}

	body := w.Body.String()
	if !strings.Contains(body, "first") || !strings.Contains(body, "second") {
		t.Errorf("Logging() body = %v, want to contain 'first' and 'second'", body)
	}
}

func TestLogging_newFields(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := Logging(inner)

	req := httptest.NewRequest(http.MethodGet, "/test?cluster=test-c&project_id=my-proj&provider=aws", http.NoBody)
	req.Header.Set("X-Client-Type", "cli")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v (raw: %s)", err, buf.String())
	}
	for field, want := range map[string]string{
		"client_type": "cli",
		"cluster":     "test-c",
		"project_id":  "my-proj",
		"provider":    "aws",
	} {
		if got, ok := entry[field]; !ok || got != want {
			t.Errorf("log field %q = %v, want %q", field, got, want)
		}
	}
	if _, ok := entry["user"]; ok {
		t.Errorf("user field should be absent when no auth context, got: %v", entry["user"])
	}
}

func TestLogging_userField(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := Logging(inner)

	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	req = req.WithContext(SetUserInContext(req.Context(), &User{Email: "alice@example.com"}))
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v", err)
	}
	if got := entry["user"]; got != "alice@example.com" {
		t.Errorf("log field user = %v, want alice@example.com", got)
	}
}

func TestLogging_userFieldAbsentWhenEmailEmpty(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := Logging(inner)

	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	// Auth context present but email is empty
	req = req.WithContext(SetUserInContext(req.Context(), &User{Email: ""}))
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v", err)
	}
	if _, ok := entry["user"]; ok {
		t.Errorf("user field should be absent when email is empty, got: %v", entry["user"])
	}
}

func TestLogging_userSetByInnerMiddleware(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	// Mirrors the real middleware chain: Logging is outer, Auth is inner.
	// The inner layer authenticates and injects the user with r.WithContext,
	// then serves a deeper handler. That child context never propagates back
	// up to the outer Logging middleware's own request, so historically the
	// user was dropped from the audit line. Logging must still capture it.
	// The 403 models an authenticated-but-unauthorized request, which is
	// exactly the case we need attributed.
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := SetUserInContext(r.Context(), &User{Email: "carol@example.com"})
		deeper := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		})
		deeper.ServeHTTP(w, r.WithContext(ctx))
	})
	handler := Logging(inner)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v (raw: %s)", err, buf.String())
	}
	if got := entry["user"]; got != "carol@example.com" {
		t.Errorf("log field user = %v, want carol@example.com", got)
	}
}

func TestLogging_userHolderWinsOverStaleOuterContext(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	// The outer request context carries a stale identity, while the real user
	// is set by the inner layer via the holder. The audit line must reflect the
	// inner (holder) user, not the stale outer one. This guards the read order:
	// if Logging ever consulted the context fallback before the holder, an
	// impersonation flow could be attributed to the wrong identity.
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := SetUserInContext(r.Context(), &User{Email: "real-user@example.com"})
		deeper := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		deeper.ServeHTTP(w, r.WithContext(ctx))
	})
	handler := Logging(inner)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets", http.NoBody)
	req = req.WithContext(SetUserInContext(req.Context(), &User{Email: "stale-outer@example.com"}))
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v", err)
	}
	if got := entry["user"]; got != "real-user@example.com" {
		t.Errorf("log field user = %v, want real-user@example.com", got)
	}
}

func TestLogging_secretPathField(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := Logging(inner)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets/detail?project_id=core-1&secret_path=/apps/hotel-rfp/mainnet&name=DUMB", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v", err)
	}
	if got := entry["secret_path"]; got != "/apps/hotel-rfp/mainnet" {
		t.Errorf("log field secret_path = %v, want /apps/hotel-rfp/mainnet", got)
	}
}

func TestLogging_environmentField(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := Logging(inner)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets?project_id=core-1&environment=prod&secret_path=/apps/hotel-rfp/mainnet", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v", err)
	}
	if got := entry["environment"]; got != "prod" {
		t.Errorf("log field environment = %v, want prod", got)
	}
}

func TestLogging_secretNameField(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := Logging(inner)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets/detail?project_id=core-1&secret_path=/apps/hotel-rfp/mainnet&name=DUMB", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v", err)
	}
	if got := entry["secret_name"]; got != "DUMB" {
		t.Errorf("log field secret_name = %v, want DUMB", got)
	}
}

func TestLogging_adminModeAuditFields(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := SetUserInContext(r.Context(), &User{
			Email:     "admin@justadvancetechnology.io",
			Groups:    []string{"role_ja_admin"},
			AdminMode: true,
		})
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}).ServeHTTP(w, r.WithContext(ctx))
	})
	Logging(inner).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/secrets", http.NoBody))

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v (raw: %s)", err, buf.String())
	}
	if entry["admin_mode"] != true {
		t.Errorf("admin_mode = %v, want true", entry["admin_mode"])
	}
	if entry["admin_tier"] != "full" {
		t.Errorf("admin_tier = %v, want full", entry["admin_tier"])
	}
	if entry["audit"] != true {
		t.Errorf("audit = %v, want true", entry["audit"])
	}
	if entry["message"] != "admin mode request" {
		t.Errorf("message = %v, want 'admin mode request'", entry["message"])
	}
}

func TestLogging_normalRequestNotAudited(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := SetUserInContext(r.Context(), &User{
			Email:  "dev@justadvancetechnology.io",
			Groups: []string{"role_alpha_developer"},
		})
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}).ServeHTTP(w, r.WithContext(ctx))
	})
	Logging(inner).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/apps", http.NoBody))

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v", err)
	}
	if entry["admin_mode"] != false {
		t.Errorf("admin_mode = %v, want false", entry["admin_mode"])
	}
	if entry["message"] != "HTTP request" {
		t.Errorf("message = %v, want 'HTTP request'", entry["message"])
	}
	if _, ok := entry["audit"]; ok {
		t.Errorf("audit field should be absent for normal request, got %v", entry["audit"])
	}
}

func TestLogging_unknownClientType(t *testing.T) {
	var buf bytes.Buffer
	origLogger := log.Logger
	log.Logger = zerolog.New(&buf)
	defer func() { log.Logger = origLogger }()

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	handler := Logging(inner)

	req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
	// No X-Client-Type header
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("parse log: %v", err)
	}
	if got := entry["client_type"]; got != "unknown" {
		t.Errorf("client_type = %v, want unknown", got)
	}
}
