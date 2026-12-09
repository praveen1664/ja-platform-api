// Package config loads server configuration from the environment and secrets from
// the secret store at boot.
package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	Server                   ServerConfig
	GitHub                   GitHubConfig
	Okta                     OktaConfig
	Authentik                OIDCConfig
	AuthProvider             string // Primary auth provider for interactive login (okta|authentik)
	ArgoCD                   ArgoCDConfig
	InfraRepo                types.RepoRef
	GitOpsRepo               types.RepoRef
	AllowedRepos             []types.RepoRef
	KubeConfigPath           string // Optional: path to kubeconfig for diagnostics
	InfisicalURL             string // Optional: URL of Infisical instance (e.g. https://app.infisical.com)
	InfisicalClientID        string // Universal Auth Client ID for Machine Identity
	InfisicalClientSecret    string // Universal Auth Client Secret for Machine Identity
	SecretProject            string // Secret store project slug for loading API secrets (e.g. "ja-platform")
	SecretEnv                string // Secret store environment (e.g. "prod")
	OktaOrgURL               string // Okta org URL for Management API (e.g. https://trial-123.okta.com)
	AuthentikOrgURL          string // Authentik base URL for API lookups (optional)
	ServiceKeysPath          string // Secret store path for service API keys (e.g. "/apps/just-advance-hosting-services/service-keys")
	ServiceKeyPoliciesPath   string // Secret store path for per-key policies, keyed by the same secret name as the token
	OktaServiceKeysPath      string // Secret store path for Okta service app creds (e.g. /apps/okta/jas-agent-impersonation)
	AuthentikServiceKeysPath string // Secret store path for Authentik service creds
	SkillsDir                string // Directory containing skill *.md files (default: config/skills)
	NotionToken              string // Notion read token (optional — enables reading Notion pages)
}

// ServerConfig contains HTTP server configuration.
type ServerConfig struct {
	Port string
}

// GitHubConfig contains GitHub App authentication configuration.
type GitHubConfig struct {
	AppID          int64
	InstallationID int64
	PrivateKey     string // PEM content (loaded from secret store)
}

// OktaConfig contains Okta authentication configuration.
type OktaConfig struct {
	ClientID     string
	ClientSecret string // Optional: enables CLI OAuth login via /api/v1/auth/login
	Issuer       string
}

// OIDCConfig contains generic OIDC authentication configuration.
type OIDCConfig struct {
	ClientID     string
	ClientSecret string
	Issuer       string
}

// OIDCProviderConfig is a named OIDC configuration.
type OIDCProviderConfig struct {
	Name         string
	ClientID     string
	ClientSecret string
	Issuer       string
}

// ArgoCDProviderConfig contains ArgoCD API configuration for a single provider.
type ArgoCDProviderConfig struct {
	ServerURL string // ArgoCD server URL (e.g., "https://argocd.aws.justadvancetechnology.dev")
	AuthToken string // ArgoCD API token for sync operations
}

// ArgoCDConfig maps provider names to their ArgoCD configurations.
// Keys are provider names (e.g., "aws", "ovh").
type ArgoCDConfig map[string]ArgoCDProviderConfig

