// Package handler implements the HTTP handlers of the JAS API. Each handler carries
// the OpenAPI annotations that drive both the CLI schema and the MCP tools.
package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/config"
	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// ServiceConfig is the response payload for the service configuration endpoint.
// Contains all config needed by internal services (frontend, MCP, agent).
type ServiceConfig struct {
	// LLM config
	LLMBaseURL string `json:"llm_base_url"`
	LLMAPIKey  string `json:"llm_api_key"`
	// Auth provider metadata
	AuthProvider     string `json:"auth_provider,omitempty"`
	OIDCIssuer       string `json:"oidc_issuer,omitempty"`
	OIDCClientID     string `json:"oidc_client_id,omitempty"`
	OIDCClientSecret string `json:"oidc_client_secret,omitempty"`
	// Okta config (for frontend auth)
	OktaClientID     string `json:"okta_client_id"`
	OktaClientSecret string `json:"okta_client_secret"`
	OktaIssuer       string `json:"okta_issuer"`
	// Authentik config (for staged migration)
	AuthentikClientID     string `json:"authentik_client_id,omitempty"`
	AuthentikClientSecret string `json:"authentik_client_secret,omitempty"`
	AuthentikIssuer       string `json:"authentik_issuer,omitempty"`
	// Adapter-specific secrets (populated only when ?adapter= is provided)
	SlackBotToken       string `json:"slack_bot_token,omitempty"`
	SlackAppToken       string `json:"slack_app_token,omitempty"`
	LinearAccessToken   string `json:"linear_access_token,omitempty"`
	LinearWebhookSecret string `json:"linear_webhook_secret,omitempty"`
}

// AgentConfigHandler serves service configuration loaded from a secret store.
type AgentConfigHandler struct {
	store              secrets.SecretStore
	projectSlug        string
	environment        string
	authProviderName   string
	linearTokenService *service.LinearTokenService // optional; nil → linear adapter unavailable
}

// AgentConfigHandlerConfig holds the secret store coordinates.
type AgentConfigHandlerConfig struct {
	ProjectSlug  string
	Environment  string
	AuthProvider string // "okta" or "authentik" — from AUTH_PROVIDER env var
}

// NewAgentConfigHandler creates a handler that serves service configuration.
// linearTokenService may be nil — in that case the linear adapter will not
// return tokens (the fields will simply be absent from the response).
func NewAgentConfigHandler(store secrets.SecretStore, cfg AgentConfigHandlerConfig, linearTokenService *service.LinearTokenService) *AgentConfigHandler {
	return &AgentConfigHandler{
		store:              store,
		projectSlug:        cfg.ProjectSlug,
		environment:        cfg.Environment,
		authProviderName:   cfg.AuthProvider,
		linearTokenService: linearTokenService,
	}
}

// RegisterRoutes registers the service config endpoint.
func (h *AgentConfigHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/agent/config", h.GetConfig)
}

// GetConfig serves the service configuration.
// Only service identities (impersonation requests) can access this endpoint.
//
// Optional query parameter:
//
//	?adapter=slack   — append Slack bot/app tokens
//	?adapter=linear  — append Linear access token and webhook secret
func (h *AgentConfigHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUserFromContext(r.Context())
	if user == nil || user.ImpersonatedBy == "" {
		writeError(w, http.StatusForbidden, "forbidden", "service config is only available to service identities")
		return
	}

	ctx := r.Context()

	projectID, err := h.store.ResolveProjectID(ctx, h.projectSlug)
	if err != nil {
		log.Error().Err(err).Msg("Failed to resolve project for service config")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load service configuration")
		return
	}

	agentPath := config.SecretPathAgent
	oktaPath := config.SecretPathOkta
	authentikPath := config.SecretPathAuthentik
	authProvider := h.authProvider()

	var oktaCID, oktaCS, oktaIssuer string
	var authentikCID, authentikCS, authentikIssuer string

	if authProvider == "authentik" {
		authentikCID = h.getSecret(ctx, projectID, authentikPath, "authentik_client_id")
		authentikCS = h.getSecret(ctx, projectID, authentikPath, "authentik_client_secret")
		authentikIssuer = h.getSecret(ctx, projectID, authentikPath, "authentik_issuer")
	}

	// Okta is fetched whenever it isn't the active provider (nothing else needs it)
	// or as a fallback when the active authentik lookup came back incomplete.
	if authProvider != "authentik" || authentikCID == "" || authentikIssuer == "" {
		oktaCID = h.getSecret(ctx, projectID, oktaPath, "okta_client_id")
		oktaCS = h.getSecret(ctx, projectID, oktaPath, "okta_client_secret")
		oktaIssuer = h.getSecret(ctx, projectID, oktaPath, "okta_issuer")
	}

	oidcCID := oktaCID
	oidcCS := oktaCS
	oidcIssuer := oktaIssuer
	if authProvider == "authentik" && authentikCID != "" && authentikIssuer != "" {
		oidcCID = authentikCID
		oidcCS = authentikCS
		oidcIssuer = authentikIssuer
	}

	resp := ServiceConfig{
		LLMBaseURL:            h.getSecret(ctx, projectID, agentPath, "llm_base_url"),
		LLMAPIKey:             h.getSecret(ctx, projectID, agentPath, "llm_api_key"),
		AuthProvider:          authProvider,
		OIDCClientID:          oidcCID,
		OIDCClientSecret:      oidcCS,
		OIDCIssuer:            oidcIssuer,
		OktaClientID:          oktaCID,
		OktaClientSecret:      oktaCS,
		OktaIssuer:            oktaIssuer,
		AuthentikClientID:     authentikCID,
		AuthentikClientSecret: authentikCS,
		AuthentikIssuer:       authentikIssuer,
	}

	switch r.URL.Query().Get("adapter") {
	case "slack":
		slackPath := config.SecretPathSlackBot
		resp.SlackBotToken = h.getSecret(ctx, projectID, slackPath, "SLACK_BOT_TOKEN")
		resp.SlackAppToken = h.getSecret(ctx, projectID, slackPath, "SLACK_APP_TOKEN")

	case "linear":
		if h.linearTokenService != nil {
			token, err := h.linearTokenService.GetAccessToken(ctx)
			if err != nil {
				log.Error().Err(err).Msg("Failed to get Linear access token")
				writeError(w, http.StatusInternalServerError, "internal_error", "failed to load linear token")
				return
			}
			resp.LinearAccessToken = token
		}
		resp.LinearWebhookSecret = h.getSecret(ctx, projectID, agentPath, "linear_webhook_secret")
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// authProvider returns the configured auth provider, defaulting to "okta".
func (h *AgentConfigHandler) authProvider() string {
	if p := h.authProviderName; p != "" {
		return p
	}
	return "okta"
}

// getSecret reads a single secret, returning empty string on error.
// Reference expansion is requested so callers can use ${...} references in
// Infisical to redirect values across paths/environments.
func (h *AgentConfigHandler) getSecret(ctx context.Context, projectID, path, name string) string {
	secret, err := h.store.Get(ctx, projectID, h.environment, path, name, secrets.WithExpandReferences())
	if err != nil {
		log.Warn().Err(err).Str("path", path).Str("name", name).Msg("Failed to read service config secret")
		return ""
	}
	if secret == nil {
		log.Warn().Str("path", path).Str("name", name).Msg("Service config secret not found")
		return ""
	}
	return secret.Value
}
