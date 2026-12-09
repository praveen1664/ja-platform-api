package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/config"
	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// buildLinearMockStore builds a mockSecretStore returning plausible values
// for the three keys the LinearTokenService reads during refresh.
func buildLinearMockStore() *mockSecretStore {
	return &mockSecretStore{
		GetFunc: func(_ context.Context, _, _, _, key string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
			values := map[string]string{
				"linear_refresh_token": "rt",
				"linear_client_id":     "cid",
				"linear_client_secret": "cs",
			}
			v, ok := values[key]
			if !ok {
				return nil, errors.New("unexpected key: " + key)
			}
			return &secrets.Secret{Key: key, Value: v}, nil
		},
	}
}

// serviceConfigFrom decodes the raw JSON body of an agent config response
// into a ServiceConfig struct.
func serviceConfigFrom(t *testing.T, rec *httptest.ResponseRecorder) ServiceConfig {
	t.Helper()
	var cfg ServiceConfig
	if err := json.NewDecoder(rec.Body).Decode(&cfg); err != nil {
		t.Fatalf("failed to decode ServiceConfig: %v", err)
	}
	return cfg
}

// newAgentConfigTestStore returns a mockSecretStore that serves a predictable set
// of base secrets plus adapter secrets.
func newAgentConfigTestStore() *mockSecretStore {
	return &mockSecretStore{
		ResolveProjectIDFunc: func(_ context.Context, _ string) (string, error) {
			return "proj-id", nil
		},
		GetFunc: func(_ context.Context, _, _, path, key string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
			lookup := map[string]string{
				"/apps/just-advance-hosting-services/agent:llm_base_url":                "https://llm.example.com",
				"/apps/just-advance-hosting-services/agent:llm_api_key":                 "llm-key",
				"/apps/just-advance-hosting-services/agent:auth_provider":               "okta",
				"/apps/okta/just-advance-hosting-services:okta_client_id":               "okta-cid",
				"/apps/okta/just-advance-hosting-services:okta_client_secret":           "okta-cs",
				"/apps/okta/just-advance-hosting-services:okta_issuer":                  "https://okta.example.com",
				"/apps/authentik/just-advance-hosting-services:authentik_client_id":     "ak-cid",
				"/apps/authentik/just-advance-hosting-services:authentik_client_secret": "ak-cs",
				"/apps/authentik/just-advance-hosting-services:authentik_issuer":        "https://auth.example.com/application/o/platform/",
				"/apps/just-advance-hosting-services/slack-bot:SLACK_BOT_TOKEN":         "xoxb-bot",
				"/apps/just-advance-hosting-services/slack-bot:SLACK_APP_TOKEN":         "xapp-app",
				"/apps/just-advance-hosting-services/agent:linear_webhook_secret":       "wh-secret",
			}
			v, ok := lookup[path+":"+key]
			if !ok {
				return &secrets.Secret{Key: key, Value: ""}, nil
			}
			return &secrets.Secret{Key: key, Value: v}, nil
		},
	}
}

// serviceUser returns a user that passes the service-identity check.
func serviceUser() *middleware.User {
	return &middleware.User{
		Subject:        "svc-agent",
		Email:          "agent@internal",
		ImpersonatedBy: "system",
	}
}

