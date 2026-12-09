package config

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

func TestLoad_Success(t *testing.T) {
	t.Setenv("INFRA_REPO", "justadvancetechnology/terragrunt")
	t.Setenv("GITOPS_REPO", "justadvancetechnology/argocd")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if cfg.InfraRepo.Owner != "justadvancetechnology" || cfg.InfraRepo.Repo != "terragrunt" {
		t.Errorf("InfraRepo = %v/%v, want justadvancetechnology/terragrunt", cfg.InfraRepo.Owner, cfg.InfraRepo.Repo)
	}
	if cfg.GitOpsRepo.Owner != "justadvancetechnology" || cfg.GitOpsRepo.Repo != "argocd" {
		t.Errorf("GitOpsRepo = %v/%v, want justadvancetechnology/argocd", cfg.GitOpsRepo.Owner, cfg.GitOpsRepo.Repo)
	}
	if len(cfg.AllowedRepos) != 2 {
		t.Errorf("len(AllowedRepos) = %v, want 2", len(cfg.AllowedRepos))
	}
}

func TestLoad_DefaultPort(t *testing.T) {
	t.Setenv("INFRA_REPO", "justadvancetechnology/terragrunt")
	t.Setenv("GITOPS_REPO", "justadvancetechnology/argocd")
	_ = os.Unsetenv("PORT")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if cfg.Server.Port != "8080" {
		t.Errorf("Server.Port = %v, want 8080 (default)", cfg.Server.Port)
	}
}

func TestLoad_CustomPort(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("INFRA_REPO", "justadvancetechnology/terragrunt")
	t.Setenv("GITOPS_REPO", "justadvancetechnology/argocd")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if cfg.Server.Port != "9090" {
		t.Errorf("Server.Port = %v, want 9090", cfg.Server.Port)
	}
}

func TestLoad_MissingInfraRepo(t *testing.T) {
	_ = os.Unsetenv("INFRA_REPO")
	t.Setenv("GITOPS_REPO", "justadvancetechnology/argocd")

	_, err := Load()
	if err == nil {
		t.Error("Load() expected error for missing INFRA_REPO, got nil")
	}
}

func TestLoad_MissingGitOpsRepo(t *testing.T) {
	t.Setenv("INFRA_REPO", "justadvancetechnology/terragrunt")
	_ = os.Unsetenv("GITOPS_REPO")

	_, err := Load()
	if err == nil {
		t.Error("Load() expected error for missing GITOPS_REPO, got nil")
	}
}

func TestLoad_SecretStoreConfig(t *testing.T) {
	t.Setenv("INFRA_REPO", "justadvancetechnology/terragrunt")
	t.Setenv("GITOPS_REPO", "justadvancetechnology/argocd")
	t.Setenv("SECRET_PROJECT", "ja-platform")
	t.Setenv("SECRET_ENV", "staging")
	t.Setenv("SERVICE_KEYS_PATH", "/apps/jas/service-keys")
	t.Setenv("OKTA_SERVICE_KEYS_PATH", "/apps/okta/jas-agent")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if cfg.SecretProject != "ja-platform" {
		t.Errorf("SecretProject = %q, want %q", cfg.SecretProject, "ja-platform")
	}
	if cfg.SecretEnv != "staging" {
		t.Errorf("SecretEnv = %q, want %q", cfg.SecretEnv, "staging")
	}
	if cfg.ServiceKeysPath != "/apps/jas/service-keys" {
		t.Errorf("ServiceKeysPath = %q, want %q", cfg.ServiceKeysPath, "/apps/jas/service-keys")
	}
	if cfg.OktaServiceKeysPath != "/apps/okta/jas-agent" {
		t.Errorf("OktaServiceKeysPath = %q, want %q", cfg.OktaServiceKeysPath, "/apps/okta/jas-agent")
	}
}

func TestLoad_DefaultSecretEnv(t *testing.T) {
	t.Setenv("INFRA_REPO", "justadvancetechnology/terragrunt")
	t.Setenv("GITOPS_REPO", "justadvancetechnology/argocd")
	_ = os.Unsetenv("SECRET_ENV")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if cfg.SecretEnv != "prod" {
		t.Errorf("SecretEnv = %q, want %q (default)", cfg.SecretEnv, "prod")
	}
}

