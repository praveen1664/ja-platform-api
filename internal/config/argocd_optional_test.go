package config

import (
	"context"
	"fmt"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

// ArgoCD credentials must be OPTIONAL at boot.
//
// Why: requiring them means a developer cannot start the stack without a
// production-grade ArgoCD token, which is precisely the pressure that led to
// production tokens being copied into the dev secret store. The sync and
// diagnostics services already degrade cleanly when no client is configured
// (see deployment_sync_app.go and diagnostics_service.go), so refusing to boot
// buys no safety and actively encourages credential sprawl.
func TestLoadSecrets_ArgoCDOptional(t *testing.T) {
	// Everything LoadSecrets needs EXCEPT ArgoCD, so each subtest controls it.
	base := map[string]string{
		"github_app_id":           "12345",
		"github_installation_id":  "67890",
		"github_private_key":      "-----BEGIN RSA PRIVATE KEY-----\ntest\n-----END RSA PRIVATE KEY-----",
		"authentik_client_id":     "ak-cid",
		"authentik_client_secret": "ak-cs",
		"authentik_issuer":        "https://auth.example.com/application/o/jas/",
	}

	newStore := func(extra map[string]string) *mockSecretStoreForConfig {
		return &mockSecretStoreForConfig{
			getFunc: func(_ context.Context, _, _, _, name string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
				if v, ok := base[name]; ok {
					return &secrets.Secret{Key: name, Value: v}, nil
				}
				if v, ok := extra[name]; ok {
					return &secrets.Secret{Key: name, Value: v}, nil
				}
				return nil, fmt.Errorf("secret not found: %s", name)
			},
		}
	}

	t.Run("both providers present are both loaded", func(t *testing.T) {
		store := newStore(map[string]string{
			"argocd_aws_server_url": "https://argocd.aws.example.com",
			"argocd_aws_auth_token": "token-aws",
			"argocd_ovh_server_url": "https://argocd.ovh.example.com",
			"argocd_ovh_auth_token": "token-ovh",
		})
		cfg := &Config{SecretProject: "test", SecretEnv: "dev", AuthProvider: "authentik", ArgoCD: make(ArgoCDConfig)}

		if err := LoadSecrets(context.Background(), cfg, store); err != nil {
			t.Fatalf("LoadSecrets() error = %v", err)
		}
		if len(cfg.ArgoCD) != 2 {
			t.Fatalf("len(cfg.ArgoCD) = %d, want 2", len(cfg.ArgoCD))
		}
		if cfg.ArgoCD["aws"].AuthToken != "token-aws" {
			t.Errorf("aws AuthToken = %q, want token-aws", cfg.ArgoCD["aws"].AuthToken)
		}
	})

	t.Run("no argocd secrets still boots with none configured", func(t *testing.T) {
		store := newStore(nil)
		cfg := &Config{SecretProject: "test", SecretEnv: "dev", AuthProvider: "authentik", ArgoCD: make(ArgoCDConfig)}

		if err := LoadSecrets(context.Background(), cfg, store); err != nil {
			t.Fatalf("LoadSecrets() must not fail when ArgoCD is absent, got: %v", err)
		}
		if len(cfg.ArgoCD) != 0 {
			t.Errorf("len(cfg.ArgoCD) = %d, want 0", len(cfg.ArgoCD))
		}
	})

	t.Run("partial config loads only the complete provider", func(t *testing.T) {
		store := newStore(map[string]string{
			"argocd_aws_server_url": "https://argocd.aws.example.com",
			"argocd_aws_auth_token": "token-aws",
			// ovh deliberately absent
		})
		cfg := &Config{SecretProject: "test", SecretEnv: "dev", AuthProvider: "authentik", ArgoCD: make(ArgoCDConfig)}

		if err := LoadSecrets(context.Background(), cfg, store); err != nil {
			t.Fatalf("LoadSecrets() error = %v", err)
		}
		if len(cfg.ArgoCD) != 1 {
			t.Fatalf("len(cfg.ArgoCD) = %d, want 1 (aws only)", len(cfg.ArgoCD))
		}
		if _, ok := cfg.ArgoCD["ovh"]; ok {
			t.Error("ovh must not be configured when its secrets are missing")
		}
	})

	t.Run("a provider with url but no token is not configured", func(t *testing.T) {
		// Half a credential is not a usable client; skip rather than register a
		// client that will fail on every call.
		store := newStore(map[string]string{
			"argocd_aws_server_url": "https://argocd.aws.example.com",
		})
		cfg := &Config{SecretProject: "test", SecretEnv: "dev", AuthProvider: "authentik", ArgoCD: make(ArgoCDConfig)}

		if err := LoadSecrets(context.Background(), cfg, store); err != nil {
			t.Fatalf("LoadSecrets() error = %v", err)
		}
		if _, ok := cfg.ArgoCD["aws"]; ok {
			t.Error("aws must not be configured when its auth token is missing")
		}
	})
}
