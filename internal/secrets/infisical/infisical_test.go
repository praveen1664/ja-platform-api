package infisical

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

// newTestServer creates an httptest.Server with a mux that handles the Infisical
// API paths used by the client. Callers customise behaviour via the handler map
// which is keyed by "METHOD /path-prefix".
func newTestServer(t *testing.T, handlers map[string]http.HandlerFunc) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	for pattern, h := range handlers {
		mux.HandleFunc(pattern, h)
	}
	return httptest.NewServer(mux)
}

// authHandler returns a handler that responds with a test auth token.
// All tests use the same client credentials ("cid"/"csecret").
func authHandler(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read body", http.StatusInternalServerError)
			return
		}
		var payload struct {
			ClientID     string `json:"clientId"`
			ClientSecret string `json:"clientSecret"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if payload.ClientID != "cid" || payload.ClientSecret != "csecret" {
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}
		resp := authResponse{AccessToken: "tok", ExpiresIn: 7200}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}
}

func TestGetValidToken_MachineLogin(t *testing.T) {
	authCalled := 0
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": func(w http.ResponseWriter, r *http.Request) {
			authCalled++
			authHandler(t)(w, r)
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())

	// First call should authenticate.
	tok, err := c.getValidToken(context.Background())
	if err != nil {
		t.Fatalf("getValidToken: %v", err)
	}
	if tok != "tok" {
		t.Fatalf("got token %q, want %q", tok, "tok")
	}
	if authCalled != 1 {
		t.Fatalf("auth called %d times, want 1", authCalled)
	}

	// Second call should use cached token (no additional auth request).
	tok2, err := c.getValidToken(context.Background())
	if err != nil {
		t.Fatalf("getValidToken (cached): %v", err)
	}
	if tok2 != "tok" {
		t.Fatalf("got token %q, want %q", tok2, "tok")
	}
	if authCalled != 1 {
		t.Fatalf("auth called %d times after cache hit, want 1", authCalled)
	}
}

func TestGetValidToken_NoCredentials(t *testing.T) {
	c := NewWithHTTPClient("http://unused", "", "", &http.Client{})

	_, err := c.getValidToken(context.Background())
	if err == nil {
		t.Fatal("expected error when no credentials configured, got nil")
	}
}

func TestGetValidToken_RefreshesExpiredToken(t *testing.T) {
	callCount := 0
	var mu sync.Mutex
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			callCount++
			count := callCount
			mu.Unlock()
			token := "tok-v1"
			if count > 1 {
				token = "tok-v2"
			}
			resp := authResponse{AccessToken: token, ExpiresIn: 7200}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())

	// First auth.
	tok, err := c.getValidToken(context.Background())
	if err != nil {
		t.Fatalf("getValidToken: %v", err)
	}
	if tok != "tok-v1" {
		t.Fatalf("got %q, want tok-v1", tok)
	}

	// Simulate token expiry by backdating the expiry.
	c.mu.Lock()
	c.tokenExpiry = time.Now().Add(-1 * time.Minute)
	c.mu.Unlock()

	// Should re-authenticate and get new token.
	tok, err = c.getValidToken(context.Background())
	if err != nil {
		t.Fatalf("getValidToken after expiry: %v", err)
	}
	if tok != "tok-v2" {
		t.Fatalf("got %q, want tok-v2", tok)
	}
	mu.Lock()
	if callCount != 2 {
		t.Fatalf("auth called %d times, want 2", callCount)
	}
	mu.Unlock()
}

func TestList_Success(t *testing.T) {
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"GET /api/v3/secrets/raw": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("workspaceId") != "proj1" {
				http.Error(w, "bad workspaceId", http.StatusBadRequest)
				return
			}
			if r.URL.Query().Get("environment") != "dev" {
				http.Error(w, "bad environment", http.StatusBadRequest)
				return
			}
			if r.URL.Query().Get("secretPath") != "/" {
				http.Error(w, "bad secretPath", http.StatusBadRequest)
				return
			}
			if auth := r.Header.Get("Authorization"); auth != "Bearer tok" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			resp := listResponse{
				Secrets: []apiSecret{
					{
						ID:            "s1",
						SecretKey:     "DB_HOST",
						SecretValue:   "localhost",
						SecretComment: "database host",
						SecretPath:    "/",
						Version:       1,
						CreatedAt:     "2025-01-01T00:00:00Z",
						UpdatedAt:     "2025-01-01T00:00:00Z",
					},
					{
						ID:          "s2",
						SecretKey:   "DB_PORT",
						SecretValue: "5432",
						SecretPath:  "/",
						Version:     1,
						CreatedAt:   "2025-01-01T00:00:00Z",
						UpdatedAt:   "2025-01-01T00:00:00Z",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())
	result, err := c.List(context.Background(), "proj1", "dev", "/")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("got %d secrets, want 2", len(result))
	}
	if result[0].Key != "DB_HOST" || result[0].Value != "localhost" {
		t.Errorf("secret[0] = %+v, want key=DB_HOST value=localhost", result[0])
	}
	if result[1].Key != "DB_PORT" || result[1].Value != "5432" {
		t.Errorf("secret[1] = %+v, want key=DB_PORT value=5432", result[1])
	}
	if result[0].Comment != "database host" {
		t.Errorf("secret[0].Comment = %q, want %q", result[0].Comment, "database host")
	}
}

func TestGet_Success(t *testing.T) {
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"GET /api/v3/secrets/raw/DB_HOST": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("workspaceId") != "proj1" {
				http.Error(w, "bad workspaceId", http.StatusBadRequest)
				return
			}
			resp := singleResponse{
				Secret: apiSecret{
					ID:          "s1",
					SecretKey:   "DB_HOST",
					SecretValue: "localhost",
					SecretPath:  "/",
					Version:     3,
					CreatedAt:   "2025-01-01T00:00:00Z",
					UpdatedAt:   "2025-06-15T10:30:00Z",
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())
	s, err := c.Get(context.Background(), "proj1", "dev", "/", "DB_HOST")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if s.Key != "DB_HOST" {
		t.Errorf("Key = %q, want DB_HOST", s.Key)
	}
	if s.Value != "localhost" {
		t.Errorf("Value = %q, want localhost", s.Value)
	}
	if s.Version != 3 {
		t.Errorf("Version = %d, want 3", s.Version)
	}
}

func TestGet_WithExpandReferences_SetsQueryParam(t *testing.T) {
	// When the caller passes WithExpandReferences, the client must include
	// expandSecretReferences=true in the Infisical request so the server
	// resolves ${...} references before returning.
	var seenExpand string
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"GET /api/v3/secrets/raw/OKTA_ISSUER": func(w http.ResponseWriter, r *http.Request) {
			seenExpand = r.URL.Query().Get("expandSecretReferences")
			resp := singleResponse{Secret: apiSecret{
				SecretKey: "OKTA_ISSUER", SecretValue: "https://okta.example.com", SecretPath: "/",
			}}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())

	// Baseline: no option → param is absent.
	if _, err := c.Get(context.Background(), "proj1", "dev", "/", "OKTA_ISSUER"); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if seenExpand != "" {
		t.Errorf("default Get should not set expandSecretReferences, got %q", seenExpand)
	}

	// With WithExpandReferences() the param is sent.
	if _, err := c.Get(context.Background(), "proj1", "dev", "/", "OKTA_ISSUER", secrets.WithExpandReferences()); err != nil {
		t.Fatalf("Get with expand: %v", err)
	}
	if seenExpand != "true" {
		t.Errorf("expected expandSecretReferences=true, got %q", seenExpand)
	}
}

func TestList_WithExpandReferences_SetsQueryParam(t *testing.T) {
	var seenExpand string
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"GET /api/v3/secrets/raw": func(w http.ResponseWriter, r *http.Request) {
			seenExpand = r.URL.Query().Get("expandSecretReferences")
			resp := listResponse{Secrets: []apiSecret{}}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())

	if _, err := c.List(context.Background(), "proj1", "dev", "/"); err != nil {
		t.Fatalf("List: %v", err)
	}
	if seenExpand != "" {
		t.Errorf("default List should not set expandSecretReferences, got %q", seenExpand)
	}

	if _, err := c.List(context.Background(), "proj1", "dev", "/", secrets.WithExpandReferences()); err != nil {
		t.Fatalf("List with expand: %v", err)
	}
	if seenExpand != "true" {
		t.Errorf("expected expandSecretReferences=true, got %q", seenExpand)
	}
}

func TestGet_NotFound(t *testing.T) {
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"GET /api/v3/secrets/raw/NONEXISTENT": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"secret not found"}`))
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())
	_, err := c.Get(context.Background(), "proj1", "dev", "/", "NONEXISTENT")
	if err == nil {
		t.Fatal("expected error for 404, got nil")
	}
	if !errors.Is(err, secrets.ErrSecretNotFound) {
		t.Fatalf("error = %v, want wrapped ErrSecretNotFound", err)
	}
}