func TestLoad_KubeConfigPath(t *testing.T) {
	t.Setenv("INFRA_REPO", "justadvancetechnology/terragrunt")
	t.Setenv("GITOPS_REPO", "justadvancetechnology/argocd")

	t.Run("loads when set", func(t *testing.T) {
		t.Setenv("KUBE_CONFIG_PATH", "/tmp/test-kubeconfig")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.KubeConfigPath != "/tmp/test-kubeconfig" {
			t.Errorf("KubeConfigPath = %q, want %q", cfg.KubeConfigPath, "/tmp/test-kubeconfig")
		}
	})

	t.Run("empty when not set", func(t *testing.T) {
		cfg, err := Load()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.KubeConfigPath != "" {
			t.Errorf("KubeConfigPath = %q, want empty", cfg.KubeConfigPath)
		}
	})
}

// mockSecretStoreForConfig implements secrets.SecretStore for LoadSecrets tests.
type mockSecretStoreForConfig struct {
	getFunc func(ctx context.Context, projectID, env, path, name string, opts ...secrets.ReadOption) (*secrets.Secret, error)
}

func (m *mockSecretStoreForConfig) ResolveProjectID(_ context.Context, slug string) (string, error) {
	return "proj-id-" + slug, nil
}

func (m *mockSecretStoreForConfig) Get(ctx context.Context, projectID, env, path, name string, opts ...secrets.ReadOption) (*secrets.Secret, error) {
	if m.getFunc != nil {
		return m.getFunc(ctx, projectID, env, path, name, opts...)
	}
	return &secrets.Secret{Key: name, Value: "default-" + name}, nil
}

// Unused interface methods.
func (m *mockSecretStoreForConfig) ListProjects(context.Context) ([]secrets.Project, error) {
	return nil, nil
}

func (m *mockSecretStoreForConfig) List(context.Context, string, string, string, ...secrets.ReadOption) ([]secrets.Secret, error) {
	return nil, nil
}

func (m *mockSecretStoreForConfig) Create(context.Context, string, string, string, string, string) (*secrets.Secret, error) {
	return nil, nil
}

func (m *mockSecretStoreForConfig) Update(context.Context, string, string, string, string, string) (*secrets.Secret, error) {
	return nil, nil
}

func (m *mockSecretStoreForConfig) Delete(context.Context, string, string, string, string) error {
	return nil
}

func (m *mockSecretStoreForConfig) ListFolders(context.Context, string, string, string) ([]secrets.Folder, error) {
	return nil, nil
}

func (m *mockSecretStoreForConfig) CreateFolder(context.Context, string, string, string, string) (*secrets.Folder, error) {
	return nil, nil
}

func (m *mockSecretStoreForConfig) DeleteFolder(context.Context, string, string, string, string) error {
	return nil
}

