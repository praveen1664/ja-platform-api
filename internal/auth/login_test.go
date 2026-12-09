package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func stubBrowser(t *testing.T) {
	t.Helper()
	orig := BrowserLauncher
	BrowserLauncher = func(string) {}
	t.Cleanup(func() { BrowserLauncher = orig })
}

func TestDoLogin(t *testing.T) {
	useTemporaryHome(t)
	stubBrowser(t)

	const port = 18457
	errCh := make(chan error, 1)
	go func() {
		_, err := DoLogin("http://unused", WithPort(port))
		errCh <- err
	}()

	// Wait for server to be ready
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.PostForm(fmt.Sprintf("http://127.0.0.1:%d/callback", port), url.Values{
			"access_token":  {"browser-at"},
			"id_token":      {"browser-it"},
			"refresh_token": {"browser-rt"},
		})
		if err == nil {
			_ = resp.Body.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("DoLogin: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for DoLogin")
	}

	cfg, err := LoadTokenConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.AccessToken != "browser-at" || cfg.IDToken != "browser-it" || cfg.RefreshToken != "browser-rt" {
		t.Errorf("tokens = (%q, %q, %q), want (browser-at, browser-it, browser-rt)", cfg.AccessToken, cfg.IDToken, cfg.RefreshToken)
	}
}

func TestDoLogin_MissingTokens(t *testing.T) {
	useTemporaryHome(t)
	stubBrowser(t)

	const port = 18458
	errCh := make(chan error, 1)
	go func() {
		_, err := DoLogin("http://unused", WithPort(port))
		errCh <- err
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.PostForm(fmt.Sprintf("http://127.0.0.1:%d/callback", port), url.Values{
			"access_token": {"at-only"},
		})
		if err == nil {
			_ = resp.Body.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("expected 'missing' error, got: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out")
	}
}

func TestDoLogin_RejectsGet(t *testing.T) {
	useTemporaryHome(t)
	stubBrowser(t)

	const port = 18459
	errCh := make(chan error, 1)
	go func() {
		_, err := DoLogin("http://unused", WithPort(port))
		errCh <- err
	}()

	deadline := time.Now().Add(2 * time.Second)
	var getResp *http.Response
	for time.Now().Before(deadline) {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/callback", port))
		if err == nil {
			getResp = resp
			_ = resp.Body.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if getResp == nil {
		t.Fatal("could not connect to callback server")
	}
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET status = %d, want 405", getResp.StatusCode)
	}

	// Send valid POST so the goroutine exits cleanly.
	resp, err := http.PostForm(fmt.Sprintf("http://127.0.0.1:%d/callback", port), url.Values{
		"access_token": {"a"},
		"id_token":     {"b"},
	})
	if err != nil {
		t.Fatalf("cleanup POST: %v", err)
	}
	_ = resp.Body.Close()

	select {
	case <-errCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out")
	}
}

func TestRefreshTokens(t *testing.T) {
	useTemporaryHome(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/auth/refresh" {
			t.Errorf("path = %q", r.URL.Path)
		}
		var req struct {
			RefreshToken string `json:"refresh_token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.RefreshToken != "old-rt" {
			t.Errorf("refresh_token = %q, want old-rt", req.RefreshToken)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"data": map[string]string{
				"access_token":  "new-at",
				"id_token":      "new-it",
				"refresh_token": "new-rt",
			},
		})
	}))
	defer server.Close()

	cfg, err := RefreshTokens(server.URL, "old-rt")
	if err != nil {
		t.Fatalf("RefreshTokens: %v", err)
	}
	if cfg.AccessToken != "new-at" || cfg.IDToken != "new-it" || cfg.RefreshToken != "new-rt" {
		t.Errorf("tokens = (%q, %q, %q), want (new-at, new-it, new-rt)", cfg.AccessToken, cfg.IDToken, cfg.RefreshToken)
	}

	loaded, err := LoadTokenConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.AccessToken != "new-at" || loaded.RefreshToken != "new-rt" {
		t.Errorf("persisted tokens = (%q, %q), want (new-at, new-rt)", loaded.AccessToken, loaded.RefreshToken)
	}
}

func TestRefreshTokens_ProviderRejects(t *testing.T) {
	useTemporaryHome(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":   "invalid_grant",
			"message": "refresh token rejected by provider",
		})
	}))
	defer server.Close()

	if _, err := RefreshTokens(server.URL, "expired-rt"); err == nil {
		t.Fatal("expected error for rejected refresh token")
	}

	if _, err := LoadTokenConfig(); err == nil {
		t.Error("token file should not have been written on refresh failure")
	}
}
