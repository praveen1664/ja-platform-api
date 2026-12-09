package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

// mockLinearSecretStore is a minimal secrets.SecretStore for LinearTokenService tests.
type mockLinearSecretStore struct {
	resolveProjectIDFunc func(ctx context.Context, slugOrID string) (string, error)
	getFunc              func(ctx context.Context, projectID, environment, secretPath, secretName string, opts ...secrets.ReadOption) (*secrets.Secret, error)
	updateFunc           func(ctx context.Context, projectID, environment, secretPath, secretName, newValue string) (*secrets.Secret, error)
}

func (m *mockLinearSecretStore) ResolveProjectID(ctx context.Context, slugOrID string) (string, error) {
	if m.resolveProjectIDFunc != nil {
		return m.resolveProjectIDFunc(ctx, slugOrID)
	}
	return slugOrID, nil
}

func (m *mockLinearSecretStore) Get(ctx context.Context, projectID, environment, secretPath, secretName string, opts ...secrets.ReadOption) (*secrets.Secret, error) {
	if m.getFunc != nil {
		return m.getFunc(ctx, projectID, environment, secretPath, secretName, opts...)
	}
	return &secrets.Secret{Key: secretName, Value: "default-" + secretName}, nil
}

func (m *mockLinearSecretStore) Update(ctx context.Context, projectID, environment, secretPath, secretName, newValue string) (*secrets.Secret, error) {
	if m.updateFunc != nil {
		return m.updateFunc(ctx, projectID, environment, secretPath, secretName, newValue)
	}
	return &secrets.Secret{Key: secretName, Value: newValue}, nil
}

// Remaining SecretStore methods — not used by LinearTokenService.
func (m *mockLinearSecretStore) ListProjects(ctx context.Context) ([]secrets.Project, error) {
	return nil, nil
}

func (m *mockLinearSecretStore) List(ctx context.Context, projectID, environment, secretPath string, opts ...secrets.ReadOption) ([]secrets.Secret, error) {
	return nil, nil
}

func (m *mockLinearSecretStore) Create(ctx context.Context, projectID, environment, secretPath, secretName, secretValue string) (*secrets.Secret, error) {
	return nil, nil
}

func (m *mockLinearSecretStore) Delete(ctx context.Context, projectID, environment, secretPath, secretName string) error {
	return nil
}

func (m *mockLinearSecretStore) ListFolders(ctx context.Context, projectID, environment, secretPath string) ([]secrets.Folder, error) {
	return nil, nil
}

func (m *mockLinearSecretStore) CreateFolder(ctx context.Context, projectID, environment, secretPath, folderName string) (*secrets.Folder, error) {
	return nil, nil
}

func (m *mockLinearSecretStore) DeleteFolder(ctx context.Context, projectID, environment, secretPath, folderName string) error {
	return nil
}

// newTestLinearTokenService wires a LinearTokenService with a mock HTTP server and store.
func newTestLinearTokenService(store *mockLinearSecretStore, oauthServer *httptest.Server) *LinearTokenService {
	svc := NewLinearTokenService(store, "test-project", "dev")
	if oauthServer != nil {
		svc.httpClient = oauthServer.Client()
	}
	return svc
}

