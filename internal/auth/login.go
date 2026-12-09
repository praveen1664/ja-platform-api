package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"
)

// How long the whole browser login flow may take before the CLI gives up waiting.
const loginFlowTimeout = 5 * time.Minute

// How long a refresh_token exchange call to the API may take.
const refreshRequestTimeout = 10 * time.Second

// Bounds on the local callback server. It serves exactly one browser redirect, but a
// half-open connection would otherwise hold the login flow open indefinitely.
const (
	callbackReadHeaderTimeout = 5 * time.Second
	callbackReadTimeout       = 30 * time.Second
	callbackWriteTimeout      = 30 * time.Second
	callbackIdleTimeout       = 60 * time.Second
)

// BrowserLauncher opens a URL in the user's browser. Overridden in tests.
var BrowserLauncher = OpenBrowser

// OpenBrowser opens the given URL in the platform's default browser.
//
// Deliberately exec.Command and not exec.CommandContext: this calls Start, not Run, and the
// browser is meant to outlive the CLI. A context here would either kill the user's browser
// or, more likely, be a parameter nobody can cancel — a check satisfied without a meaning.
//
//nolint:noctx // Start-and-detach: a cancellable context would have nothing to cancel
func OpenBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url) //nolint:gosec // G204: fixed argv per OS; the only variable is the login URL this process just built
	case "linux":
		cmd = exec.Command("xdg-open", url) //nolint:gosec // G204: fixed argv per OS; the only variable is the login URL this process just built
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url) //nolint:gosec // G204: fixed argv per OS; the only variable is the login URL this process just built
	default:
		return
	}
	_ = cmd.Start()
}

// LoginOption configures DoLogin behavior.
type LoginOption func(*loginOptions)

type loginOptions struct {
	port int // 0 = auto-assign
	log  func(format string, args ...any)
}

// WithPort fixes the callback server to a specific port.
func WithPort(port int) LoginOption {
	return func(o *loginOptions) { o.port = port }
}

// WithLogger sets the log function used during login.
func WithLogger(fn func(format string, args ...any)) LoginOption {
	return func(o *loginOptions) { o.log = fn }
}

// DoLogin performs the browser-based OAuth login flow via the JAS API.
// It starts a local callback server, opens the browser, and waits for tokens.
func DoLogin(baseURL string, opts ...LoginOption) (*TokenConfig, error) {
	o := &loginOptions{log: func(string, ...any) {}}
	for _, opt := range opts {
		opt(o)
	}

	addr := "127.0.0.1:0"
	if o.port != 0 {
		addr = fmt.Sprintf("127.0.0.1:%d", o.port)
	}

	lc := net.ListenConfig{}
	listener, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("starting callback server: %w", err)
	}
	tcpAddr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		return nil, fmt.Errorf("callback listener is not TCP: %T", listener.Addr())
	}
	port := tcpAddr.Port

	type callbackResult struct {
		accessToken  string
		idToken      string
		refreshToken string
		err          error
	}
	resultCh := make(chan callbackResult, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		if err := r.ParseForm(); err != nil {
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprint(w, "<html><body><h2>Login failed</h2><p>Could not parse form data.</p></body></html>")
			resultCh <- callbackResult{err: fmt.Errorf("parsing form: %w", err)}
			return
		}

		at := r.FormValue("access_token")
		it := r.FormValue("id_token")
		rt := r.FormValue("refresh_token")

		if at == "" || it == "" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprint(w, "<html><body><h2>Login failed</h2><p>Missing tokens.</p></body></html>")
			resultCh <- callbackResult{err: errors.New("missing access_token or id_token in callback")}
			return
		}

		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<html><body><script>window.close()</script><p>You can close this tab.</p></body></html>`)
		resultCh <- callbackResult{accessToken: at, idToken: it, refreshToken: rt}
	})

	server := &http.Server{
		Handler: mux,
		// This listens on loopback for a single browser callback, but a half-open
		// connection would still hold the login flow forever. Bounded on every phase.
		ReadHeaderTimeout: callbackReadHeaderTimeout,
		ReadTimeout:       callbackReadTimeout,
		WriteTimeout:      callbackWriteTimeout,
		IdleTimeout:       callbackIdleTimeout,
	}
	go func() { _ = server.Serve(listener) }()

	authURL := fmt.Sprintf("%s/api/v1/auth/login?port=%d", baseURL, port)

	o.log("Opening browser for authentication...")
	o.log("If the browser doesn't open, visit: %s", authURL)

	BrowserLauncher(authURL)

	var result callbackResult
	select {
	case result = <-resultCh:
	case <-time.After(loginFlowTimeout):
		_ = server.Close()
		return nil, errors.New("login timed out after 5 minutes")
	}

	// Graceful shutdown: lets the in-flight response finish writing to the browser.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)

	if result.err != nil {
		return nil, result.err
	}

	cfg := &TokenConfig{
		AccessToken:  result.accessToken,
		IDToken:      result.idToken,
		RefreshToken: result.refreshToken,
	}
	if err := SaveTokenConfig(cfg); err != nil {
		return nil, fmt.Errorf("saving tokens: %w", err)
	}

	o.log("Login successful! Tokens saved to %s", ConfigPath())
	return cfg, nil
}

// RefreshTokens exchanges a refresh token for a new access/id/refresh token set via the
// JAS API's POST /api/v1/auth/refresh, and persists the result. Used by the CLI and MCP
// server to renew an expired access token silently, without a full interactive browser
// login — the client_secret needed for this exchange never leaves the server.
func RefreshTokens(apiBase, refreshToken string) (*TokenConfig, error) {
	body, err := json.Marshal(map[string]string{"refresh_token": refreshToken})
	if err != nil {
		return nil, fmt.Errorf("encoding refresh request: %w", err)
	}

	client := &http.Client{Timeout: refreshRequestTimeout}
	req, err := http.NewRequest(http.MethodPost, apiBase+"/api/v1/auth/refresh", bytes.NewReader(body)) //nolint:noctx // own client timeout set above
	if err != nil {
		return nil, fmt.Errorf("building refresh request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling refresh endpoint: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("refresh endpoint returned HTTP %d", resp.StatusCode)
	}

	var envelope struct {
		Data TokenConfig `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, fmt.Errorf("parsing refresh response: %w", err)
	}

	if err := SaveTokenConfig(&envelope.Data); err != nil {
		return nil, fmt.Errorf("saving refreshed tokens: %w", err)
	}

	return &envelope.Data, nil
}
