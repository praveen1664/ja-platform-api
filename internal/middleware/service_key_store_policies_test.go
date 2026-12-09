package middleware

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

// pathAwareStore returns different secrets per path, so the key path and the
// sidecar policy path can be distinguished.
type pathAwareStore struct {
	byPath  map[string][]secrets.Secret
	errPath map[string]error
}

func (m *pathAwareStore) List(_ context.Context, _, _, path string, _ ...secrets.ReadOption) ([]secrets.Secret, error) {
	if err, ok := m.errPath[path]; ok {
		return nil, err
	}
	return m.byPath[path], nil
}

func (m *pathAwareStore) ResolveProjectID(_ context.Context, slugOrID string) (string, error) {
	return slugOrID, nil
}
func (m *pathAwareStore) ListProjects(context.Context) ([]secrets.Project, error) { return nil, nil }
func (m *pathAwareStore) Get(context.Context, string, string, string, string, ...secrets.ReadOption) (*secrets.Secret, error) {
	return nil, nil
}

func (m *pathAwareStore) Create(context.Context, string, string, string, string, string) (*secrets.Secret, error) {
	return nil, nil
}

func (m *pathAwareStore) Update(context.Context, string, string, string, string, string) (*secrets.Secret, error) {
	return nil, nil
}
func (m *pathAwareStore) Delete(context.Context, string, string, string, string) error { return nil }
func (m *pathAwareStore) ListFolders(context.Context, string, string, string) ([]secrets.Folder, error) {
	return nil, nil
}

func (m *pathAwareStore) CreateFolder(context.Context, string, string, string, string) (*secrets.Folder, error) {
	return nil, nil
}

func (m *pathAwareStore) DeleteFolder(context.Context, string, string, string, string) error {
	return nil
}

const (
	keysPath     = "/service-keys"
	policiesPath = "/service-key-policies"
)

// The production shape: the client-facing value stays a bare token, and the cap
// is attached from the separate policy path. This is what allows a prod key to be
// capped with no pod restart and no risk of a client sending a policy document
// as its bearer token.
func TestServiceKeyStore_LoadsSidecarPolicies(t *testing.T) {
	store := &pathAwareStore{byPath: map[string][]secrets.Secret{
		keysPath:     {{Key: "jas-agent", Value: "bare-tok"}},
		policiesPath: {{Key: "jas-agent", Value: `{"maxAdminTier":"read"}`}},
	}}

	resolver, server := newTestResolver(t, []string{"role_ja_admin"})
	defer server.Close()
	sa := NewServiceAuth(nil, resolver)
	ks := NewServiceKeyStore(store, ServiceKeyStoreConfig{
		ProjectSlug: "jas", Environment: "prod",
		SecretPath: keysPath, PoliciesPath: policiesPath,
	}, sa, time.Minute)

	n, err := ks.LoadOnce(context.Background())
	if err != nil {
		t.Fatalf("LoadOnce() error: %v", err)
	}
	if n != 1 {
		t.Fatalf("loaded %d keys, want 1", n)
	}
	if !sa.IsServiceToken("bare-tok") {
		t.Fatal("the bare client-facing token must remain valid")
	}

	user, _, err := sa.Authenticate("bare-tok", "user@test.com")
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	if got := user.MaxEffectiveAdminTier(); got != rbac.AdminTierRead {
		t.Errorf("MaxEffectiveAdminTier() = %v, want read", got)
	}
}

// The policy path is optional: a missing or unreadable policy path must not stop
// keys from loading, it just leaves them at the secure default.
func TestServiceKeyStore_PoliciesPathOptional(t *testing.T) {
	t.Run("path not configured", func(t *testing.T) {
		store := &pathAwareStore{byPath: map[string][]secrets.Secret{
			keysPath: {{Key: "jas-agent", Value: "bare-tok"}},
		}}
		sa := NewServiceAuth(nil, nil)
		ks := NewServiceKeyStore(store, ServiceKeyStoreConfig{
			ProjectSlug: "jas", Environment: "prod", SecretPath: keysPath,
		}, sa, time.Minute)

		n, err := ks.LoadOnce(context.Background())
		if err != nil {
			t.Fatalf("LoadOnce() error: %v", err)
		}
		if n != 1 || !sa.IsServiceToken("bare-tok") {
			t.Error("keys must load when no policy path is configured")
		}
	})

	t.Run("policy path unreadable", func(t *testing.T) {
		store := &pathAwareStore{
			byPath:  map[string][]secrets.Secret{keysPath: {{Key: "jas-agent", Value: "bare-tok"}}},
			errPath: map[string]error{policiesPath: errors.New("folder not found")},
		}
		sa := NewServiceAuth(nil, nil)
		ks := NewServiceKeyStore(store, ServiceKeyStoreConfig{
			ProjectSlug: "jas", Environment: "prod",
			SecretPath: keysPath, PoliciesPath: policiesPath,
		}, sa, time.Minute)

		n, err := ks.LoadOnce(context.Background())
		if err != nil {
			t.Fatalf("an unreadable policy path must not fail the load, got: %v", err)
		}
		if n != 1 || !sa.IsServiceToken("bare-tok") {
			t.Error("keys must still load when the policy path is unreadable")
		}
	})
}
