package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

// mockSecretStore implements secrets.SecretStore for testing.
type mockSecretStore struct {
	ListProjectsFunc     func(ctx context.Context) ([]secrets.Project, error)
	ListFunc             func(ctx context.Context, projectID, environment, secretPath string, opts ...secrets.ReadOption) ([]secrets.Secret, error)
	GetFunc              func(ctx context.Context, projectID, environment, secretPath, secretName string, opts ...secrets.ReadOption) (*secrets.Secret, error)
	CreateFunc           func(ctx context.Context, projectID, environment, secretPath, secretName, secretValue string) (*secrets.Secret, error)
	UpdateFunc           func(ctx context.Context, projectID, environment, secretPath, secretName, newValue string) (*secrets.Secret, error)
	DeleteFunc           func(ctx context.Context, projectID, environment, secretPath, secretName string) error
	ListFoldersFunc      func(ctx context.Context, projectID, environment, secretPath string) ([]secrets.Folder, error)
	CreateFolderFunc     func(ctx context.Context, projectID, environment, secretPath, folderName string) (*secrets.Folder, error)
	DeleteFolderFunc     func(ctx context.Context, projectID, environment, secretPath, folderName string) error
	ResolveProjectIDFunc func(ctx context.Context, slugOrID string) (string, error)
}

func (m *mockSecretStore) ListProjects(ctx context.Context) ([]secrets.Project, error) {
	if m.ListProjectsFunc != nil {
		return m.ListProjectsFunc(ctx)
	}
	return nil, nil
}

func (m *mockSecretStore) List(ctx context.Context, projectID, environment, secretPath string, opts ...secrets.ReadOption) ([]secrets.Secret, error) {
	if m.ListFunc != nil {
		return m.ListFunc(ctx, projectID, environment, secretPath, opts...)
	}
	return nil, nil
}

func (m *mockSecretStore) Get(ctx context.Context, projectID, environment, secretPath, secretName string, opts ...secrets.ReadOption) (*secrets.Secret, error) {
	if m.GetFunc != nil {
		return m.GetFunc(ctx, projectID, environment, secretPath, secretName, opts...)
	}
	return nil, nil
}

func (m *mockSecretStore) Create(ctx context.Context, projectID, environment, secretPath, secretName, secretValue string) (*secrets.Secret, error) {
	if m.CreateFunc != nil {
		return m.CreateFunc(ctx, projectID, environment, secretPath, secretName, secretValue)
	}
	return nil, nil
}

func (m *mockSecretStore) Update(ctx context.Context, projectID, environment, secretPath, secretName, newValue string) (*secrets.Secret, error) {
	if m.UpdateFunc != nil {
		return m.UpdateFunc(ctx, projectID, environment, secretPath, secretName, newValue)
	}
	return nil, nil
}

func (m *mockSecretStore) Delete(ctx context.Context, projectID, environment, secretPath, secretName string) error {
	if m.DeleteFunc != nil {
		return m.DeleteFunc(ctx, projectID, environment, secretPath, secretName)
	}
	return nil
}

func (m *mockSecretStore) ListFolders(ctx context.Context, projectID, environment, secretPath string) ([]secrets.Folder, error) {
	if m.ListFoldersFunc != nil {
		return m.ListFoldersFunc(ctx, projectID, environment, secretPath)
	}
	return nil, nil
}

func (m *mockSecretStore) CreateFolder(ctx context.Context, projectID, environment, secretPath, folderName string) (*secrets.Folder, error) {
	if m.CreateFolderFunc != nil {
		return m.CreateFolderFunc(ctx, projectID, environment, secretPath, folderName)
	}
	return nil, nil
}

func (m *mockSecretStore) DeleteFolder(ctx context.Context, projectID, environment, secretPath, folderName string) error {
	if m.DeleteFolderFunc != nil {
		return m.DeleteFolderFunc(ctx, projectID, environment, secretPath, folderName)
	}
	return nil
}