func TestLoadSecrets_LoadsActiveProviderOnly(t *testing.T) {
	defaults := map[string]string{
		"github_app_id":           "12345",
		"github_installation_id":  "67890",
		"github_private_key":      "-----BEGIN RSA PRIVATE KEY-----\ntest\n-----END RSA PRIVATE KEY-----",
		"argocd_aws_server_url":   "https://argocd.aws.example.com",
		"argocd_aws_auth_token":   "token-aws",
		"argocd_ovh_server_url":   "https://argocd.ovh.example.com",
		"argocd_ovh_auth_token":   "token-ovh",
		"okta_client_id":          "okta-cid",
		"okta_client_secret":      "okta-cs",
		"okta_issuer":             "https://okta.example.com",
		"authentik_client_id":     "ak-cid",
		"authentik_client_secret": "ak-cs",
		"authentik_issuer":        "https://auth.example.com/application/o/jas/",
	}

	store := &mockSecretStoreForConfig{
		getFunc: func(_ context.Context, _, _, _, name string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
			if v, ok := defaults[name]; ok {
				return &secrets.Secret{Key: name, Value: v}, nil
			}
			return nil, fmt.Errorf("secret not found: %s", name)
		},
	}

	t.Run("okta provider loads okta secrets", func(t *testing.T) {
		cfg := &Config{SecretProject: "test", SecretEnv: "dev", AuthProvider: "okta", ArgoCD: make(ArgoCDConfig)}
		err := LoadSecrets(context.Background(), cfg, store)
		if err != nil {
			t.Fatalf("LoadSecrets() error = %v", err)
		}
		if cfg.Okta.ClientID != "okta-cid" {
			t.Errorf("Okta.ClientID = %q, want %q", cfg.Okta.ClientID, "okta-cid")
		}
		if cfg.Authentik.ClientID != "" {
			t.Errorf("Authentik.ClientID = %q, want empty (not active)", cfg.Authentik.ClientID)
		}
	})

	t.Run("authentik provider loads authentik secrets", func(t *testing.T) {
		cfg := &Config{SecretProject: "test", SecretEnv: "dev", AuthProvider: "authentik", ArgoCD: make(ArgoCDConfig)}
		err := LoadSecrets(context.Background(), cfg, store)
		if err != nil {
			t.Fatalf("LoadSecrets() error = %v", err)
		}
		if cfg.Authentik.ClientID != "ak-cid" {
			t.Errorf("Authentik.ClientID = %q, want %q", cfg.Authentik.ClientID, "ak-cid")
		}
		if cfg.Okta.ClientID != "" {
			t.Errorf("Okta.ClientID = %q, want empty (not active)", cfg.Okta.ClientID)
		}
	})
}

func TestLoadSecrets_NotionToken(t *testing.T) {
	// Base secrets required for LoadSecrets to complete without error
	// (GitHub + the active auth provider + ArgoCD). Notion is intentionally
	// excluded so each subtest can control its presence.
	base := map[string]string{
		"github_app_id":           "12345",
		"github_installation_id":  "67890",
		"github_private_key":      "-----BEGIN RSA PRIVATE KEY-----\ntest\n-----END RSA PRIVATE KEY-----",
		"argocd_aws_server_url":   "https://argocd.aws.example.com",
		"argocd_aws_auth_token":   "token-aws",
		"argocd_ovh_server_url":   "https://argocd.ovh.example.com",
		"argocd_ovh_auth_token":   "token-ovh",
		"authentik_client_id":     "ak-cid",
		"authentik_client_secret": "ak-cs",
		"authentik_issuer":        "https://auth.example.com/application/o/jas/",
	}

	t.Run("present at api path populates NotionToken", func(t *testing.T) {
		var gotPath string
		store := &mockSecretStoreForConfig{
			getFunc: func(_ context.Context, _, _, path, name string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
				if name == "NOTION_READ_TOKEN" {
					gotPath = path
					return &secrets.Secret{Key: name, Value: "ntn_secret"}, nil
				}
				if v, ok := base[name]; ok {
					return &secrets.Secret{Key: name, Value: v}, nil
				}
				return nil, fmt.Errorf("secret not found: %s", name)
			},
		}
		cfg := &Config{SecretProject: "test", SecretEnv: "dev", AuthProvider: "authentik", ArgoCD: make(ArgoCDConfig)}
		if err := LoadSecrets(context.Background(), cfg, store); err != nil {
			t.Fatalf("LoadSecrets() error = %v", err)
		}
		if cfg.NotionToken != "ntn_secret" {
			t.Errorf("NotionToken = %q, want %q", cfg.NotionToken, "ntn_secret")
		}
		if gotPath != SecretPathAPI {
			t.Errorf("Notion token read from path %q, want %q", gotPath, SecretPathAPI)
		}
	})

	t.Run("absent is optional (no error, empty token)", func(t *testing.T) {
		store := &mockSecretStoreForConfig{
			getFunc: func(_ context.Context, _, _, _, name string, _ ...secrets.ReadOption) (*secrets.Secret, error) {
				if v, ok := base[name]; ok {
					return &secrets.Secret{Key: name, Value: v}, nil
				}
				return nil, fmt.Errorf("secret not found: %s", name)
			},
		}
		cfg := &Config{SecretProject: "test", SecretEnv: "dev", AuthProvider: "authentik", ArgoCD: make(ArgoCDConfig)}
		if err := LoadSecrets(context.Background(), cfg, store); err != nil {
			t.Fatalf("LoadSecrets() should not fail when Notion token absent: %v", err)
		}
		if cfg.NotionToken != "" {
			t.Errorf("NotionToken = %q, want empty when absent", cfg.NotionToken)
		}
	})
}

