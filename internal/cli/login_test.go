package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/auth"
)

func TestLoginCmd_ManualTokens(t *testing.T) {
	useTemporaryHome(t)

	cmd := NewLoginCmd()
	cmd.SetArgs([]string{"--access-token", "manual-at", "--id-token", "manual-it"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	cfg, err := auth.LoadTokenConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.AccessToken != "manual-at" || cfg.IDToken != "manual-it" {
		t.Errorf("tokens = (%q, %q), want (manual-at, manual-it)", cfg.AccessToken, cfg.IDToken)
	}
}

func TestLoginCmd_PartialTokensFails(t *testing.T) {
	cmd := NewLoginCmd()
	cmd.SetArgs([]string{"--access-token", "only-at"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "both --access-token and --id-token") {
		t.Fatalf("expected 'both' error, got: %v", err)
	}
}

func TestLogoutCmd(t *testing.T) {
	useTemporaryHome(t)
	if err := auth.SaveTokenConfig(&auth.TokenConfig{AccessToken: "a", IDToken: "b"}); err != nil {
		t.Fatalf("setup: %v", err)
	}

	if err := NewLogoutCmd().Execute(); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := auth.LoadTokenConfig(); err == nil {
		t.Fatal("config should be gone after logout")
	}
}

func TestLogoutCmd_Idempotent(t *testing.T) {
	useTemporaryHome(t)

	if err := NewLogoutCmd().Execute(); err != nil {
		t.Fatalf("logout with no config: %v", err)
	}
}

func TestDoAPILogin(t *testing.T) {
	useTemporaryHome(t)
	stubBrowser(t)

	errCh := make(chan error, 1)
	go func() { errCh <- DoAPILogin("http://unused") }()
	waitForServer(t, 8457)

	resp, err := http.PostForm("http://127.0.0.1:8457/callback", url.Values{
		"access_token": {"browser-at"},
		"id_token":     {"browser-it"},
	})
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	select {
	case runErr := <-errCh:
		if runErr != nil {
			t.Fatalf("DoAPILogin: %v", runErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for DoAPILogin")
	}

	cfg, err := auth.LoadTokenConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.AccessToken != "browser-at" || cfg.IDToken != "browser-it" {
		t.Errorf("tokens = (%q, %q), want (browser-at, browser-it)", cfg.AccessToken, cfg.IDToken)
	}
}

func TestRefreshSchemasOnLogin_PrintsCommandCount(t *testing.T) {
	useTemporaryHome(t)
	t.Setenv("JAS_HOSTNAME", "")

	envelope := &SchemaEnvelope{
		SchemaVersion: "2.0.0",
		Groups:        map[string]GroupMeta{"app": {Description: "App ops"}},
		Schemas: map[string]json.RawMessage{
			"list-apps": json.RawMessage(`{"title":"List Apps","cli":{"path":"app list"}}`),
			"get-app":   json.RawMessage(`{"title":"Get App","cli":{"path":"app config get"}}`),
			"no-cli":    json.RawMessage(`{"title":"No CLI Path"}`),
		},
	}
	body, _ := json.Marshal(envelope)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer server.Close()

	u, _ := url.Parse(server.URL)

	stdout, stderr := captureStdoutStderr(t, func() {
		RefreshSchemasOnLogin(u.Host, "http")
	})

	// The "Schema cache refreshed" status is not output data; it must go to
	// stderr so it never pollutes a piped JSON stream (JA-2453).
	if stdout != "" {
		t.Errorf("schema refresh wrote to stdout (must be empty): %q", stdout)
	}
	if !strings.Contains(stderr, "Schema cache refreshed") || !strings.Contains(stderr, "2 commands available") {
		t.Errorf("expected refresh status with count on stderr, got: %q", stderr)
	}

	cached, err := LoadCachedSchemas()
	if err != nil {
		t.Fatalf("cache not written: %v", err)
	}
	if cached.SchemaVersion != "2.0.0" {
		t.Errorf("schema_version = %q, want %q", cached.SchemaVersion, "2.0.0")
	}
	if len(cached.Schemas) != 3 {
		t.Errorf("schema count = %d, want 3", len(cached.Schemas))
	}
}

// TestDoAPILogin_WritesToStderr asserts the browser-login progress messages
// land on stderr, not stdout — the core of JA-2453.
func TestDoAPILogin_WritesToStderr(t *testing.T) {
	useTemporaryHome(t)
	stubBrowser(t)

	stdout, stderr := captureStdoutStderr(t, func() {
		errCh := make(chan error, 1)
		go func() { errCh <- DoAPILogin("http://unused") }()
		waitForServer(t, 8457)

		resp, err := http.PostForm("http://127.0.0.1:8457/callback", url.Values{
			"access_token": {"browser-at"},
			"id_token":     {"browser-it"},
		})
		if err != nil {
			t.Errorf("POST: %v", err)
			return
		}
		_ = resp.Body.Close()

		select {
		case err := <-errCh:
			if err != nil {
				t.Errorf("DoAPILogin: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("timed out waiting for DoAPILogin")
		}
	})

	if stdout != "" {
		t.Errorf("login wrote to stdout (must be empty): %q", stdout)
	}
	if !strings.Contains(stderr, "Opening browser for authentication") {
		t.Errorf("expected browser-open message on stderr, got: %q", stderr)
	}
	if !strings.Contains(stderr, "Login successful") {
		t.Errorf("expected success message on stderr, got: %q", stderr)
	}
}

// TestLoginCmd_ManualTokens_WritesToStderr asserts the "Tokens saved to" status
// from manual-token login goes to stderr, not stdout.
func TestLoginCmd_ManualTokens_WritesToStderr(t *testing.T) {
	useTemporaryHome(t)

	stdout, stderr := captureStdoutStderr(t, func() {
		cmd := NewLoginCmd()
		cmd.SetArgs([]string{"--access-token", "manual-at", "--id-token", "manual-it"})
		if err := cmd.Execute(); err != nil {
			t.Errorf("execute: %v", err)
		}
	})

	if stdout != "" {
		t.Errorf("login cmd wrote to stdout (must be empty): %q", stdout)
	}
	if !strings.Contains(stderr, "Tokens saved to") {
		t.Errorf("expected 'Tokens saved to' on stderr, got: %q", stderr)
	}
}

func TestSaveSchemasToCache_AtomicWrite(t *testing.T) {
	useTemporaryHome(t)

	// Write initial valid cache
	initial := &SchemaEnvelope{
		SchemaVersion: "1.0.0",
		Groups:        map[string]GroupMeta{"app": {Description: "App ops"}},
		Schemas: map[string]json.RawMessage{
			"list-apps": json.RawMessage(`{"title":"List Apps"}`),
		},
	}
	if err := SaveSchemasToCache(initial); err != nil {
		t.Fatalf("initial save failed: %v", err)
	}

	// Overwrite with new data
	updated := &SchemaEnvelope{
		SchemaVersion: "2.0.0",
		Groups:        map[string]GroupMeta{"app": {Description: "Manage apps"}},
		Schemas: map[string]json.RawMessage{
			"list-apps": json.RawMessage(`{"title":"List Apps"}`),
			"app-sync":  json.RawMessage(`{"title":"Sync App"}`),
		},
	}
	if err := SaveSchemasToCache(updated); err != nil {
		t.Fatalf("update save failed: %v", err)
	}

	// Verify the updated data is readable
	cached, err := LoadCachedSchemas()
	if err != nil {
		t.Fatalf("load after update failed: %v", err)
	}
	if cached.SchemaVersion != "2.0.0" {
		t.Errorf("schema_version = %q, want %q", cached.SchemaVersion, "2.0.0")
	}
	if len(cached.Schemas) != 2 {
		t.Errorf("schema count = %d, want 2", len(cached.Schemas))
	}

	// Verify no temp files were left behind
	dir := strings.TrimSuffix(SchemaCachePath(), "schemas.json")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".schemas-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}
