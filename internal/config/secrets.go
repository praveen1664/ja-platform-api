package config

import (
	"context"
	"fmt"
	"strconv"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

// LoadSecrets reads all API configuration from the secret store.
//
// Secret paths:
//   - /apps/just-advance-hosting-services/api/ — GitHub config, ArgoCD tokens
//   - /apps/okta/just-advance-hosting-services/ — Okta config
//   - /apps/authentik/just-advance-hosting-services/ — Authentik config (optional)
func LoadSecrets(ctx context.Context, cfg *Config, store secrets.SecretStore) error {
	if cfg.SecretProject == "" {
		log.Warn().Msg("SECRET_PROJECT not set — skipping secret store loading")
		return nil
	}
	log.Info().Str("project", cfg.SecretProject).Str("env", cfg.SecretEnv).Msg("Loading secrets from secret store...")

	projectID, err := store.ResolveProjectID(ctx, cfg.SecretProject)
	if err != nil {
		return err
	}

	env := cfg.SecretEnv
	apiPath := SecretPathAPI
	oktaPath := SecretPathOkta
	authentikPath := SecretPathAuthentik

	get := func(path, name string) (string, error) {
		s, getErr := store.Get(ctx, projectID, env, path, name, secrets.WithExpandReferences())
		if getErr != nil {
			return "", fmt.Errorf("reading %s/%s: %w", path, name, getErr)
		}
		return s.Value, nil
	}

	// GitHub config
	appIDStr, err := get(apiPath, "github_app_id")
	if err != nil {
		return err
	}
	cfg.GitHub.AppID, err = strconv.ParseInt(appIDStr, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid github_app_id %q: %w", appIDStr, err)
	}

	installIDStr, err := get(apiPath, "github_installation_id")
	if err != nil {
		return err
	}
	cfg.GitHub.InstallationID, err = strconv.ParseInt(installIDStr, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid github_installation_id %q: %w", installIDStr, err)
	}

	cfg.GitHub.PrivateKey, err = get(apiPath, "github_private_key")
	if err != nil {
		return err
	}

	// Load OIDC config for the active provider only (determined by AUTH_PROVIDER)
	switch cfg.AuthProvider {
	case "authentik":
		cfg.Authentik.ClientID, err = get(authentikPath, "authentik_client_id")
		if err != nil {
			return err
		}
		cfg.Authentik.ClientSecret, err = get(authentikPath, "authentik_client_secret")
		if err != nil {
			return err
		}
		cfg.Authentik.Issuer, err = get(authentikPath, "authentik_issuer")
		if err != nil {
			return err
		}

	default: // okta
		cfg.Okta.ClientID, err = get(oktaPath, "okta_client_id")
		if err != nil {
			return err
		}
		cfg.Okta.ClientSecret, err = get(oktaPath, "okta_client_secret")
		if err != nil {
			return err
		}
		cfg.Okta.Issuer, err = get(oktaPath, "okta_issuer")
		if err != nil {
			return err
		}
	}

	// Notion read token (optional — enables reading Notion pages).
	// Not required for the API to boot; the notion-pages endpoint returns 501 if absent.
	notionToken, err := get(apiPath, "NOTION_READ_TOKEN")
	if err != nil {
		log.Warn().Err(err).Msg("Notion read token not found — notion-pages endpoint will be unavailable")
	} else {
		cfg.NotionToken = notionToken
	}

	// ArgoCD per-provider config (optional — a provider is configured only when
	// both its URL and token are present).
	//
	// Deliberately not required for boot. Sync and diagnostics already degrade
	// with a clear error when no client is configured, and making these mandatory
	// forces every environment that merely wants to start the API to hold a
	// production-grade ArgoCD token. That pressure is what previously led to prod
	// tokens being copied into the dev secret store.
	for _, provider := range []string{"aws", "ovh"} {
		serverURL, err := get(apiPath, "argocd_"+provider+"_server_url")
		if err != nil {
			log.Warn().Str("provider", provider).
				Msg("ArgoCD server URL not found — sync/diagnostics unavailable for this provider")
			continue
		}
		authToken, err := get(apiPath, "argocd_"+provider+"_auth_token")
		if err != nil {
			log.Warn().Str("provider", provider).
				Msg("ArgoCD auth token not found — sync/diagnostics unavailable for this provider")
			continue
		}
		cfg.ArgoCD[provider] = ArgoCDProviderConfig{
			ServerURL: serverURL,
			AuthToken: authToken,
		}
	}

	log.Info().Msg("Configuration loaded from secret store")
	return nil
}
