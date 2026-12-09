package middleware

import (
	"context"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

// ServiceKeyStore loads service API keys from a secret store (e.g., Infisical)
// and periodically refreshes them into a ServiceAuth instance.
type ServiceKeyStore struct {
	store        secrets.SecretStore
	projectSlug  string
	environment  string
	secretPath   string
	policiesPath string
	auth         *ServiceAuth
	interval     time.Duration
	stopCh       chan struct{}
}

// ServiceKeyStoreConfig holds the Infisical coordinates for service API keys.
type ServiceKeyStoreConfig struct {
	ProjectSlug string // Infisical project slug (e.g., "jas")
	Environment string // Infisical environment (e.g., "prod")
	SecretPath  string // Path within the project (e.g., "/service-keys")
	// PoliciesPath optionally holds per-key policies, keyed by the same secret
	// name as the token. Kept separate from SecretPath because a token's value is
	// consumed verbatim as the bearer token by the bots, the MCP server and the
	// frontend, so it cannot also carry a policy document. Empty disables sidecar
	// policies.
	PoliciesPath string
}

// NewServiceKeyStore creates a store that loads keys from a SecretStore.
func NewServiceKeyStore(store secrets.SecretStore, cfg ServiceKeyStoreConfig, auth *ServiceAuth, pollInterval time.Duration) *ServiceKeyStore {
	return &ServiceKeyStore{
		store:        store,
		projectSlug:  cfg.ProjectSlug,
		environment:  cfg.Environment,
		secretPath:   cfg.SecretPath,
		policiesPath: cfg.PoliciesPath,
		auth:         auth,
		interval:     pollInterval,
		stopCh:       make(chan struct{}),
	}
}

// LoadOnce fetches keys (and any sidecar policies) from the secret store and
// refreshes ServiceAuth. Returns the number of keys loaded and any error.
func (s *ServiceKeyStore) LoadOnce(ctx context.Context) (int, error) {
	projectID, err := s.store.ResolveProjectID(ctx, s.projectSlug)
	if err != nil {
		return 0, err
	}

	secretList, err := s.store.List(ctx, projectID, s.environment, s.secretPath, secrets.WithExpandReferences())
	if err != nil {
		return 0, err
	}

	nameToKey := make(map[string]string, len(secretList))
	for _, sec := range secretList {
		if sec.Key != "" && sec.Value != "" {
			nameToKey[sec.Key] = sec.Value
		}
	}

	s.auth.RefreshWithPolicies(nameToKey, s.loadPolicies(ctx, projectID))
	return len(nameToKey), nil
}

// loadPolicies fetches the optional sidecar policies. A missing or unreadable
// policy path is not fatal: keys still load and simply keep the secure default
// of no admin capability, which is preferable to refusing to authenticate at all.
func (s *ServiceKeyStore) loadPolicies(ctx context.Context, projectID string) map[string]string {
	if s.policiesPath == "" {
		return nil
	}

	policyList, err := s.store.List(ctx, projectID, s.environment, s.policiesPath, secrets.WithExpandReferences())
	if err != nil {
		log.Warn().Err(err).Str("path", s.policiesPath).
			Msg("Could not read service key policies; keys keep their default (no admin)")
		return nil
	}

	nameToPolicy := make(map[string]string, len(policyList))
	for _, sec := range policyList {
		if sec.Key != "" && sec.Value != "" {
			nameToPolicy[sec.Key] = sec.Value
		}
	}
	return nameToPolicy
}

// StartPolling begins periodic key refresh in a background goroutine.
// Call Stop() to terminate. Safe to call after an initial LoadOnce().
func (s *ServiceKeyStore) StartPolling(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				n, err := s.LoadOnce(ctx)
				if err != nil {
					log.Error().Err(err).Msg("Failed to refresh service API keys from secret store")
				} else {
					log.Debug().Int("key_count", n).Msg("Service API keys poll completed")
				}
			case <-s.stopCh:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
}

// Stop terminates the polling goroutine.
func (s *ServiceKeyStore) Stop() {
	close(s.stopCh)
}