func TestAgentConfigHandler_GetConfig_Forbidden_NoUser(t *testing.T) {
	h := NewAgentConfigHandler(newAgentConfigTestStore(), AgentConfigHandlerConfig{
		ProjectSlug: "jas",
		Environment: "dev",
	}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/config", http.NoBody)
	rec := httptest.NewRecorder()
	h.GetConfig(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}

func TestAgentConfigHandler_GetConfig_Forbidden_NonServiceUser(t *testing.T) {
	h := NewAgentConfigHandler(newAgentConfigTestStore(), AgentConfigHandlerConfig{
		ProjectSlug: "jas",
		Environment: "dev",
	}, nil)

	user := &middleware.User{Subject: "human", Email: "human@test.com"}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/config", http.NoBody)
	req = addUserToContext(req, user)
	rec := httptest.NewRecorder()
	h.GetConfig(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}

func TestAgentConfigHandler_GetConfig_BaseConfig_NoAdapter(t *testing.T) {
	h := NewAgentConfigHandler(newAgentConfigTestStore(), AgentConfigHandlerConfig{
		ProjectSlug: "jas",
		Environment: "dev",
	}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/config", http.NoBody)
	req = addUserToContext(req, serviceUser())
	rec := httptest.NewRecorder()
	h.GetConfig(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	cfg := serviceConfigFrom(t, rec)
	if cfg.LLMBaseURL != "https://llm.example.com" {
		t.Errorf("unexpected llm_base_url: %q", cfg.LLMBaseURL)
	}
	if cfg.LLMAPIKey != "llm-key" {
		t.Errorf("unexpected llm_api_key: %q", cfg.LLMAPIKey)
	}
	if cfg.AuthProvider != "okta" {
		t.Errorf("unexpected auth_provider: %q", cfg.AuthProvider)
	}
	if cfg.OIDCClientID != "okta-cid" {
		t.Errorf("unexpected oidc_client_id: %q", cfg.OIDCClientID)
	}
	if cfg.OIDCIssuer != "https://okta.example.com" {
		t.Errorf("unexpected oidc_issuer: %q", cfg.OIDCIssuer)
	}
	// Adapter-specific fields must be absent.
	if cfg.SlackBotToken != "" {
		t.Errorf("slack_bot_token should be absent without adapter param, got %q", cfg.SlackBotToken)
	}
	if cfg.LinearAccessToken != "" {
		t.Errorf("linear_access_token should be absent without adapter param, got %q", cfg.LinearAccessToken)
	}
}

func TestAgentConfigHandler_GetConfig_SlackAdapter(t *testing.T) {
	h := NewAgentConfigHandler(newAgentConfigTestStore(), AgentConfigHandlerConfig{
		ProjectSlug: "jas",
		Environment: "dev",
	}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/config?adapter=slack", http.NoBody)
	req = addUserToContext(req, serviceUser())
	rec := httptest.NewRecorder()
	h.GetConfig(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	cfg := serviceConfigFrom(t, rec)
	if cfg.SlackBotToken != "xoxb-bot" {
		t.Errorf("unexpected slack_bot_token: %q", cfg.SlackBotToken)
	}
	if cfg.SlackAppToken != "xapp-app" {
		t.Errorf("unexpected slack_app_token: %q", cfg.SlackAppToken)
	}
	// Linear fields must be absent.
	if cfg.LinearAccessToken != "" {
		t.Errorf("linear_access_token should be absent for slack adapter, got %q", cfg.LinearAccessToken)
	}
}

func TestAgentConfigHandler_GetConfig_LinearAdapter(t *testing.T) {
	linearSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"linear-at","expires_in":3600}`))
	}))
	defer linearSrv.Close()

	store := buildLinearMockStore()
	// Patch the store to also serve linear_webhook_secret (normally served by the handler's
	// own store, but the LinearTokenService store needs to answer refresh key lookups).
	innerGetFunc := store.GetFunc
	store.GetFunc = func(ctx context.Context, pid, env, path, key string, opts ...secrets.ReadOption) (*secrets.Secret, error) {
		if key == "linear_webhook_secret" {
			return &secrets.Secret{Key: key, Value: "wh-secret"}, nil
		}
		return innerGetFunc(ctx, pid, env, path, key, opts...)
	}

	svc := service.NewLinearTokenService(store, "proj", "dev")
	svc.SetHTTPClientForTest(&http.Client{Transport: rewriteHostTransportForHandler(linearSrv.URL)})

	h := NewAgentConfigHandler(newAgentConfigTestStore(), AgentConfigHandlerConfig{
		ProjectSlug: "jas",
		Environment: "dev",
	}, svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/config?adapter=linear", http.NoBody)
	req = addUserToContext(req, serviceUser())
	rec := httptest.NewRecorder()
	h.GetConfig(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	cfg := serviceConfigFrom(t, rec)
	if cfg.LinearAccessToken != "linear-at" {
		t.Errorf("unexpected linear_access_token: %q", cfg.LinearAccessToken)
	}
	if cfg.LinearWebhookSecret != "wh-secret" {
		t.Errorf("unexpected linear_webhook_secret: %q", cfg.LinearWebhookSecret)
	}
	// Slack fields must be absent.
	if cfg.SlackBotToken != "" {
		t.Errorf("slack_bot_token should be absent for linear adapter, got %q", cfg.SlackBotToken)
	}
}

func TestAgentConfigHandler_GetConfig_LinearAdapter_NilService(t *testing.T) {
	h := NewAgentConfigHandler(newAgentConfigTestStore(), AgentConfigHandlerConfig{
		ProjectSlug: "jas",
		Environment: "dev",
	}, nil) // nil linearTokenService

	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/config?adapter=linear", http.NoBody)
	req = addUserToContext(req, serviceUser())
	rec := httptest.NewRecorder()
	h.GetConfig(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with nil linear service, got %d", rec.Code)
	}

	cfg := serviceConfigFrom(t, rec)
	if cfg.LinearAccessToken != "" {
		t.Errorf("linear_access_token should be empty when service is nil, got %q", cfg.LinearAccessToken)
	}
}

func TestAgentConfigHandler_GetConfig_OnlyFetchesActiveProviderSecrets(t *testing.T) {
	tests := []struct {
		name        string
		provider    string
		skippedPath string
	}{
		{name: "authentik active skips okta lookup", provider: "authentik", skippedPath: config.SecretPathOkta},
		{name: "okta active skips authentik lookup", provider: "okta", skippedPath: config.SecretPathAuthentik},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calledPaths []string
			store := newAgentConfigTestStore()
			inner := store.GetFunc
			store.GetFunc = func(ctx context.Context, pid, env, path, key string, opts ...secrets.ReadOption) (*secrets.Secret, error) {
				calledPaths = append(calledPaths, path)
				return inner(ctx, pid, env, path, key, opts...)
			}

			h := NewAgentConfigHandler(store, AgentConfigHandlerConfig{
				ProjectSlug:  "jas",
				Environment:  "dev",
				AuthProvider: tt.provider,
			}, nil)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/config", http.NoBody)
			req = addUserToContext(req, serviceUser())
			rec := httptest.NewRecorder()
			h.GetConfig(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			for _, p := range calledPaths {
				if p == tt.skippedPath {
					t.Errorf("AUTH_PROVIDER=%q queried inactive provider path %q, but it should have been skipped", tt.provider, tt.skippedPath)
				}
			}
		})
	}
}

func TestAgentConfigHandler_GetConfig_AuthentikIncomplete_FallsBackToOkta(t *testing.T) {
	store := &mockSecretStore{
		ResolveProjectIDFunc: func(_ context.Context, _ string) (string, error) {
			return "proj-id", nil
		},
		GetFunc: func(_ context.Context, _, _, path, key string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
			lookup := map[string]string{
				"/apps/okta/just-advance-hosting-services:okta_client_id":     "okta-cid",
				"/apps/okta/just-advance-hosting-services:okta_client_secret": "okta-cs",
				"/apps/okta/just-advance-hosting-services:okta_issuer":        "https://okta.example.com",
				// authentik secrets intentionally absent, simulating an incomplete authentik config.
			}
			v, ok := lookup[path+":"+key]
			if !ok {
				return &secrets.Secret{Key: key, Value: ""}, nil
			}
			return &secrets.Secret{Key: key, Value: v}, nil
		},
	}

	h := NewAgentConfigHandler(store, AgentConfigHandlerConfig{
		ProjectSlug:  "jas",
		Environment:  "dev",
		AuthProvider: "authentik",
	}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/config", http.NoBody)
	req = addUserToContext(req, serviceUser())
	rec := httptest.NewRecorder()
	h.GetConfig(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	cfg := serviceConfigFrom(t, rec)
	if cfg.OIDCClientID != "okta-cid" {
		t.Errorf("expected fallback to okta oidc_client_id, got %q", cfg.OIDCClientID)
	}
	if cfg.OIDCIssuer != "https://okta.example.com" {
		t.Errorf("expected fallback to okta oidc_issuer, got %q", cfg.OIDCIssuer)
	}
}

// rewriteHostTransportForHandler redirects HTTP requests to the given target URL.
type rewriteHostTransportForHandler string

func (base rewriteHostTransportForHandler) RoundTrip(req *http.Request) (*http.Response, error) {
	target := string(base)
	parsed, err := http.NewRequest(http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, err
	}
	req2 := req.Clone(req.Context())
	req2.URL.Scheme = "http"
	req2.URL.Host = parsed.URL.Host
	return http.DefaultTransport.RoundTrip(req2)
}
