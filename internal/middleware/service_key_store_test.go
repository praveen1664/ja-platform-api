package middleware

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

// mockSecretStore implements secrets.SecretStore for testing.
type mockSecretStore struct {
	secrets   []secrets.Secret
	listErr   error
	callCount atomic.Int32 // atomic: List runs in the background polling goroutine
}

func (m *mockSecretStore) List(_ context.Context, _, _, _ string, _ ...secrets.ReadOption) ([]secrets.Secret, error) {
	m.callCount.Add(1)
	return m.secrets, m.listErr
}

func (m *mockSecretStore) ResolveProjectID(_ context.Context, slugOrID string) (string, error) {
	return slugOrID, nil
}

// Unused interface methods — stubs for compilation.
func (m *mockSecretStore) ListProjects(context.Context) ([]secrets.Project, error) { return nil, nil }

func (m *mockSecretStore) Get(context.Context, string, string, string, string, ...secrets.ReadOption) (*secrets.Secret, error) {
	return nil, nil
}

func (m *mockSecretStore) Create(context.Context, string, string, string, string, string) (*secrets.Secret, error) {
	return nil, nil
}

func (m *mockSecretStore) Update(context.Context, string, string, string, string, string) (*secrets.Secret, error) {
	return nil, nil
}
func (m *mockSecretStore) Delete(context.Context, string, string, string, string) error { return nil }
func (m *mockSecretStore) ListFolders(context.Context, string, string, string) ([]secrets.Folder, error) {
	return nil, nil
}

func (m *mockSecretStore) CreateFolder(context.Context, string, string, string, string) (*secrets.Folder, error) {
	return nil, nil
}

func (m *mockSecretStore) DeleteFolder(context.Context, string, string, string, string) error {
	return nil
}

func TestServiceKeyStore_LoadOnce(t *testing.T) {
	store := &mockSecretStore{
		secrets: []secrets.Secret{
			{Key: "agent-slack", Value: "key-abc"},
			{Key: "agent-linear", Value: "key-def"},
		},
	}

	sa := NewServiceAuth(nil, nil)
	cfg := ServiceKeyStoreConfig{ProjectSlug: "jas", Environment: "prod", SecretPath: "/service-keys"}
	ks := NewServiceKeyStore(store, cfg, sa, time.Minute)

	n, err := ks.LoadOnce(context.Background())
	if err != nil {
		t.Fatalf("LoadOnce() error: %v", err)
	}
	if n != 2 {
		t.Errorf("LoadOnce() loaded %d keys, want 2", n)
	}

	if !sa.IsServiceToken("key-abc") {
		t.Error("expected key-abc to be valid after load")
	}
	if !sa.IsServiceToken("key-def") {
		t.Error("expected key-def to be valid after load")
	}
}

func TestServiceKeyStore_LoadOnce_SkipsEmptyEntries(t *testing.T) {
	store := &mockSecretStore{
		secrets: []secrets.Secret{
			{Key: "valid-svc", Value: "valid-key"},
			{Key: "", Value: "no-name"},
			{Key: "no-value", Value: ""},
		},
	}

	sa := NewServiceAuth(nil, nil)
	cfg := ServiceKeyStoreConfig{ProjectSlug: "jas", Environment: "prod", SecretPath: "/service-keys"}
	ks := NewServiceKeyStore(store, cfg, sa, time.Minute)

	n, err := ks.LoadOnce(context.Background())
	if err != nil {
		t.Fatalf("LoadOnce() error: %v", err)
	}
	if n != 1 {
		t.Errorf("LoadOnce() loaded %d keys, want 1 (should skip empty)", n)
	}
}

func TestServiceKeyStore_Polling(t *testing.T) {
	store := &mockSecretStore{
		secrets: []secrets.Secret{
			{Key: "svc", Value: "key1"},
		},
	}

	sa := NewServiceAuth(nil, nil)
	cfg := ServiceKeyStoreConfig{ProjectSlug: "jas", Environment: "prod", SecretPath: "/service-keys"}
	ks := NewServiceKeyStore(store, cfg, sa, 10*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initial load
	_, _ = ks.LoadOnce(ctx)
	initialCalls := store.callCount.Load()

	// Start polling
	ks.StartPolling(ctx)
	time.Sleep(50 * time.Millisecond)
	ks.Stop()

	if store.callCount.Load() <= initialCalls {
		t.Errorf("polling did not trigger additional loads (calls: %d, initial: %d)", store.callCount.Load(), initialCalls)
	}
}

// TestServiceKeyStore_Stop_HaltsPolling verifies that Stop() terminates the
// polling goroutine — the contract the server's graceful-shutdown path relies on.
// It mirrors production: StartPolling with a never-cancelled context so only
// Stop() can end the goroutine.
func TestServiceKeyStore_Stop_HaltsPolling(t *testing.T) {
	store := &mockSecretStore{
		secrets: []secrets.Secret{
			{Key: "svc", Value: "key1"},
		},
	}

	sa := NewServiceAuth(nil, nil)
	cfg := ServiceKeyStoreConfig{ProjectSlug: "jas", Environment: "prod", SecretPath: "/service-keys"}
	ks := NewServiceKeyStore(store, cfg, sa, 10*time.Millisecond)

	ks.StartPolling(context.Background())
	time.Sleep(50 * time.Millisecond)
	ks.Stop()

	// Let any in-flight poll settle, then snapshot the count.
	time.Sleep(30 * time.Millisecond)
	afterStop := store.callCount.Load()

	// No further polls should occur once the goroutine has stopped.
	time.Sleep(50 * time.Millisecond)
	if got := store.callCount.Load(); got != afterStop {
		t.Errorf("polling continued after Stop(): count went from %d to %d", afterStop, got)
	}
}

func TestServiceKeyStore_LoadOnce_ReplacesOldKeys(t *testing.T) {
	store := &mockSecretStore{
		secrets: []secrets.Secret{
			{Key: "svc-old", Value: "old-key"},
		},
	}

	sa := NewServiceAuth(nil, nil)
	cfg := ServiceKeyStoreConfig{ProjectSlug: "jas", Environment: "prod", SecretPath: "/service-keys"}
	ks := NewServiceKeyStore(store, cfg, sa, time.Minute)

	// Load initial keys
	_, _ = ks.LoadOnce(context.Background())
	if !sa.IsServiceToken("old-key") {
		t.Fatal("old-key should be valid after first load")
	}

	// Change secrets and reload
	store.secrets = []secrets.Secret{
		{Key: "svc-new", Value: "new-key"},
	}
	_, _ = ks.LoadOnce(context.Background())

	if sa.IsServiceToken("old-key") {
		t.Error("old-key should be invalid after second load")
	}
	if !sa.IsServiceToken("new-key") {
		t.Error("new-key should be valid after second load")
	}
}