func TestCreate_Success(t *testing.T) {
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"POST /api/v3/secrets/raw/NEW_KEY": func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			var payload map[string]string
			if err := json.Unmarshal(body, &payload); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if payload["workspaceId"] != "proj1" {
				http.Error(w, "bad workspaceId", http.StatusBadRequest)
				return
			}
			if payload["secretName"] != "NEW_KEY" {
				http.Error(w, "bad secretName", http.StatusBadRequest)
				return
			}
			if payload["secretValue"] != "secret-value" {
				http.Error(w, "bad secretValue", http.StatusBadRequest)
				return
			}
			resp := singleResponse{
				Secret: apiSecret{
					ID:          "s-new",
					SecretKey:   "NEW_KEY",
					SecretValue: "secret-value",
					SecretPath:  "/",
					Version:     1,
					CreatedAt:   "2025-06-15T12:00:00Z",
					UpdatedAt:   "2025-06-15T12:00:00Z",
				},
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(resp)
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())
	s, err := c.Create(context.Background(), "proj1", "dev", "/", "NEW_KEY", "secret-value")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if s.Key != "NEW_KEY" {
		t.Errorf("Key = %q, want NEW_KEY", s.Key)
	}
	if s.Value != "secret-value" {
		t.Errorf("Value = %q, want secret-value", s.Value)
	}
}