func (m *mockSecretStore) ResolveProjectID(_ context.Context, slugOrID string) (string, error) {
	if m.ResolveProjectIDFunc != nil {
		return m.ResolveProjectIDFunc(nil, slugOrID) //nolint:contextcheck // test builds a standalone context on purpose
	}
	return slugOrID, nil // default: pass through unchanged
}

// newSecretsTestHandler creates a SecretsHandler wired to the given mock store and auth service.
func newSecretsTestHandler(store *mockSecretStore, auth *MockAuthorizationService) *SecretsHandler {
	return NewSecretsHandler(store, auth)
}

// decodeBody is a helper that decodes a JSON response body into a generic map.
func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var out map[string]interface{}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("failed to decode response body: %v", err)
	}
	return out
}

func TestSecretsHandler_ListProjects_Unauthenticated(t *testing.T) {
	h := newSecretsTestHandler(&mockSecretStore{}, &MockAuthorizationService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets/projects", http.NoBody)
	// No user in context — unauthenticated.
	rec := httptest.NewRecorder()

	h.listProjects(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
	body := decodeBody(t, rec)
	if body["error"] != "unauthorized" {
		t.Errorf("expected error type %q, got %q", "unauthorized", body["error"])
	}
}

func TestSecretsHandler_ListProjects_FiltersProjectsByRBAC(t *testing.T) {
	user := &middleware.User{Subject: "u1", Email: "dev@test.com", Groups: []string{"devops"}}

	store := &mockSecretStore{
		ListProjectsFunc: func(ctx context.Context) ([]secrets.Project, error) {
			return []secrets.Project{
				{ID: "proj-a", Name: "Project A", Slug: "proj-a"},
				{ID: "proj-b", Name: "Project B", Slug: "proj-b"},
				{ID: "proj-c", Name: "Project C", Slug: "proj-c"},
			}, nil
		},
	}

	auth := &MockAuthorizationService{
		CanAccessAnySecretFunc: func(u *middleware.User, projectID string) bool {
			// Allow access to proj-a (by ID) and proj-c (by slug).
			return projectID == "proj-a" || projectID == "proj-c"
		},
	}

	h := newSecretsTestHandler(store, auth)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets/projects", http.NoBody)
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.listProjects(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	body := decodeBody(t, rec)
	data, ok := body["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected data wrapper in response, got %v", body)
	}

	total := data["total"].(float64)
	if total != 2 {
		t.Errorf("expected 2 filtered projects, got %v", total)
	}

	projects := data["projects"].([]interface{})
	ids := make(map[string]bool)
	for _, p := range projects {
		pm := p.(map[string]interface{})
		ids[pm["id"].(string)] = true
	}
	if !ids["proj-a"] || !ids["proj-c"] {
		t.Errorf("expected proj-a and proj-c in filtered results, got %v", ids)
	}
	if ids["proj-b"] {
		t.Errorf("proj-b should have been filtered out, got %v", ids)
	}
}

func TestSecretsHandler_ListSecrets_MissingParams(t *testing.T) {
	h := newSecretsTestHandler(&mockSecretStore{}, &MockAuthorizationService{})
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	tests := []struct {
		name  string
		query string
	}{
		{"missing all", ""},
		{"missing environment", "project_id=p1"},
		{"missing project_id", "environment=dev&secret_path=/app"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets?"+tt.query, http.NoBody)
			req = addUserToContext(req, user)
			rec := httptest.NewRecorder()

			h.listSecrets(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
			}
		})
	}
}

func TestSecretsHandler_ListSecrets_Forbidden(t *testing.T) {
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return false
		},
	}
	h := newSecretsTestHandler(&mockSecretStore{}, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets?project_id=p1&environment=dev&secret_path=/app", http.NoBody)
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.listSecrets(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
	body := decodeBody(t, rec)
	if body["error"] != "forbidden" {
		t.Errorf("expected error type %q, got %q", "forbidden", body["error"])
	}
}

func TestSecretsHandler_ListSecrets_Success_ValuesStripped(t *testing.T) {
	store := &mockSecretStore{
		ListFunc: func(ctx context.Context, projectID, environment, secretPath string, _ ...secrets.ReadOption) ([]secrets.Secret, error) {
			return []secrets.Secret{
				{Key: "DB_HOST", Value: "localhost", Path: "/app"},
				{Key: "DB_PASS", Value: "s3cret", Path: "/app"},
			}, nil
		},
	}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return true
		},
	}
	h := newSecretsTestHandler(store, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets?project_id=p1&environment=dev&secret_path=/app", http.NoBody)
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.listSecrets(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	body := decodeBody(t, rec)
	data := body["data"].(map[string]interface{})

	total := data["total"].(float64)
	if total != 2 {
		t.Errorf("expected total 2, got %v", total)
	}

	secretsList := data["secrets"].([]interface{})
	for _, s := range secretsList {
		sm := s.(map[string]interface{})
		// Value must be stripped (empty string → omitted by omitempty).
		if val, exists := sm["value"]; exists && val != "" {
			t.Errorf("expected value to be stripped, got %q for key %q", val, sm["key"])
		}
	}
}

func TestSecretsHandler_ListSecrets_StoreReturnsNotFound(t *testing.T) {
	store := &mockSecretStore{
		ListFunc: func(ctx context.Context, projectID, environment, secretPath string, _ ...secrets.ReadOption) ([]secrets.Secret, error) {
			return nil, secrets.ErrSecretNotFound
		},
	}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return true
		},
	}
	h := newSecretsTestHandler(store, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets?project_id=p1&environment=dev&secret_path=/app", http.NoBody)
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.listSecrets(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, rec.Code)
	}
	body := decodeBody(t, rec)
	if body["error"] != "not_found" {
		t.Errorf("expected error type %q, got %q", "not_found", body["error"])
	}
}

