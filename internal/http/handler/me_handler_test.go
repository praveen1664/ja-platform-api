package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
	"github.com/justadvancetechnology/ja-platform-api/internal/http/handler"
)

func TestMeHandler_ReturnsUserIdentity(t *testing.T) {
	h := handler.NewMeHandler()
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", http.NoBody)
	ctx := authctx.WithUser(req.Context(), &authctx.User{
		Email:  "advancetechie@justadvancetechnology.io",
		Groups: []string{"role_ja_admin", "role_alpha_devops"},
	})
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != 200 {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	var body struct {
		Email  string   `json:"email"`
		Groups []string `json:"groups"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Email != "advancetechie@justadvancetechnology.io" {
		t.Errorf("email = %q", body.Email)
	}
	if len(body.Groups) != 2 || body.Groups[0] != "role_ja_admin" {
		t.Errorf("groups = %v", body.Groups)
	}
}

func TestMeHandler_RejectsMissingUser(t *testing.T) {
	h := handler.NewMeHandler()
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", http.NoBody)
	req = req.WithContext(context.Background())

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rr.Code)
	}
}

func TestMeHandler_ReturnsAdminTier(t *testing.T) {
	cases := []struct {
		name   string
		groups []string
		want   string
	}{
		{"full admin", []string{"role_ja_admin"}, "full"},
		{"read admin", []string{"role_ja_platform_devops"}, "read"},
		{"non admin", []string{"role_alpha_devops"}, "none"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := handler.NewMeHandler()
			mux := http.NewServeMux()
			h.RegisterRoutes(mux)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/me", http.NoBody)
			req = req.WithContext(authctx.WithUser(req.Context(), &authctx.User{
				Email:  "u@justadvancetechnology.io",
				Groups: tc.groups,
			}))
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, req)

			if rr.Code != 200 {
				t.Fatalf("status = %d, want 200", rr.Code)
			}
			var body struct {
				AdminTier string `json:"adminTier"`
			}
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.AdminTier != tc.want {
				t.Errorf("adminTier = %q, want %q", body.AdminTier, tc.want)
			}
		})
	}
}

func TestMeHandler_NilGroupsReturnsEmptyArray(t *testing.T) {
	h := handler.NewMeHandler()
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", http.NoBody)
	ctx := authctx.WithUser(req.Context(), &authctx.User{
		Email:  "user@justadvancetechnology.io",
		Groups: nil,
	})
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != 200 {
		t.Fatalf("status = %d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, `"groups":[]`) {
		t.Errorf("expected empty array for groups, got: %s", body)
	}
}
