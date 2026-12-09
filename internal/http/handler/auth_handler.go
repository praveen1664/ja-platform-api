package handler

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/config"
)

// OIDC discovery happens at boot and on the callback path; both need a bound.
const oidcDiscoveryTimeout = 15 * time.Second

// OAuth state entropy, in bytes.
const stateEntropyBytes = 32

const stateExpiry = 10 * time.Minute

// oidcEndpoints holds the discovered OIDC endpoints from the issuer.
type oidcEndpoints struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
}

// AuthHandler handles OAuth login flow for CLI authentication.
// It acts as an OAuth confidential client, exchanging authorization codes
// for tokens server-side using the client secret.
type AuthHandler struct {
	cfg        config.OIDCProviderConfig
	endpoints  oidcEndpoints
	states     sync.Map // state string -> *pendingLogin
	httpClient *http.Client
}

type pendingLogin struct {
	Port      int
	CreatedAt time.Time
}

// NewAuthHandler creates a new auth handler.
// It discovers OIDC endpoints from the issuer's well-known configuration.
func NewAuthHandler(cfg config.OIDCProviderConfig) (*AuthHandler, error) {
	h := &AuthHandler{
		cfg:        cfg,
		httpClient: http.DefaultClient,
	}

	if cfg.ClientSecret != "" {
		endpoints, err := discoverOIDCEndpoints(cfg.Issuer)
		if err != nil {
			return nil, fmt.Errorf("OIDC discovery for %s: %w", cfg.Issuer, err)
		}
		h.endpoints = endpoints
		log.Info().
			Str("authorization_endpoint", endpoints.AuthorizationEndpoint).
			Str("token_endpoint", endpoints.TokenEndpoint).
			Msg("OIDC endpoints discovered")
	}

	return h, nil
}

// isLoopbackHost reports whether the host is a loopback address or "localhost".
func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// discoverOIDCEndpoints fetches the OIDC configuration from the issuer's well-known endpoint.
//
// The issuer comes from configuration, not from a request, but this is still the call that
// decides where every subsequent token exchange goes: it is refused unless it is https, and
// it is bounded, because a hung discovery at boot is an API that never becomes ready.
func discoverOIDCEndpoints(issuer string) (oidcEndpoints, error) {
	parsed, err := url.Parse(strings.TrimRight(issuer, "/"))
	if err != nil {
		return oidcEndpoints{}, fmt.Errorf("invalid OIDC issuer %q: %w", issuer, err)
	}
	if parsed.Host == "" {
		return oidcEndpoints{}, fmt.Errorf("OIDC issuer must be an absolute URL, got %q", issuer)
	}
	// https everywhere except loopback. Plain http to a loopback address never leaves the
	// machine, which is what a local identity provider and the tests use; anywhere else,
	// http means the discovery document that names the token endpoint is modifiable in
	// transit, and every token exchange after it goes wherever that document says.
	if parsed.Scheme != "https" && !isLoopbackHost(parsed.Hostname()) {
		return oidcEndpoints{}, fmt.Errorf("OIDC issuer must be an https URL, got %q", issuer)
	}
	discoveryURL := parsed.String() + "/.well-known/openid-configuration"

	ctx, cancel := context.WithTimeout(context.Background(), oidcDiscoveryTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discoveryURL, http.NoBody)
	if err != nil {
		return oidcEndpoints{}, fmt.Errorf("building OIDC discovery request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return oidcEndpoints{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return oidcEndpoints{}, fmt.Errorf("discovery returned HTTP %d", resp.StatusCode)
	}

	var endpoints oidcEndpoints
	if err := json.NewDecoder(resp.Body).Decode(&endpoints); err != nil {
		return oidcEndpoints{}, err
	}

	if endpoints.AuthorizationEndpoint == "" || endpoints.TokenEndpoint == "" {
		return oidcEndpoints{}, errors.New("discovery response missing authorization_endpoint or token_endpoint")
	}

	return endpoints, nil
}

// RegisterRoutes registers auth routes on the given mux.
func (h *AuthHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/config", h.ServeAuthConfig)
	mux.HandleFunc("GET /api/v1/auth/login", h.ServeLogin)
	mux.HandleFunc("GET /api/v1/auth/callback", h.ServeCallback)
	mux.HandleFunc("POST /api/v1/auth/refresh", h.ServeRefresh)
}

// ServeAuthConfig handles GET /api/v1/auth/config.
func (h *AuthHandler) ServeAuthConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]string{
		"provider":  h.cfg.Name,
		"issuer":    h.cfg.Issuer,
		"client_id": h.cfg.ClientID,
	})
}