func TestDelete_Success(t *testing.T) {
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"DELETE /api/v3/secrets/raw/OLD_KEY": func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			var payload map[string]string
			if err := json.Unmarshal(body, &payload); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if payload["workspaceId"] != "proj1" {
				http.Error(w, "bad workspaceId", http.StatusBadRequest)
				return
			}
			// Successful delete returns 200 with the deleted secret.
			resp := singleResponse{
				Secret: apiSecret{
					ID:          "s-old",
					SecretKey:   "OLD_KEY",
					SecretValue: "val",
					SecretPath:  "/",
					Version:     1,
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())
	err := c.Delete(context.Background(), "proj1", "dev", "/", "OLD_KEY")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
}

func TestDoRequest_401_ReturnsErrAuthFailed_And_ClearsToken(t *testing.T) {
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"GET /api/v3/secrets/raw": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"token expired"}`))
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())

	// Pre-populate the cached token so we can verify it gets cleared.
	c.mu.Lock()
	c.accessToken = "tok"
	c.tokenExpiry = time.Now().Add(1 * time.Hour)
	c.mu.Unlock()

	_, err := c.List(context.Background(), "proj1", "dev", "/")
	if err == nil {
		t.Fatal("expected error for 401, got nil")
	}
	if !errors.Is(err, secrets.ErrAuthFailed) {
		t.Fatalf("error = %v, want wrapped ErrAuthFailed", err)
	}

	// Verify cached token was cleared.
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.accessToken != "" {
		t.Errorf("accessToken = %q after 401, want empty", c.accessToken)
	}
	if !c.tokenExpiry.IsZero() {
		t.Errorf("tokenExpiry = %v after 401, want zero", c.tokenExpiry)
	}
}

func TestListProjects_Success(t *testing.T) {
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"GET /api/v1/workspace": func(w http.ResponseWriter, r *http.Request) {
			if auth := r.Header.Get("Authorization"); auth != "Bearer tok" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			resp := listWorkspacesResponse{
				Workspaces: []apiWorkspace{
					{ID: "w1", Name: "My Project", Slug: "my-project"},
					{ID: "w2", Name: "Other Project", Slug: "other-project"},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())
	projects, err := c.ListProjects(context.Background())
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("got %d projects, want 2", len(projects))
	}
	if projects[0].ID != "w1" || projects[0].Name != "My Project" || projects[0].Slug != "my-project" {
		t.Errorf("project[0] = %+v, unexpected", projects[0])
	}
	if projects[1].ID != "w2" || projects[1].Name != "Other Project" || projects[1].Slug != "other-project" {
		t.Errorf("project[1] = %+v, unexpected", projects[1])
	}
}

func TestCreateFolder(t *testing.T) {
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"POST /api/v1/folders": func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			var body struct {
				WorkspaceID string `json:"workspaceId"`
				Environment string `json:"environment"`
				Path        string `json:"path"`
				Name        string `json:"name"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if body.WorkspaceID != "proj-1" || body.Environment != "dev" || body.Path != "/" || body.Name != "apps" {
				t.Errorf("unexpected body: %+v", body)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(createFolderResponse{
				Folder: apiFolder{ID: "folder-1", Name: "apps"},
			})
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())
	folder, err := c.CreateFolder(context.Background(), "proj-1", "dev", "/", "apps")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	if folder.ID != "folder-1" || folder.Name != "apps" {
		t.Errorf("got folder %+v, want {ID: folder-1, Name: apps}", folder)
	}
}

func TestDeleteFolder(t *testing.T) {
	srv := newTestServer(t, map[string]http.HandlerFunc{
		"POST /api/v1/auth/universal-auth/login": authHandler(t),
		"DELETE /api/v1/folders/{folderName}": func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			folderName := r.PathValue("folderName")
			if folderName != "apps" {
				t.Errorf("unexpected folder name: %q", folderName)
			}
			var body struct {
				WorkspaceID string `json:"workspaceId"`
				Environment string `json:"environment"`
				Path        string `json:"path"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if body.WorkspaceID != "proj-1" || body.Environment != "dev" || body.Path != "/" {
				t.Errorf("unexpected body: %+v", body)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"folder": map[string]string{"id": "folder-1", "name": "apps"},
			})
		},
	})
	defer srv.Close()

	c := NewWithHTTPClient(srv.URL, "cid", "csecret", srv.Client())
	err := c.DeleteFolder(context.Background(), "proj-1", "dev", "/", "apps")
	if err != nil {
		t.Fatalf("DeleteFolder: %v", err)
	}
}