// newLinearOAuthServer returns a test HTTP server that serves the given token response.
func newLinearOAuthServer(t *testing.T, accessToken, newRefreshToken string, expiresIn int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		resp := map[string]interface{}{
			"access_token": accessToken,
			"expires_in":   expiresIn,
			"token_type":   "Bearer",
		}
		if newRefreshToken != "" {
			resp["refresh_token"] = newRefreshToken
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
}

func TestLinearTokenService_GetAccessToken_ReturnsCachedWhenFresh(t *testing.T) {
	store := &mockLinearSecretStore{}
	svc := newTestLinearTokenService(store, nil)

	// Pre-seed a fresh cached token (expires far in the future).
	svc.accessToken = "cached-token"
	svc.expiresAt = time.Now().Add(1 * time.Hour)

	token, err := svc.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "cached-token" {
		t.Errorf("expected cached token, got %q", token)
	}
}

func TestLinearTokenService_GetAccessToken_RefreshesWhenNearExpiry(t *testing.T) {
	srv := newLinearOAuthServer(t, "fresh-token", "", 3600)
	defer srv.Close()

	// Override the OAuth URL so the service POSTs to the test server.
	origURL := linearOAuthTokenURL
	defer func() { _ = origURL }() // We cannot restore a const, but this test uses svc.httpClient override.

	store := &mockLinearSecretStore{
		getFunc: func(_ context.Context, _, _, _, key string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
			values := map[string]string{
				linearRefreshTokenKey: "old-refresh",
				linearClientIDKey:     "client-id",
				linearClientSecretKey: "client-secret",
			}
			v, ok := values[key]
			if !ok {
				return nil, fmt.Errorf("unexpected key %q", key)
			}
			return &secrets.Secret{Key: key, Value: v}, nil
		},
	}

	svc := NewLinearTokenService(store, "test-project", "dev")
	// Point the HTTP client at the test server by intercepting at the transport level.
	svc.httpClient = &http.Client{
		Transport: rewriteHostTransport(srv.URL),
	}

	// Seed a nearly-expired token (within buffer).
	svc.accessToken = "old-token"
	svc.expiresAt = time.Now().Add(2 * time.Minute) // < 5-minute buffer

	token, err := svc.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "fresh-token" {
		t.Errorf("expected fresh-token, got %q", token)
	}
}

func TestLinearTokenService_GetAccessToken_RefreshWritesNewRefreshToken(t *testing.T) {
	srv := newLinearOAuthServer(t, "new-access", "new-refresh", 3600)
	defer srv.Close()

	var updatedKey, updatedValue string
	store := &mockLinearSecretStore{
		getFunc: func(_ context.Context, _, _, _, key string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
			values := map[string]string{
				linearRefreshTokenKey: "old-refresh",
				linearClientIDKey:     "client-id",
				linearClientSecretKey: "client-secret",
			}
			v, ok := values[key]
			if !ok {
				return nil, fmt.Errorf("unexpected key %q", key)
			}
			return &secrets.Secret{Key: key, Value: v}, nil
		},
		updateFunc: func(_ context.Context, _, _, _, key, value string) (*secrets.Secret, error) {
			updatedKey = key
			updatedValue = value
			return &secrets.Secret{Key: key, Value: value}, nil
		},
	}

	svc := NewLinearTokenService(store, "test-project", "dev")
	svc.httpClient = &http.Client{Transport: rewriteHostTransport(srv.URL)}

	token, err := svc.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "new-access" {
		t.Errorf("expected new-access, got %q", token)
	}
	if updatedKey != linearRefreshTokenKey {
		t.Errorf("expected refresh token key to be updated, got key=%q", updatedKey)
	}
	if updatedValue != "new-refresh" {
		t.Errorf("expected new refresh token value, got %q", updatedValue)
	}
}

func TestLinearTokenService_GetAccessToken_ErrorOnInfisicalReadFailure(t *testing.T) {
	store := &mockLinearSecretStore{
		getFunc: func(_ context.Context, _, _, _, _ string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
			return nil, errors.New("infisical unavailable")
		},
	}

	svc := NewLinearTokenService(store, "test-project", "dev")

	_, err := svc.GetAccessToken(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestLinearTokenService_GetAccessToken_ErrorOnResolveProjectIDFailure(t *testing.T) {
	store := &mockLinearSecretStore{
		resolveProjectIDFunc: func(_ context.Context, _ string) (string, error) {
			return "", errors.New("project not found")
		},
	}

	svc := NewLinearTokenService(store, "test-project", "dev")

	_, err := svc.GetAccessToken(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// rewriteHostTransport redirects all requests to targetURL (ignoring the original host).
type rewriteHostTransport string

func (base rewriteHostTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	target := string(base)
	// Replace scheme+host with the test server URL.
	req2 := req.Clone(req.Context())
	req2.URL.Scheme = "http"
	// Parse target to get host.
	parsed, err := http.NewRequest(http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, err
	}
	req2.URL.Host = parsed.URL.Host
	return http.DefaultTransport.RoundTrip(req2)
}