// ServeLogin handles GET /api/v1/auth/login?port=PORT
// Initiates the OAuth flow by redirecting the browser to the configured OIDC provider.
func (h *AuthHandler) ServeLogin(w http.ResponseWriter, r *http.Request) {
	if h.cfg.ClientSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "not_configured",
			"CLI authentication is not configured (missing OIDC client secret)")
		return
	}

	portStr := r.URL.Query().Get("port")
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid or missing port parameter")
		return
	}

	h.cleanupExpiredStates()

	state, err := generateRandomString(stateEntropyBytes)
	if err != nil {
		log.Error().Err(err).Msg("Failed to generate OAuth state")
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate state")
		return
	}

	h.states.Store(state, &pendingLogin{Port: port, CreatedAt: time.Now()})

	redirectURI := requestBaseURL(r) + "/api/v1/auth/callback"

	authURL := h.endpoints.AuthorizationEndpoint + "?" + url.Values{
		"client_id":     {h.cfg.ClientID},
		"redirect_uri":  {redirectURI},
		"response_type": {"code"},
		"scope":         {"openid profile email groups offline_access"},
		"state":         {state},
	}.Encode()

	http.Redirect(w, r, authURL, http.StatusFound)
}

// ServeCallback handles GET /api/v1/auth/callback?code=...&state=...
// Exchanges the authorization code for tokens and delivers them to the CLI.
func (h *AuthHandler) ServeCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")

	// Check for provider error response
	if errCode := r.URL.Query().Get("error"); errCode != "" {
		errDesc := r.URL.Query().Get("error_description")
		h.states.Delete(state)
		renderErrorPage(w, "Authentication failed: "+errCode+" — "+errDesc)
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		renderErrorPage(w, "Missing authorization code.")
		return
	}

	// Look up and remove state
	val, ok := h.states.LoadAndDelete(state)
	if !ok {
		renderErrorPage(w, "Invalid or expired login session. Please try again.")
		return
	}
	pending, ok := val.(*pendingLogin)
	if !ok {
		renderErrorPage(w, "Invalid login session. Please try again.")
		return
	}

	if time.Since(pending.CreatedAt) > stateExpiry {
		renderErrorPage(w, "Login session expired. Please try again.")
		return
	}

	// Exchange authorization code for tokens
	redirectURI := requestBaseURL(r) + "/api/v1/auth/callback"
	accessToken, idToken, refreshToken, err := h.exchangeCode(r.Context(), code, redirectURI)
	if err != nil {
		log.Error().Err(err).Msg("Token exchange failed")
		renderErrorPage(w, "Token exchange failed. Please try again.")
		return
	}

	renderCallbackPage(w, pending.Port, accessToken, idToken, refreshToken)
}

// exchangeCode exchanges an authorization code for tokens via the provider token endpoint.
func (h *AuthHandler) exchangeCode(ctx context.Context, code, redirectURI string) (accessToken, idToken, refreshToken string, err error) {
	return h.requestToken(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {h.cfg.ClientID},
		"client_secret": {h.cfg.ClientSecret},
	})
}

// exchangeRefreshToken trades a refresh token for a new token set via the provider token
// endpoint. Server-mediated, same as exchangeCode: the CLI/MCP client is a public client
// with no client secret, so it can never do this exchange itself.
func (h *AuthHandler) exchangeRefreshToken(ctx context.Context, refreshToken string) (accessToken, idToken, newRefreshToken string, err error) {
	accessToken, idToken, newRefreshToken, err = h.requestToken(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {h.cfg.ClientID},
		"client_secret": {h.cfg.ClientSecret},
	})
	if err != nil {
		return "", "", "", err
	}
	// Not every provider rotates the refresh token on each use — keep the caller's if the
	// provider didn't send a new one, rather than making a non-rotating provider look like
	// it revoked it.
	if newRefreshToken == "" {
		newRefreshToken = refreshToken
	}
	return accessToken, idToken, newRefreshToken, nil
}

