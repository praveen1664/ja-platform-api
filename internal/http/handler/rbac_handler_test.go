package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

// buildTestRBACService creates an RBACService populated with test projects.
func buildTestRBACService() *rbac.Service {
	projectA := domain.Project{
		ID:    "project_a",
		Name:  "Project A",
		Group: "group_a",
		Data: map[string]interface{}{
			"roles": map[string]interface{}{
				"role_project_a_devops": map[string]interface{}{
					"infisical": map[string]interface{}{
						"role": "devops",
					},
				},
				"role_project_a_intern": map[string]interface{}{
					"infisical": map[string]interface{}{
						"role": "intern",
					},
				},
			},
		},
	}
	projectB := domain.Project{
		ID:    "project_b",
		Name:  "Project B",
		Group: "group_b",
		Data: map[string]interface{}{
			"roles": map[string]interface{}{
				"role_project_b_developer": map[string]interface{}{
					"infisical": map[string]interface{}{
						"role": "developer",
					},
				},
			},
		},
	}
	return rbac.NewService([]domain.Project{projectA, projectB})
}

func TestRBACHandler_GetPolicy_Unauthenticated(t *testing.T) {
	svc := buildTestRBACService()
	h := NewRBACHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/policy", http.NoBody)
	w := httptest.NewRecorder()

	h.GetPolicy(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestRBACHandler_GetPolicy_EmptyPolicy(t *testing.T) {
	// Empty policy (no projects)
	svc := rbac.NewService(nil)
	h := NewRBACHandler(svc)

	user := &middleware.User{
		Subject:   "user1",
		Email:     "admin@test.com",
		Groups:    []string{"role_ja_platform_devops"},
		AdminMode: true,
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/policy", http.NoBody)
	req = addUserToContext(req, user)
	w := httptest.NewRecorder()

	h.GetPolicy(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp struct {
		Data PolicyResponse `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Data.Roles) != 0 {
		t.Errorf("expected empty roles, got %d", len(resp.Data.Roles))
	}
}

func TestRBACHandler_GetPolicy_AdminSeesFullPolicy(t *testing.T) {
	svc := buildTestRBACService()
	h := NewRBACHandler(svc)

	user := &middleware.User{
		Subject:   "admin",
		Email:     "admin@test.com",
		Groups:    []string{"role_ja_platform_devops"},
		AdminMode: true,
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/policy", http.NoBody)
	req = addUserToContext(req, user)
	w := httptest.NewRecorder()

	h.GetPolicy(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp struct {
		Data PolicyResponse `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Admin should see all 3 roles from both projects
	if len(resp.Data.Roles) != 3 {
		t.Errorf("admin should see 3 roles, got %d: %v", len(resp.Data.Roles), resp.Data.Roles)
	}

	if _, ok := resp.Data.Roles["role_project_a_devops"]; !ok {
		t.Error("admin should see role_project_a_devops")
	}
	if _, ok := resp.Data.Roles["role_project_a_intern"]; !ok {
		t.Error("admin should see role_project_a_intern")
	}
	if _, ok := resp.Data.Roles["role_project_b_developer"]; !ok {
		t.Error("admin should see role_project_b_developer")
	}
}

func TestRBACHandler_GetPolicy_NonAdminSeesOwnRolesOnly(t *testing.T) {
	svc := buildTestRBACService()
	h := NewRBACHandler(svc)

	user := &middleware.User{
		Subject: "dev",
		Email:   "dev@test.com",
		Groups:  []string{"role_project_a_devops"},
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/policy", http.NoBody)
	req = addUserToContext(req, user)
	w := httptest.NewRecorder()

	h.GetPolicy(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp struct {
		Data PolicyResponse `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Non-admin sees only their own role
	if len(resp.Data.Roles) != 1 {
		t.Errorf("non-admin should see 1 role, got %d: %v", len(resp.Data.Roles), resp.Data.Roles)
	}
	if _, ok := resp.Data.Roles["role_project_a_devops"]; !ok {
		t.Error("expected role_project_a_devops in response")
	}
	if _, ok := resp.Data.Roles["role_project_b_developer"]; ok {
		t.Error("non-admin should NOT see role_project_b_developer")
	}
}

func TestRBACHandler_GetPolicy_RoleFilter(t *testing.T) {
	svc := buildTestRBACService()
	h := NewRBACHandler(svc)

	user := &middleware.User{
		Subject:   "admin",
		Email:     "admin@test.com",
		Groups:    []string{"role_ja_platform_devops"},
		AdminMode: true,
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/policy?role=role_project_a_devops", http.NoBody)
	req = addUserToContext(req, user)
	w := httptest.NewRecorder()

	h.GetPolicy(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp struct {
		Data PolicyResponse `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(resp.Data.Roles) != 1 {
		t.Errorf("?role= filter should return 1 role, got %d", len(resp.Data.Roles))
	}
	if _, ok := resp.Data.Roles["role_project_a_devops"]; !ok {
		t.Error("expected role_project_a_devops in filtered response")
	}
}

func TestRBACHandler_GetPolicy_ProjectFilter(t *testing.T) {
	svc := buildTestRBACService()
	h := NewRBACHandler(svc)

	user := &middleware.User{
		Subject:   "admin",
		Email:     "admin@test.com",
		Groups:    []string{"role_ja_platform_devops"},
		AdminMode: true,
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/policy?project=project_b", http.NoBody)
	req = addUserToContext(req, user)
	w := httptest.NewRecorder()

	h.GetPolicy(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp struct {
		Data PolicyResponse `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Only role_project_b_developer has access to project_b
	if len(resp.Data.Roles) != 1 {
		t.Errorf("?project=project_b filter should return 1 role, got %d: %v", len(resp.Data.Roles), resp.Data.Roles)
	}
	if _, ok := resp.Data.Roles["role_project_b_developer"]; !ok {
		t.Error("expected role_project_b_developer for project_b filter")
	}
}

func TestRBACHandler_GetPolicy_ResponseShape(t *testing.T) {
	svc := buildTestRBACService()
	h := NewRBACHandler(svc)

	user := &middleware.User{
		Subject:   "admin",
		Email:     "admin@test.com",
		Groups:    []string{"role_ja_platform_devops"},
		AdminMode: true,
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/policy?role=role_project_a_devops", http.NoBody)
	req = addUserToContext(req, user)
	w := httptest.NewRecorder()

	h.GetPolicy(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	// Validate the shape via the types.APIResponse wrapper
	var resp types.APIResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Response must be wrapped in {"data": ...}
	if resp.Data == nil {
		t.Fatal("response must have data field")
	}

	// Drill into the role entry
	dataMap, ok := resp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("data must be an object, got %T", resp.Data)
	}
	roles, ok := dataMap["roles"].(map[string]interface{})
	if !ok {
		t.Fatalf("data.roles must be an object, got %T", dataMap["roles"])
	}
	entry, ok := roles["role_project_a_devops"].(map[string]interface{})
	if !ok {
		t.Fatal("expected role_project_a_devops in roles")
	}

	// Verify role_name, source_project, and projects fields exist
	if entry["role_name"] != "role_project_a_devops" {
		t.Errorf("role_name = %v, want role_project_a_devops", entry["role_name"])
	}
	if _, hasSource := entry["source_project"]; !hasSource {
		t.Error("entry must have source_project field")
	}
	projects, ok := entry["projects"].([]interface{})
	if !ok || len(projects) == 0 {
		t.Error("entry must have non-empty projects array")
	}
	proj, ok := projects[0].(map[string]interface{})
	if !ok {
		t.Fatal("projects[0] must be an object")
	}
	if proj["access_level"] != "devops" {
		t.Errorf("access_level = %v, want devops", proj["access_level"])
	}
	if _, ok := proj["environments"]; !ok {
		t.Error("projects[0] must have environments field")
	}
}

func TestRBACHandler_RegisterRoutes(t *testing.T) {
	svc := buildTestRBACService()
	h := NewRBACHandler(svc)

	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	user := &middleware.User{
		Subject:   "admin",
		Email:     "admin@test.com",
		Groups:    []string{"role_ja_platform_devops"},
		AdminMode: true,
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/policy", http.NoBody)
	req = addUserToContext(req, user)
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("RegisterRoutes: status = %d, want %d", w.Code, http.StatusOK)
	}
}
