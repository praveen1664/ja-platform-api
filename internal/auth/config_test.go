package auth

import (
	"os"
	"path/filepath"
	"testing"
)

func useTemporaryHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
}

func TestTokenConfig_SaveLoadDelete(t *testing.T) {
	useTemporaryHome(t)

	if _, err := LoadTokenConfig(); err == nil {
		t.Fatal("expected error loading non-existent config")
	}

	cfg := &TokenConfig{AccessToken: "at-1", IDToken: "id-1", RefreshToken: "rt-1"}
	if err := SaveTokenConfig(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}

	info, err := os.Stat(ConfigPath())
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("file permissions = %o, want 0600", perm)
	}

	loaded, err := LoadTokenConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.AccessToken != "at-1" || loaded.IDToken != "id-1" || loaded.RefreshToken != "rt-1" {
		t.Errorf("loaded = (%q, %q, %q), want (at-1, id-1, rt-1)", loaded.AccessToken, loaded.IDToken, loaded.RefreshToken)
	}

	if err := DeleteTokenConfig(); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := LoadTokenConfig(); err == nil {
		t.Fatal("expected error after delete")
	}

	if err := DeleteTokenConfig(); err != nil {
		t.Fatalf("second delete: %v", err)
	}
}

func TestTokenConfig_LoadInvalidJSON(t *testing.T) {
	useTemporaryHome(t)

	path := ConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadTokenConfig(); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}