func TestSecretsHandler_GetSecret_Success(t *testing.T) {
	store := &mockSecretStore{
		GetFunc: func(ctx context.Context, projectID, environment, secretPath, secretName string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
			return &secrets.Secret{
				Key:   "API_KEY",
				Value: "top-secret-value",
				Path:  "/app",
			}, nil
		},
	}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return true
		},
	}
	h := newSecretsTestHandler(store, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets/detail?project_id=p1&environment=dev&secret_path=/app&name=API_KEY", http.NoBody)
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.getSecret(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	body := decodeBody(t, rec)
	data := body["data"].(map[string]interface{})
	secret := data["secret"].(map[string]interface{})

	if secret["key"] != "API_KEY" {
		t.Errorf("expected key %q, got %q", "API_KEY", secret["key"])
	}
	if secret["value"] != "top-secret-value" {
		t.Errorf("expected value %q, got %q", "top-secret-value", secret["value"])
	}
}

func TestSecretsHandler_GetSecret_ExpandReferencesQueryParam(t *testing.T) {
	// Default (no query): store.Get receives no opts → raw reference is returned.
	// expand_references=true: store.Get receives WithExpandReferences().
	tests := []struct {
		name       string
		query      string
		wantExpand bool
	}{
		{"default", "", false},
		{"explicit false", "&expand_references=false", false},
		{"explicit true", "&expand_references=true", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotExpand bool
			store := &mockSecretStore{
				GetFunc: func(_ context.Context, _, _, _, _ string, opts ...secrets.ReadOption) (*secrets.Secret, error) {
					gotExpand = secrets.ApplyReadOptions(opts).ExpandReferences
					return &secrets.Secret{Key: "K", Value: "V"}, nil
				},
			}
			auth := &MockAuthorizationService{
				CanAccessSecretFunc: func(_ *middleware.User, _, _, _ string, _ bool) bool { return true },
			}
			h := newSecretsTestHandler(store, auth)
			user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

			req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets/detail?project_id=p1&environment=dev&secret_path=/app&name=K"+tt.query, http.NoBody)
			req = addUserToContext(req, user)
			rec := httptest.NewRecorder()
			h.getSecret(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			if gotExpand != tt.wantExpand {
				t.Errorf("ExpandReferences = %v, want %v", gotExpand, tt.wantExpand)
			}
		})
	}
}

func TestSecretsHandler_GetSecret_NotFound(t *testing.T) {
	store := &mockSecretStore{
		GetFunc: func(ctx context.Context, projectID, environment, secretPath, secretName string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
			return nil, secrets.ErrSecretNotFound
		},
	}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return true
		},
	}
	h := newSecretsTestHandler(store, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets/detail?project_id=p1&environment=dev&secret_path=/app&name=MISSING", http.NoBody)
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.getSecret(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, rec.Code)
	}
	body := decodeBody(t, rec)
	if body["error"] != "not_found" {
		t.Errorf("expected error type %q, got %q", "not_found", body["error"])
	}
}

