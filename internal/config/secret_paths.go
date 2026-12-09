package config

// Fixed secret-store paths for the JAS deployment layout.
//
// These are the canonical, non-configurable locations under which the API
// reads its configuration secrets. They are the single source of truth: the
// config loader, the Linear token service, and the agent-config handler all
// reference these constants so the paths cannot drift apart across packages.
//
// Configurable paths (service-key/impersonation locations) are not listed here
// — those have env-var overrides and live with their defaults in config.go.
const (
	// SecretPathAPI holds GitHub App config, ArgoCD tokens, and the Notion read token.
	SecretPathAPI = "/apps/just-advance-hosting-services/api" //nolint:gosec // G101: these are secret STORE PATHS, not credentials; the values they locate live in Infisical
	// SecretPathAgent holds LLM, Linear, and agent webhook config.
	SecretPathAgent = "/apps/just-advance-hosting-services/agent" //nolint:gosec // G101: these are secret STORE PATHS, not credentials; the values they locate live in Infisical
	// SecretPathSlackBot holds the Slack bot/app tokens.
	SecretPathSlackBot = "/apps/just-advance-hosting-services/slack-bot" //nolint:gosec // G101: these are secret STORE PATHS, not credentials; the values they locate live in Infisical
	// SecretPathOkta holds the Okta OIDC client config.
	SecretPathOkta = "/apps/okta/just-advance-hosting-services" //nolint:gosec // G101: these are secret STORE PATHS, not credentials; the values they locate live in Infisical
	// SecretPathAuthentik holds the Authentik OIDC client config.
	SecretPathAuthentik = "/apps/authentik/just-advance-hosting-services" //nolint:gosec // G101: these are secret STORE PATHS, not credentials; the values they locate live in Infisical
)