func TestParseRepoRef(t *testing.T) {
	tests := []struct {
		name      string
		envVar    string
		envValue  string
		wantOwner string
		wantRepo  string
		wantErr   bool
	}{
		{"valid repo", "TEST_REPO", "owner/repo", "owner", "repo", false},
		{"with spaces", "TEST_REPO", " owner / repo ", "owner", "repo", false},
		{"no slash", "TEST_REPO", "invalid-no-slash", "", "", true},
		{"empty owner", "TEST_REPO", "/repo", "", "", true},
		{"empty repo", "TEST_REPO", "owner/", "", "", true},
		{"empty env", "TEST_REPO", "", "", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			saved := os.Getenv(tt.envVar)
			defer func() {
				if saved == "" {
					_ = os.Unsetenv(tt.envVar)
				} else {
					_ = os.Setenv(tt.envVar, saved)
				}
			}()

			if tt.envValue == "" {
				_ = os.Unsetenv(tt.envVar)
			} else {
				t.Setenv(tt.envVar, tt.envValue)
			}

			repo, err := parseRepoRef(tt.envVar)
			if tt.wantErr {
				if err == nil {
					t.Errorf("parseRepoRef() expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("parseRepoRef() unexpected error = %v", err)
				}
				if repo.Owner != tt.wantOwner {
					t.Errorf("Owner = %v, want %v", repo.Owner, tt.wantOwner)
				}
				if repo.Repo != tt.wantRepo {
					t.Errorf("Repo = %v, want %v", repo.Repo, tt.wantRepo)
				}
			}
		})
	}
}

func TestConfig_OIDCProvidersAndPrimaryProvider(t *testing.T) {
	t.Run("authentik selected", func(t *testing.T) {
		cfg := &Config{
			AuthProvider: "authentik",
			Okta: OktaConfig{
				ClientID: "okta-cid",
				Issuer:   "https://okta.example.com",
			},
			Authentik: OIDCConfig{
				ClientID: "authentik-cid",
				Issuer:   "https://auth.example.com/application/o/jas/",
			},
		}

		providers := cfg.OIDCProviders()
		if len(providers) != 1 {
			t.Fatalf("len(OIDCProviders) = %d, want 1", len(providers))
		}
		if providers[0].Name != "authentik" {
			t.Errorf("OIDCProviders()[0].Name = %q, want authentik", providers[0].Name)
		}

		primary := cfg.PrimaryOIDCProvider()
		if primary.Name != "authentik" {
			t.Errorf("PrimaryOIDCProvider().Name = %q, want authentik", primary.Name)
		}
	})

	t.Run("okta selected", func(t *testing.T) {
		cfg := &Config{
			AuthProvider: "okta",
			Okta: OktaConfig{
				ClientID: "okta-cid",
				Issuer:   "https://okta.example.com",
			},
			Authentik: OIDCConfig{
				ClientID: "authentik-cid",
				Issuer:   "https://auth.example.com/application/o/jas/",
			},
		}

		providers := cfg.OIDCProviders()
		if len(providers) != 1 {
			t.Fatalf("len(OIDCProviders) = %d, want 1", len(providers))
		}
		if providers[0].Name != "okta" {
			t.Errorf("OIDCProviders()[0].Name = %q, want okta", providers[0].Name)
		}
	})
}

func TestLoad_DefaultAuthProvider(t *testing.T) {
	t.Setenv("INFRA_REPO", "justadvancetechnology/terragrunt")
	t.Setenv("GITOPS_REPO", "justadvancetechnology/argocd")
	_ = os.Unsetenv("AUTH_PROVIDER")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if cfg.AuthProvider != "okta" {
		t.Errorf("AuthProvider = %q, want okta", cfg.AuthProvider)
	}
}