func TestSecretsHandler_CreateSecret_Success(t *testing.T) {
	store := &mockSecretStore{
		CreateFunc: func(ctx context.Context, projectID, environment, secretPath, secretName, secretValue string) (*secrets.Secret, error) {
			return &secrets.Secret{
				Key:   secretName,
				Value: secretValue,
				Path:  secretPath,
			}, nil
		},
	}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return true
		},
	}
	h := newSecretsTestHandler(store, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	reqBody := secretReqBody{
		ProjectID:   "p1",
		Environment: "dev",
		SecretPath:  "/app",
		Name:        "NEW_KEY",
		Value:       "new-value",
	}
	bodyBytes, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.createSecret(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	body := decodeBody(t, rec)
	data := body["data"].(map[string]interface{})
	secret := data["secret"].(map[string]interface{})

	if secret["key"] != "NEW_KEY" {
		t.Errorf("expected key %q, got %q", "NEW_KEY", secret["key"])
	}
	if secret["value"] != "new-value" {
		t.Errorf("expected value %q, got %q", "new-value", secret["value"])
	}
}

func TestSecretsHandler_CreateSecret_Forbidden(t *testing.T) {
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return false
		},
	}
	h := newSecretsTestHandler(&mockSecretStore{}, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	reqBody := secretReqBody{
		ProjectID:   "p1",
		Environment: "dev",
		SecretPath:  "/app",
		Name:        "NEW_KEY",
		Value:       "new-value",
	}
	bodyBytes, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.createSecret(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, rec.Code)
	}
	body := decodeBody(t, rec)
	if body["error"] != "forbidden" {
		t.Errorf("expected error type %q, got %q", "forbidden", body["error"])
	}
}

func TestSecretsHandler_CreateSecret_MissingRequiredFields(t *testing.T) {
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return true
		},
	}
	h := newSecretsTestHandler(&mockSecretStore{}, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	tests := []struct {
		name string
		body secretReqBody
	}{
		{"missing project_id", secretReqBody{Environment: "dev", SecretPath: "/app", Name: "K", Value: "V"}},
		{"missing environment", secretReqBody{ProjectID: "p1", SecretPath: "/app", Name: "K", Value: "V"}},
		{"missing secret_path", secretReqBody{ProjectID: "p1", Environment: "dev", Name: "K", Value: "V"}},
		{"missing name", secretReqBody{ProjectID: "p1", Environment: "dev", SecretPath: "/app", Value: "V"}},
		{"missing value", secretReqBody{ProjectID: "p1", Environment: "dev", SecretPath: "/app", Name: "K"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bodyBytes, _ := json.Marshal(tt.body)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")
			req = addUserToContext(req, user)
			rec := httptest.NewRecorder()

			h.createSecret(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
			}
		})
	}
}

func TestSecretsHandler_DeleteSecret_Success(t *testing.T) {
	store := &mockSecretStore{
		DeleteFunc: func(ctx context.Context, projectID, environment, secretPath, secretName string) error {
			return nil
		},
	}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return true
		},
	}
	h := newSecretsTestHandler(store, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	reqBody := secretReqBody{
		ProjectID:   "p1",
		Environment: "dev",
		SecretPath:  "/app",
		Name:        "OLD_KEY",
	}
	bodyBytes, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets/delete", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.deleteSecret(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	body := decodeBody(t, rec)
	data := body["data"].(map[string]interface{})
	msg, ok := data["message"].(string)
	if !ok || msg == "" {
		t.Errorf("expected a success message in response, got %v", data)
	}
}

