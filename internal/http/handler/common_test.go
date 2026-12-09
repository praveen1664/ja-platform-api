package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
)

func TestRequireUser_ReturnsUserWhenPresent(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	want := &middleware.User{Email: "advancetechie@justadvancetechnology.io"}
	req = req.WithContext(middleware.SetUserInContext(req.Context(), want))

	rr := httptest.NewRecorder()
	got := requireUser(rr, req)

	if got != want {
		t.Fatalf("requireUser returned %v, want %v", got, want)
	}
	if rr.Code != http.StatusOK {
		t.Errorf("status written = %d, want untouched (200)", rr.Code)
	}
	if rr.Body.Len() != 0 {
		t.Errorf("body written = %q, want empty", rr.Body.String())
	}
}

func TestRequireUser_WritesUnauthorizedWhenMissing(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)

	rr := httptest.NewRecorder()
	got := requireUser(rr, req)

	if got != nil {
		t.Fatalf("requireUser returned %v, want nil", got)
	}
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rr.Code)
	}
	var body struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "Unauthorized" || body.Message != "authentication required" {
		t.Errorf("body = %+v, want {Unauthorized, authentication required}", body)
	}
}

func TestDecodeJSONBody_PopulatesDestOnValidJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ja"}`))

	var dst struct {
		Name string `json:"name"`
	}
	rr := httptest.NewRecorder()
	ok := decodeJSONBody(rr, req, &dst)

	if !ok {
		t.Fatalf("decodeJSONBody returned false, want true")
	}
	if dst.Name != "ja" {
		t.Errorf("dst.Name = %q, want %q", dst.Name, "ja")
	}
	if rr.Code != http.StatusOK {
		t.Errorf("status written = %d, want untouched (200)", rr.Code)
	}
	if rr.Body.Len() != 0 {
		t.Errorf("body written = %q, want empty", rr.Body.String())
	}
}

func TestDecodeJSONBody_WritesBadRequestOnInvalidJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{not json`))

	var dst struct {
		Name string `json:"name"`
	}
	rr := httptest.NewRecorder()
	ok := decodeJSONBody(rr, req, &dst)

	if ok {
		t.Fatalf("decodeJSONBody returned true, want false")
	}
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rr.Code)
	}
	var body struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "Invalid JSON" || body.Message == "" {
		t.Errorf("body = %+v, want {Invalid JSON, <decode error>}", body)
	}
}

func TestRequireClusterAppParams_AllowsWhenAllPresent(t *testing.T) {
	rr := httptest.NewRecorder()

	ok := requireClusterAppParams(rr, "cluster", "proj", "app")

	if !ok {
		t.Fatalf("requireClusterAppParams returned false, want true")
	}
	if rr.Code != http.StatusOK || rr.Body.Len() != 0 {
		t.Errorf("response written = %d %q, want untouched", rr.Code, rr.Body.String())
	}
}

func TestRequireClusterAppParams_WritesBadRequestWhenMissing(t *testing.T) {
	cases := map[string]struct{ cluster, projectID, appName string }{
		"missing cluster": {"", "proj", "app"},
		"missing project": {"cluster", "", "app"},
		"missing app":     {"cluster", "proj", ""},
		"all missing":     {"", "", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rr := httptest.NewRecorder()

			ok := requireClusterAppParams(rr, tc.cluster, tc.projectID, tc.appName)

			if ok {
				t.Fatalf("requireClusterAppParams returned true, want false")
			}
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rr.Code)
			}
			var body struct {
				Error   string `json:"error"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error != "bad_request" || body.Message != "cluster, project_id, and app_name are required" {
				t.Errorf("body = %+v, want {bad_request, cluster, project_id, and app_name are required}", body)
			}
		})
	}
}

