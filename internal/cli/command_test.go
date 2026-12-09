package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/auth"
)

// captureStdoutStderr swaps os.Stdout and os.Stderr for pipes while fn runs and
// returns whatever each received. Used to assert that login/auth chatter lands
// on stderr (not stdout) so piped JSON output stays clean. These code paths
// write to the OS streams directly, not the cobra command buffers, so cmd.SetOut
// alone can't observe them.
func captureStdoutStderr(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	origOut, origErr := os.Stdout, os.Stderr
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stderr pipe: %v", err)
	}
	os.Stdout, os.Stderr = outW, errW
	defer func() { os.Stdout, os.Stderr = origOut, origErr }()

	fn()

	_ = outW.Close()
	_ = errW.Close()
	outBytes, _ := io.ReadAll(outR)
	errBytes, _ := io.ReadAll(errR)
	return string(outBytes), string(errBytes)
}

// stubBrowser replaces auth.BrowserLauncher with a no-op for the duration of the test.
func stubBrowser(t *testing.T) {
	t.Helper()
	orig := auth.BrowserLauncher
	auth.BrowserLauncher = func(string) {}
	t.Cleanup(func() { auth.BrowserLauncher = orig })
}

// useTemporaryHome sets HOME to a temp directory so token config files
// are isolated from the real filesystem.
func useTemporaryHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
}

// waitForServer polls via TCP until the callback server accepts connections.
func waitForServer(t *testing.T, port int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("callback server did not start in time")
}