// requestToken POSTs form-encoded grant parameters to the provider token endpoint and
// decodes the standard OAuth token response. Shared by the authorization_code and
// refresh_token grants — both exchanges, nothing else differs.
func (h *AuthHandler) requestToken(ctx context.Context, form url.Values) (accessToken, idToken, refreshToken string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.endpoints.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", "", fmt.Errorf("building token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return "", "", "", err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", "", err
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		IDToken      string `json:"id_token"`
		RefreshToken string `json:"refresh_token"`
		Error        string `json:"error"`
		ErrorDesc    string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", "", "", err
	}

	if tokenResp.Error != "" {
		return "", "", "", &tokenExchangeError{Code: tokenResp.Error, Description: tokenResp.ErrorDesc}
	}

	if tokenResp.AccessToken == "" || tokenResp.IDToken == "" {
		return "", "", "", &tokenExchangeError{Code: "missing_tokens", Description: "response missing access_token or id_token"}
	}

	return tokenResp.AccessToken, tokenResp.IDToken, tokenResp.RefreshToken, nil
}

type refreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// ServeRefresh handles POST /api/v1/auth/refresh.
// Trades a refresh token for a new access/id/refresh token set, server-side, so the CLI
// and MCP server can renew an expired access token silently instead of forcing a full
// interactive browser login every time.
func (h *AuthHandler) ServeRefresh(w http.ResponseWriter, r *http.Request) {
	var req refreshTokenRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "missing refresh_token")
		return
	}

	accessToken, idToken, refreshToken, err := h.exchangeRefreshToken(r.Context(), req.RefreshToken)
	if err != nil {
		log.Error().Err(err).Msg("Refresh token exchange failed")
		writeError(w, http.StatusUnauthorized, "invalid_grant", "refresh token rejected by provider")
		return
	}

	writeJSON(w, map[string]string{
		"access_token":  accessToken,
		"id_token":      idToken,
		"refresh_token": refreshToken,
	})
}

type tokenExchangeError struct {
	Code        string
	Description string
}

func (e *tokenExchangeError) Error() string {
	return e.Code + ": " + e.Description
}

// requestBaseURL derives the external base URL from the incoming request,
// respecting X-Forwarded-Proto and X-Forwarded-Host headers from reverse proxies.
func requestBaseURL(r *http.Request) string {
	scheme := "https"
	if fwd := r.Header.Get("X-Forwarded-Proto"); fwd != "" {
		scheme = fwd
	} else if r.TLS == nil {
		scheme = "http"
	}
	host := r.Host
	if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" {
		host = fwd
	}
	return scheme + "://" + host
}

func generateRandomString(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (h *AuthHandler) cleanupExpiredStates() {
	h.states.Range(func(key, value interface{}) bool {
		if pending, ok := value.(*pendingLogin); ok {
			if time.Since(pending.CreatedAt) > stateExpiry {
				h.states.Delete(key)
			}
		}
		return true
	})
}

var callbackTmpl = template.Must(template.New("callback").Parse(`<!DOCTYPE html>
<html><body>
<h2>Login successful!</h2>
<p>Sending credentials to CLI...</p>
<form id="f" method="POST" action="http://localhost:{{.Port}}/callback">
<input type="hidden" name="access_token" value="{{.AccessToken}}">
<input type="hidden" name="id_token" value="{{.IDToken}}">
<input type="hidden" name="refresh_token" value="{{.RefreshToken}}">
</form>
<script>document.getElementById("f").submit()</script>
<noscript><p>JavaScript is required. Please enable it and refresh this page.</p></noscript>
</body></html>`))

func renderCallbackPage(w http.ResponseWriter, port int, accessToken, idToken, refreshToken string) {
	w.Header().Set("Content-Type", "text/html")
	_ = callbackTmpl.Execute(w, map[string]interface{}{
		"Port":         port,
		"AccessToken":  accessToken,
		"IDToken":      idToken,
		"RefreshToken": refreshToken,
	})
}

var errorTmpl = template.Must(template.New("error").Parse(`<!DOCTYPE html>
<html><body>
<h2>Login failed</h2>
<p>{{.Message}}</p>
</body></html>`))

func renderErrorPage(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "text/html")
	w.WriteHeader(http.StatusBadRequest)
	_ = errorTmpl.Execute(w, map[string]string{"Message": message})
}