// Load reads configuration from environment variables and validates required fields.
func Load() (*Config, error) {
	cfg := &Config{}

	// Load server configuration
	cfg.Server.Port = os.Getenv("PORT")
	if cfg.Server.Port == "" {
		cfg.Server.Port = "8080" // default port
	}

	// GitHub + Okta config loaded from secret store (see LoadSecrets)

	// Load Infrastructure repository (Terragrunt)
	infraRepo, err := parseRepoRef("INFRA_REPO")
	if err != nil {
		return nil, err
	}
	cfg.InfraRepo = infraRepo

	// Load GitOps repository (ArgoCD/K8s)
	gitOpsRepo, err := parseRepoRef("GITOPS_REPO")
	if err != nil {
		return nil, err
	}
	cfg.GitOpsRepo = gitOpsRepo

	// ArgoCD + GitHub + Okta config loaded from secret store (see LoadSecrets)
	cfg.ArgoCD = make(ArgoCDConfig)

	// Build allowed repositories list from both repos
	cfg.AllowedRepos = []types.RepoRef{cfg.InfraRepo, cfg.GitOpsRepo}

	// Load optional Kubernetes diagnostics configuration
	cfg.KubeConfigPath = os.Getenv("KUBE_CONFIG_PATH") // optional

	// Load Infisical configuration
	cfg.InfisicalURL = "https://app.infisical.com"
	cfg.InfisicalClientID = os.Getenv("INFISICAL_UNIVERSAL_AUTH_CLIENT_ID")
	cfg.InfisicalClientSecret = os.Getenv("INFISICAL_UNIVERSAL_AUTH_CLIENT_SECRET")
	cfg.SecretProject = os.Getenv("SECRET_PROJECT")
	if cfg.SecretProject == "" {
		cfg.SecretProject = "ja-platform"
	}
	cfg.SecretEnv = os.Getenv("SECRET_ENV")
	if cfg.SecretEnv == "" {
		cfg.SecretEnv = "prod"
	}
	cfg.AuthProvider = strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_PROVIDER")))
	if cfg.AuthProvider == "" {
		cfg.AuthProvider = "okta"
	}

	// Service auth paths (optional — enables agent impersonation)
	// OktaOrgURL and AuthentikOrgURL are derived from issuer in main.go if not set
	cfg.OktaOrgURL = os.Getenv("OKTA_ORG_URL")
	cfg.AuthentikOrgURL = os.Getenv("AUTHENTIK_ORG_URL")
	cfg.ServiceKeysPath = envOrDefault("SERVICE_KEYS_PATH", "/apps/just-advance-hosting-services/service-keys")
	// Policies live at a separate path because the token's own value is consumed
	// verbatim as a bearer token by the bots, MCP and frontend (secretKeyRef ->
	// env var), so it cannot carry a policy document. Absent path or absent entry
	// leaves a key at the secure default of no admin.
	cfg.ServiceKeyPoliciesPath = envOrDefault("SERVICE_KEY_POLICIES_PATH", "/apps/just-advance-hosting-services/service-key-policies")
	cfg.OktaServiceKeysPath = envOrDefault("OKTA_SERVICE_KEYS_PATH", "/apps/okta/jas-agent-impersonation")
	cfg.AuthentikServiceKeysPath = envOrDefault("AUTHENTIK_SERVICE_KEYS_PATH", "/apps/authentik/jas-agent-impersonation")

	// Skills directory (optional — defaults to config/skills)
	cfg.SkillsDir = "config/skills"

	return cfg, nil
}

func envOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

// OIDCProviders returns all configured OIDC providers.
func (cfg *Config) OIDCProviders() []OIDCProviderConfig {
	var providers []OIDCProviderConfig

	switch cfg.AuthProvider {
	case "authentik":
		if cfg.Authentik.Issuer != "" && cfg.Authentik.ClientID != "" {
			providers = append(providers, OIDCProviderConfig{
				Name:         "authentik",
				ClientID:     cfg.Authentik.ClientID,
				ClientSecret: cfg.Authentik.ClientSecret,
				Issuer:       cfg.Authentik.Issuer,
			})
		}
	default: // okta
		if cfg.Okta.Issuer != "" && cfg.Okta.ClientID != "" {
			providers = append(providers, OIDCProviderConfig{
				Name:         "okta",
				ClientID:     cfg.Okta.ClientID,
				ClientSecret: cfg.Okta.ClientSecret,
				Issuer:       cfg.Okta.Issuer,
			})
		}
	}

	return providers
}

// PrimaryOIDCProvider returns the primary OIDC provider selected by AUTH_PROVIDER.
// Falls back to okta, then authentik if the preferred provider is not configured.
func (cfg *Config) PrimaryOIDCProvider() OIDCProviderConfig {
	providers := cfg.OIDCProviders()
	if len(providers) == 0 {
		return OIDCProviderConfig{}
	}
	for _, p := range providers {
		if p.Name == cfg.AuthProvider {
			return p
		}
	}
	for _, p := range providers {
		if p.Name == "okta" {
			return p
		}
	}
	return providers[0]
}

// parseRepoRef parses a repository reference from an environment variable in format "owner/repo"
// Returns an error if the environment variable is not set or has invalid format.
func parseRepoRef(envVar string) (types.RepoRef, error) {
	env := os.Getenv(envVar)
	if env == "" {
		return types.RepoRef{}, fmt.Errorf("%s is required", envVar)
	}

	parts := strings.Split(env, "/")
	if len(parts) != 2 {
		return types.RepoRef{}, fmt.Errorf("%s must be in format 'owner/repo', got: %s", envVar, env)
	}

	owner := strings.TrimSpace(parts[0])
	repo := strings.TrimSpace(parts[1])

	if owner == "" || repo == "" {
		return types.RepoRef{}, fmt.Errorf("%s owner and repo cannot be empty, got: %s", envVar, env)
	}

	return types.RepoRef{Owner: owner, Repo: repo}, nil
}