func TestWriteClusterForbidden_WeavesActionIntoMessage(t *testing.T) {
	cases := map[string]string{
		"read files":       "you don't have permission to read files in this project/cluster",
		"create apps":      "you don't have permission to create apps in this project/cluster",
		"update resources": "you don't have permission to update resources in this project/cluster",
		"view pods":        "you don't have permission to view pods in this project/cluster",
	}
	for action, want := range cases {
		t.Run(action, func(t *testing.T) {
			rr := httptest.NewRecorder()

			writeClusterForbidden(rr, action)

			if rr.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rr.Code)
			}
			var body struct {
				Error   string `json:"error"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error != "Forbidden" || body.Message != want {
				t.Errorf("body = %+v, want {Forbidden, %q}", body, want)
			}
		})
	}
}

func TestRequireClusterRead_AllowsWhenAuthorized(t *testing.T) {
	authz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(_ *middleware.User, _, _ string) bool { return true },
	}
	rr := httptest.NewRecorder()

	ok := requireClusterRead(rr, authz, &middleware.User{}, "proj", "cluster")

	if !ok {
		t.Fatalf("requireClusterRead returned false, want true")
	}
	if rr.Code != http.StatusOK || rr.Body.Len() != 0 {
		t.Errorf("response written = %d %q, want untouched", rr.Code, rr.Body.String())
	}
}

func TestRequireClusterRead_WritesForbiddenWhenDenied(t *testing.T) {
	authz := &MockAuthorizationService{
		CanReadFromClusterFunc: func(_ *middleware.User, _, _ string) bool { return false },
	}
	rr := httptest.NewRecorder()

	ok := requireClusterRead(rr, authz, &middleware.User{}, "proj", "cluster")

	if ok {
		t.Fatalf("requireClusterRead returned true, want false")
	}
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rr.Code)
	}
	var body struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "Forbidden" || body.Message != "you don't have permission to access this resource" {
		t.Errorf("body = %+v, want {Forbidden, you don't have permission to access this resource}", body)
	}
}

func TestRequireSecretsRead_NoOpWhenShowSecretsFalse(t *testing.T) {
	// CanReadSecrets would deny, but showSecrets=false must short-circuit before calling it.
	called := false
	authz := &MockAuthorizationService{
		CanReadSecretsFunc: func(_ *middleware.User, _, _ string) bool { called = true; return false },
	}
	rr := httptest.NewRecorder()

	ok := requireSecretsRead(rr, authz, &middleware.User{}, "proj", "cluster", false)

	if !ok {
		t.Fatalf("requireSecretsRead returned false, want true")
	}
	if called {
		t.Errorf("CanReadSecrets was called, want short-circuit when showSecrets=false")
	}
	if rr.Code != http.StatusOK || rr.Body.Len() != 0 {
		t.Errorf("response written = %d %q, want untouched", rr.Code, rr.Body.String())
	}
}

func TestRequireSecretsRead_AllowsWhenPermitted(t *testing.T) {
	authz := &MockAuthorizationService{
		CanReadSecretsFunc: func(_ *middleware.User, _, _ string) bool { return true },
	}
	rr := httptest.NewRecorder()

	ok := requireSecretsRead(rr, authz, &middleware.User{}, "proj", "cluster", true)

	if !ok {
		t.Fatalf("requireSecretsRead returned false, want true")
	}
	if rr.Code != http.StatusOK || rr.Body.Len() != 0 {
		t.Errorf("response written = %d %q, want untouched", rr.Code, rr.Body.String())
	}
}

func TestRequireSecretsRead_WritesForbiddenWhenDenied(t *testing.T) {
	authz := &MockAuthorizationService{
		CanReadSecretsFunc: func(_ *middleware.User, _, _ string) bool { return false },
	}
	rr := httptest.NewRecorder()

	ok := requireSecretsRead(rr, authz, &middleware.User{}, "proj", "cluster", true)

	if ok {
		t.Fatalf("requireSecretsRead returned true, want false")
	}
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rr.Code)
	}
	var body struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "Forbidden" || body.Message != "you don't have permission to view secrets" {
		t.Errorf("body = %+v, want {Forbidden, you don't have permission to view secrets}", body)
	}
}