func TestSecretsHandler_DeleteSecret_AuthFailedError(t *testing.T) {
	store := &mockSecretStore{
		DeleteFunc: func(ctx context.Context, projectID, environment, secretPath, secretName string) error {
			return secrets.ErrAuthFailed
		},
	}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(u *middleware.User, projectID, path, env string, write bool) bool {
			return true
		},
	}
	h := newSecretsTestHandler(store, auth)
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}

	reqBody := secretReqBody{
		ProjectID:   "p1",
		Environment: "dev",
		SecretPath:  "/app",
		Name:        "OLD_KEY",
	}
	bodyBytes, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets/delete", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()

	h.deleteSecret(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("expected status %d, got %d", http.StatusBadGateway, rec.Code)
	}
	body := decodeBody(t, rec)
	if body["error"] != "upstream_auth_failed" {
		t.Errorf("expected error type %q, got %q", "upstream_auth_failed", body["error"])
	}
}

func TestSecretsHandler_CreateFolder_Success(t *testing.T) {
	user := &middleware.User{Subject: "u1", Email: "dev@test.com", Groups: []string{"devops"}}
	store := &mockSecretStore{
		CreateFolderFunc: func(_ context.Context, projectID, env, path, name string) (*secrets.Folder, error) {
			return &secrets.Folder{ID: "f-1", Name: name}, nil
		},
	}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(_ *middleware.User, _ string, _ string, _ string, _ bool) bool { return true },
	}
	h := newSecretsTestHandler(store, auth)
	body := `{"project_id":"proj-a","environment":"dev","secret_path":"/","name":"apps"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets/folders", bytes.NewBufferString(body))
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()
	h.createFolder(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	resp := decodeBody(t, rec)
	data := resp["data"].(map[string]interface{})
	folder := data["folder"].(map[string]interface{})
	if folder["name"] != "apps" {
		t.Errorf("folder name = %q, want %q", folder["name"], "apps")
	}
}

func TestSecretsHandler_CreateFolder_MissingParams(t *testing.T) {
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}
	h := newSecretsTestHandler(&mockSecretStore{}, &MockAuthorizationService{})
	body := `{"project_id":"proj-a","environment":"dev"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets/folders", bytes.NewBufferString(body))
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()
	h.createFolder(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestSecretsHandler_CreateFolder_Forbidden(t *testing.T) {
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(_ *middleware.User, _ string, _ string, _ string, _ bool) bool { return false },
	}
	h := newSecretsTestHandler(&mockSecretStore{}, auth)
	body := `{"project_id":"proj-a","environment":"dev","secret_path":"/","name":"apps"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets/folders", bytes.NewBufferString(body))
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()
	h.createFolder(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestSecretsHandler_DeleteFolder_Success(t *testing.T) {
	user := &middleware.User{Subject: "u1", Email: "dev@test.com", Groups: []string{"devops"}}
	store := &mockSecretStore{
		DeleteFolderFunc: func(_ context.Context, projectID, env, path, name string) error { return nil },
	}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(_ *middleware.User, _ string, _ string, _ string, _ bool) bool { return true },
	}
	h := newSecretsTestHandler(store, auth)
	body := `{"project_id":"proj-a","environment":"dev","secret_path":"/","name":"apps"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets/folders/delete", bytes.NewBufferString(body))
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()
	h.deleteFolder(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
}

func TestSecretsHandler_DeleteFolder_Forbidden(t *testing.T) {
	user := &middleware.User{Subject: "u1", Email: "dev@test.com"}
	auth := &MockAuthorizationService{
		CanAccessSecretFunc: func(_ *middleware.User, _ string, _ string, _ string, _ bool) bool { return false },
	}
	h := newSecretsTestHandler(&mockSecretStore{}, auth)
	body := `{"project_id":"proj-a","environment":"dev","secret_path":"/","name":"apps"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/secrets/folders/delete", bytes.NewBufferString(body))
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()
	h.deleteFolder(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}