func TestAutoLoginOn401(t *testing.T) {
	useTemporaryHome(t)
	stubBrowser(t)

	var callCount atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount.Add(1)
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized","message":"missing authorization header"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer api.Close()

	schema := APISchema{
		Title:  "test",
		Method: "GET",
		Path:   "/test",
	}
	hostname := api.Listener.Addr().String()
	scheme := "http"
	token := ""
	idToken := ""

	admin := false
	assumeRole := ""
	cmd := BuildCommand("test", schema, &hostname, &scheme, &token, &idToken, &admin, &assumeRole, nil)

	go func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			conn, err := net.DialTimeout("tcp", "127.0.0.1:8457", 50*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		resp, err := http.PostForm("http://127.0.0.1:8457/callback", url.Values{
			"access_token": {"auto-at"},
			"id_token":     {"auto-it"},
		})
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	if c := callCount.Load(); c != 2 {
		t.Errorf("API called %d times, want 2 (initial 401 + retry)", c)
	}

	cfg, err := auth.LoadTokenConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.AccessToken != "auto-at" || cfg.IDToken != "auto-it" {
		t.Errorf("tokens = (%q, %q), want (auto-at, auto-it)", cfg.AccessToken, cfg.IDToken)
	}
}

// TestAutoLoginOn401_StdoutStaysValidJSON reproduces JA-2453: a command whose
// output is piped to jq triggers auto-login on 401. All login chatter must go to
// stderr so stdout remains a single valid JSON document.
func TestAutoLoginOn401_StdoutStaysValidJSON(t *testing.T) {
	useTemporaryHome(t)
	stubBrowser(t)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized","message":"missing authorization header"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer api.Close()

	hostname := api.Listener.Addr().String()
	scheme := "http"
	token := ""
	idToken := ""
	admin := false
	assumeRole := ""
	schema := APISchema{Title: "test", Method: "GET", Path: "/test"}
	cmd := BuildCommand("test", schema, &hostname, &scheme, &token, &idToken, &admin, &assumeRole, nil)

	stdout, stderr := captureStdoutStderr(t, func() {
		go func() {
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				conn, err := net.DialTimeout("tcp", "127.0.0.1:8457", 50*time.Millisecond)
				if err == nil {
					_ = conn.Close()
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			resp, err := http.PostForm("http://127.0.0.1:8457/callback", url.Values{
				"access_token": {"auto-at"},
				"id_token":     {"auto-it"},
			})
			if err == nil {
				_ = resp.Body.Close()
			}
		}()

		if err := cmd.Execute(); err != nil {
			t.Errorf("execute: %v", err)
		}
	})

	// stdout must be exactly the JSON payload — nothing else.
	if !json.Valid([]byte(stdout)) {
		t.Errorf("stdout is not valid JSON (jq would fail): %q", stdout)
	}
	var payload struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("stdout did not unmarshal: %v\nstdout=%q", err, stdout)
	}
	if payload.Status != "ok" {
		t.Errorf("status = %q, want ok", payload.Status)
	}

	// Login chatter must be on stderr.
	if !strings.Contains(stderr, "Not authenticated. Starting login...") {
		t.Errorf("expected 'Not authenticated' on stderr, got: %q", stderr)
	}
	if !strings.Contains(stderr, "Opening browser for authentication") {
		t.Errorf("expected browser-open message on stderr, got: %q", stderr)
	}
}

// TestAutoRefreshOn401_SkipsFullLogin: a cached refresh token lets the CLI renew
// silently on 401 instead of opening a browser for a full interactive login.
func TestAutoRefreshOn401_SkipsFullLogin(t *testing.T) {
	useTemporaryHome(t)

	var browserLaunched atomic.Bool
	origLauncher := auth.BrowserLauncher
	auth.BrowserLauncher = func(string) { browserLaunched.Store(true) }
	t.Cleanup(func() { auth.BrowserLauncher = origLauncher })

	if err := auth.SaveTokenConfig(&auth.TokenConfig{
		AccessToken:  "expired-at",
		IDToken:      "expired-it",
		RefreshToken: "valid-rt",
	}); err != nil {
		t.Fatalf("seed token config: %v", err)
	}

	var apiCalls atomic.Int32
	var refreshCalls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/refresh" {
			refreshCalls.Add(1)
			var req struct {
				RefreshToken string `json:"refresh_token"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.RefreshToken != "valid-rt" {
				t.Errorf("refresh_token = %q, want valid-rt", req.RefreshToken)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": map[string]string{
					"access_token":  "refreshed-at",
					"id_token":      "refreshed-it",
					"refresh_token": "refreshed-rt",
				},
			})
			return
		}

		apiCalls.Add(1)
		if r.Header.Get("Authorization") != "Bearer refreshed-at" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer api.Close()

	schema := APISchema{Title: "test", Method: "GET", Path: "/test"}
	hostname := api.Listener.Addr().String()
	scheme := "http"
	token := ""
	idToken := ""
	admin := false
	assumeRole := ""
	cmd := BuildCommand("test", schema, &hostname, &scheme, &token, &idToken, &admin, &assumeRole, nil)

	// If the code under test still falls back to a full browser login (the RED
	// state), that starts a callback server on 8457 that would otherwise block
	// for the full 5-minute login timeout and wedge every later test that binds
	// the same port. Unblock it unconditionally on cleanup.
	t.Cleanup(func() {
		resp, err := http.PostForm("http://127.0.0.1:8457/callback", url.Values{
			"access_token": {"cleanup-at"},
			"id_token":     {"cleanup-it"},
		})
		if err == nil {
			_ = resp.Body.Close()
		}
	})

	doneCh := make(chan error, 1)
	go func() { doneCh <- cmd.Execute() }()

	select {
	case err := <-doneCh:
		if err != nil {
			t.Fatalf("execute: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("command did not complete within 3s — likely fell back to a full browser login instead of refreshing silently")
	}

	if c := apiCalls.Load(); c != 2 {
		t.Errorf("API called %d times, want 2 (initial 401 + retry)", c)
	}
	if c := refreshCalls.Load(); c != 1 {
		t.Errorf("refresh endpoint called %d times, want 1", c)
	}
	if browserLaunched.Load() {
		t.Error("browser should not have been launched — refresh should have succeeded silently")
	}

	cfg, err := auth.LoadTokenConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.AccessToken != "refreshed-at" || cfg.RefreshToken != "refreshed-rt" {
		t.Errorf("tokens = (%q, %q), want (refreshed-at, refreshed-rt)", cfg.AccessToken, cfg.RefreshToken)
	}
}

// TestAutoLoginOn401_RefreshFails_FallsBackToFullLogin: a dead refresh token
// (expired/revoked) must still fall back to the full interactive browser login,
// exactly like having no refresh token at all.
func TestAutoLoginOn401_RefreshFails_FallsBackToFullLogin(t *testing.T) {
	useTemporaryHome(t)
	stubBrowser(t)

	if err := auth.SaveTokenConfig(&auth.TokenConfig{
		AccessToken:  "expired-at",
		IDToken:      "expired-it",
		RefreshToken: "dead-rt",
	}); err != nil {
		t.Fatalf("seed token config: %v", err)
	}

	var apiCalls atomic.Int32
	var refreshCalls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/refresh" {
			refreshCalls.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}

		apiCalls.Add(1)
		if r.Header.Get("Authorization") != "Bearer full-login-at" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer api.Close()

	schema := APISchema{Title: "test", Method: "GET", Path: "/test"}
	hostname := api.Listener.Addr().String()
	scheme := "http"
	token := ""
	idToken := ""
	admin := false
	assumeRole := ""
	cmd := BuildCommand("test", schema, &hostname, &scheme, &token, &idToken, &admin, &assumeRole, nil)

	go func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			conn, err := net.DialTimeout("tcp", "127.0.0.1:8457", 50*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		resp, err := http.PostForm("http://127.0.0.1:8457/callback", url.Values{
			"access_token": {"full-login-at"},
			"id_token":     {"full-login-it"},
		})
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	if c := refreshCalls.Load(); c != 1 {
		t.Errorf("refresh endpoint called %d times, want 1", c)
	}
	if c := apiCalls.Load(); c != 2 {
		t.Errorf("API called %d times, want 2 (initial 401 + retry after full login)", c)
	}
}

func TestNoAutoLoginWithExplicitTokens(t *testing.T) {
	useTemporaryHome(t)

	var callCount atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	}))
	defer api.Close()

	schema := APISchema{
		Title:  "test",
		Method: "GET",
		Path:   "/test",
	}
	hostname := api.Listener.Addr().String()
	scheme := "http"
	token := "explicit-bad-token"
	idToken := "explicit-bad-id"

	admin := false
	assumeRole := ""
	cmd := BuildCommand("test", schema, &hostname, &scheme, &token, &idToken, &admin, &assumeRole, nil)

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error for 401")
	}

	if c := callCount.Load(); c != 1 {
		t.Errorf("API called %d times, want 1 (no retry with explicit tokens)", c)
	}
}

func TestFetchRemoteSchemas(t *testing.T) {
	envelope := &SchemaEnvelope{
		SchemaVersion: "1.0.0",
		Groups: map[string]GroupMeta{
			"app": {Description: "App operations"},
		},
		Schemas: map[string]json.RawMessage{
			"list-apps": json.RawMessage(`{
				"$id":"list-apps","title":"List Apps","description":"List applications",
				"cli":{"path":"app list"},"method":"GET","path":"/api/v1/deploy/apps",
				"parameters":{"query":{"properties":{"group":{"type":"string","description":"Filter by group"}}}}
			}`),
		},
	}
	body, _ := json.Marshal(envelope)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/infra/schemas/all" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	result, err := FetchRemoteSchemas(server.URL)
	if err != nil {
		t.Fatalf("FetchRemoteSchemas() error = %v", err)
	}

	if result.SchemaVersion != "1.0.0" {
		t.Errorf("schema_version = %q, want %q", result.SchemaVersion, "1.0.0")
	}

	if len(result.Schemas) != 1 {
		t.Fatalf("got %d schemas, want 1", len(result.Schemas))
	}

	var s APISchema
	if err := json.Unmarshal(result.Schemas["list-apps"], &s); err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}

	if s.CLI.Path != "app list" {
		t.Errorf("cli.path = %q, want %q", s.CLI.Path, "app list")
	}
}

func TestFetchRemoteSchemas_Error(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	_, err := FetchRemoteSchemas(server.URL)
	if err == nil {
		t.Fatal("expected error for 500 response, got nil")
	}
}

func TestSchemaCacheRoundtrip(t *testing.T) {
	useTemporaryHome(t)

	env := &SchemaEnvelope{
		SchemaVersion: "1.0.0",
		Groups: map[string]GroupMeta{
			"app": {Description: "App operations"},
		},
		Schemas: map[string]json.RawMessage{
			"list-apps": json.RawMessage(`{"title":"List Apps"}`),
		},
	}

	if err := SaveSchemasToCache(env); err != nil {
		t.Fatalf("save: %v", err)
	}

	loaded, err := LoadCachedSchemas()
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if loaded.SchemaVersion != "1.0.0" {
		t.Errorf("schema_version = %q, want %q", loaded.SchemaVersion, "1.0.0")
	}
	if len(loaded.Schemas) != 1 {
		t.Errorf("schema count = %d, want 1", len(loaded.Schemas))
	}
	if loaded.Groups["app"].Description != "App operations" {
		t.Errorf("group description = %q, want %q", loaded.Groups["app"].Description, "App operations")
	}
}

func TestLoadCachedSchemas_OldFormat(t *testing.T) {
	useTemporaryHome(t)

	oldData := []byte(`{"list-apps":{"title":"List Apps"}}`)
	path := SchemaCachePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, oldData, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	loaded, err := LoadCachedSchemas()
	if err != nil {
		t.Fatalf("load should not error: %v", err)
	}

	if loaded.IsValid() {
		t.Error("old format cache should not be valid (empty SchemaVersion or no Schemas)")
	}
}

func TestLoadSchemas_NilOnCacheMiss(t *testing.T) {
	useTemporaryHome(t)

	result := LoadSchemas("nonexistent.example.com", "https")
	if result != nil {
		t.Error("expected nil when no cache exists, got non-nil")
	}
}

func TestLoadSchemas_ReturnsEnvelopeFromCache(t *testing.T) {
	useTemporaryHome(t)

	env := &SchemaEnvelope{
		SchemaVersion: "1.0.0",
		Groups: map[string]GroupMeta{
			"app": {Description: "App operations"},
		},
		Schemas: map[string]json.RawMessage{
			"list-apps": json.RawMessage(`{"title":"List Apps","cli":{"path":"app list"}}`),
		},
	}
	if err := SaveSchemasToCache(env); err != nil {
		t.Fatalf("save: %v", err)
	}

	result := LoadSchemas("nonexistent.example.com", "https")
	if result == nil {
		t.Fatal("expected envelope from cache, got nil")
	}
	if result.SchemaVersion != "1.0.0" {
		t.Errorf("schema_version = %q, want %q", result.SchemaVersion, "1.0.0")
	}
	if len(result.Schemas) != 1 {
		t.Errorf("schema count = %d, want 1", len(result.Schemas))
	}
}

func TestLoadSchemas_InvalidCacheTreatedAsMiss(t *testing.T) {
	useTemporaryHome(t)

	path := SchemaCachePath()
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = os.WriteFile(path, []byte(`{"list-apps":{"title":"x"}}`), 0o600)

	result := LoadSchemas("nonexistent.example.com", "https")
	if result != nil {
		t.Error("expected nil for invalid cache, got non-nil")
	}
}

func TestLoadSchemas_SkipsBackgroundRefreshOnComplete(t *testing.T) {
	useTemporaryHome(t)

	env := &SchemaEnvelope{
		SchemaVersion: "1.0.0",
		Groups:        map[string]GroupMeta{"app": {Description: "App operations"}},
		Schemas:       map[string]json.RawMessage{"list-apps": json.RawMessage(`{"title":"x","cli":{"path":"app list"}}`)},
	}
	if err := SaveSchemasToCache(env); err != nil {
		t.Fatalf("save: %v", err)
	}

	origArgs := os.Args
	os.Args = []string{"jas", "__complete", "app"}
	t.Cleanup(func() { os.Args = origArgs })

	result := LoadSchemas("nonexistent.example.com", "https")
	if result == nil {
		t.Fatal("expected envelope from cache, got nil")
	}
}

func TestBuildCommand_ClientTypeHeader(t *testing.T) {
	useTemporaryHome(t)

	var gotClientType string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotClientType = r.Header.Get("X-Client-Type")
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	defer api.Close()

	schema := APISchema{
		Title:  "test",
		Method: "GET",
		Path:   "/test",
	}
	hostname := api.Listener.Addr().String()
	scheme := "http"
	token := "test-token"
	idToken := "test-id"

	admin := false
	assumeRole := ""
	cmd := BuildCommand("test", schema, &hostname, &scheme, &token, &idToken, &admin, &assumeRole, nil)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	if gotClientType != "cli" {
		t.Errorf("X-Client-Type = %q, want %q", gotClientType, "cli")
	}
}
