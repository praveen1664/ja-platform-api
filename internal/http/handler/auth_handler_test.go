package handler

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/config"
)

func newTestAuthHandler() *AuthHandler {
	return &AuthHandler{
		cfg: config.OIDCProviderConfig{
			Name:         "okta",
			ClientID:     "test-client-id",
			ClientSecret: "test-client-secret",
			Issuer:       "https://okta.example.com/oauth2/default",
		},
		endpoints: oidcEndpoints{
			AuthorizationEndpoint: "https://okta.example.com/oauth2/default/v1/authorize",
			TokenEndpoint:         "https://okta.example.com/oauth2/default/v1/token",
		},
		httpClient: http.DefaultClient,
	}
}

func TestAuthHandler_ServeAuthConfig(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/config", http.NoBody)
	w := httptest.NewRecorder()

	h.ServeAuthConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var resp struct {
		Data struct {
			Provider string `json:"provider"`
			Issuer   string `json:"issuer"`
			ClientID string `json:"client_id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Provider != "okta" {
		t.Errorf("provider = %q", resp.Data.Provider)
	}
	if resp.Data.Issuer != "https://okta.example.com/oauth2/default" {
		t.Errorf("issuer = %q", resp.Data.Issuer)
	}
	if resp.Data.ClientID != "test-client-id" {
		t.Errorf("client_id = %q", resp.Data.ClientID)
	}
}

func TestAuthHandler_ServeLogin_RedirectsToOkta(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/login?port=8457", http.NoBody)
	req.Host = "api.example.com"
	w := httptest.NewRecorder()

	h.ServeLogin(w, req)

	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", w.Code)
	}

	location := w.Header().Get("Location")
	if !strings.HasPrefix(location, "https://okta.example.com/oauth2/default/v1/authorize?") {
		t.Fatalf("Location = %q, want Okta authorize URL", location)
	}

	u, err := url.Parse(location)
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	q := u.Query()

	if q.Get("client_id") != "test-client-id" {
		t.Errorf("client_id = %q", q.Get("client_id"))
	}
	if q.Get("redirect_uri") != "http://api.example.com/api/v1/auth/callback" {
		t.Errorf("redirect_uri = %q", q.Get("redirect_uri"))
	}
	if q.Get("response_type") != "code" {
		t.Errorf("response_type = %q", q.Get("response_type"))
	}
	if q.Get("state") == "" {
		t.Error("missing state parameter")
	}
	if !strings.Contains(q.Get("scope"), "openid") {
		t.Errorf("scope = %q, want openid included", q.Get("scope"))
	}
}

func TestAuthHandler_ServeLogin_MissingPort(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/login", http.NoBody)
	w := httptest.NewRecorder()

	h.ServeLogin(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestAuthHandler_ServeLogin_InvalidPort(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/login?port=0", http.NoBody)
	w := httptest.NewRecorder()

	h.ServeLogin(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestAuthHandler_ServeLogin_NoClientSecret(t *testing.T) {
	h, err := NewAuthHandler(config.OIDCProviderConfig{
		Name:     "okta",
		ClientID: "test-client-id",
		Issuer:   "https://okta.example.com",
		// No ClientSecret — skips OIDC discovery
	})
	if err != nil {
		t.Fatalf("NewAuthHandler: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/login?port=8457", http.NoBody)
	w := httptest.NewRecorder()

	h.ServeLogin(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", w.Code)
	}
}

func TestAuthHandler_ServeCallback_ExchangesCodeAndRendersForm(t *testing.T) {
	// Mock Okta token endpoint
	oktaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// Verify the exchange parameters
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if r.FormValue("grant_type") != "authorization_code" {
			t.Errorf("grant_type = %q", r.FormValue("grant_type"))
		}
		if r.FormValue("code") != "test-auth-code" {
			t.Errorf("code = %q", r.FormValue("code"))
		}
		if r.FormValue("client_id") != "test-client-id" {
			t.Errorf("client_id = %q", r.FormValue("client_id"))
		}
		if r.FormValue("client_secret") != "test-client-secret" {
			t.Errorf("client_secret = %q", r.FormValue("client_secret"))
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "exchanged-at",
			"id_token":      "exchanged-it",
			"refresh_token": "exchanged-rt",
			"token_type":    "Bearer",
		})
	}))
	defer oktaServer.Close()

	h := &AuthHandler{
		cfg: config.OIDCProviderConfig{
			Name:         "okta",
			ClientID:     "test-client-id",
			ClientSecret: "test-client-secret",
			Issuer:       oktaServer.URL,
		},
		endpoints: oidcEndpoints{
			AuthorizationEndpoint: oktaServer.URL + "/authorize",
			TokenEndpoint:         oktaServer.URL + "/token",
		},
		httpClient: http.DefaultClient,
	}

	// Store a pending state
	state := "test-state-123"
	h.states.Store(state, &pendingLogin{Port: 9999, CreatedAt: time.Now()})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?code=test-auth-code&state=test-state-123", http.NoBody)
	req.Host = "api.example.com"
	w := httptest.NewRecorder()

	h.ServeCallback(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", w.Code, w.Body.String())
	}

	body := w.Body.String()
	if !strings.Contains(body, "http://localhost:9999/callback") {
		t.Errorf("body missing CLI callback URL: %s", body)
	}
	if !strings.Contains(body, "exchanged-at") {
		t.Errorf("body missing access_token: %s", body)
	}
	if !strings.Contains(body, "exchanged-it") {
		t.Errorf("body missing id_token: %s", body)
	}
	if !strings.Contains(body, "exchanged-rt") {
		t.Errorf("body missing refresh_token: %s", body)
	}

	// State should be consumed (deleted)
	if _, ok := h.states.Load(state); ok {
		t.Error("state was not deleted after callback")
	}
}

func TestAuthHandler_ServeCallback_InvalidState(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?code=test-code&state=unknown-state", http.NoBody)
	w := httptest.NewRecorder()

	h.ServeCallback(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Invalid or expired") {
		t.Errorf("body = %q", w.Body.String())
	}
}

func TestAuthHandler_ServeCallback_MissingCode(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?state=some-state", http.NoBody)
	w := httptest.NewRecorder()

	h.ServeCallback(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestAuthHandler_ServeCallback_OktaError(t *testing.T) {
	h := newTestAuthHandler()

	// Store a pending state so it gets cleaned up
	h.states.Store("err-state", &pendingLogin{Port: 8457, CreatedAt: time.Now()})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?error=access_denied&error_description=user+denied&state=err-state", http.NoBody)
	w := httptest.NewRecorder()

	h.ServeCallback(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
	if !strings.Contains(w.Body.String(), "access_denied") {
		t.Errorf("body = %q, want access_denied", w.Body.String())
	}

	// State should be cleaned up
	if _, ok := h.states.Load("err-state"); ok {
		t.Error("state was not deleted after error callback")
	}
}

func TestAuthHandler_ServeCallback_TokenExchangeError(t *testing.T) {
	// Mock Okta returning an error on token exchange
	oktaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":             "invalid_grant",
			"error_description": "authorization code expired",
		})
	}))
	defer oktaServer.Close()

	h := &AuthHandler{
		cfg: config.OIDCProviderConfig{
			Name:         "okta",
			ClientID:     "test-client-id",
			ClientSecret: "test-client-secret",
			Issuer:       oktaServer.URL,
		},
		endpoints: oidcEndpoints{
			AuthorizationEndpoint: oktaServer.URL + "/authorize",
			TokenEndpoint:         oktaServer.URL + "/token",
		},
		httpClient: http.DefaultClient,
	}

	h.states.Store("exchange-fail", &pendingLogin{Port: 8457, CreatedAt: time.Now()})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?code=bad-code&state=exchange-fail", http.NoBody)
	req.Host = "api.example.com"
	w := httptest.NewRecorder()

	h.ServeCallback(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Token exchange failed") {
		t.Errorf("body = %q", w.Body.String())
	}
}

func TestAuthHandler_ServeRefresh_ExchangesRefreshToken(t *testing.T) {
	oktaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if r.FormValue("grant_type") != "refresh_token" {
			t.Errorf("grant_type = %q", r.FormValue("grant_type"))
		}
		if r.FormValue("refresh_token") != "old-rt" {
			t.Errorf("refresh_token = %q", r.FormValue("refresh_token"))
		}
		if r.FormValue("client_id") != "test-client-id" {
			t.Errorf("client_id = %q", r.FormValue("client_id"))
		}
		if r.FormValue("client_secret") != "test-client-secret" {
			t.Errorf("client_secret = %q", r.FormValue("client_secret"))
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "new-at",
			"id_token":      "new-it",
			"refresh_token": "new-rt",
			"token_type":    "Bearer",
		})
	}))
	defer oktaServer.Close()

	h := &AuthHandler{
		cfg: config.OIDCProviderConfig{
			Name:         "okta",
			ClientID:     "test-client-id",
			ClientSecret: "test-client-secret",
			Issuer:       oktaServer.URL,
		},
		endpoints: oidcEndpoints{
			AuthorizationEndpoint: oktaServer.URL + "/authorize",
			TokenEndpoint:         oktaServer.URL,
		},
		httpClient: http.DefaultClient,
	}

	body := strings.NewReader(`{"refresh_token":"old-rt"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", body)
	w := httptest.NewRecorder()

	h.ServeRefresh(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Data struct {
			AccessToken  string `json:"access_token"`
			IDToken      string `json:"id_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.AccessToken != "new-at" {
		t.Errorf("access_token = %q", resp.Data.AccessToken)
	}
	if resp.Data.IDToken != "new-it" {
		t.Errorf("id_token = %q", resp.Data.IDToken)
	}
	if resp.Data.RefreshToken != "new-rt" {
		t.Errorf("refresh_token = %q", resp.Data.RefreshToken)
	}
}

func TestAuthHandler_ServeRefresh_ProviderDoesNotRotateToken(t *testing.T) {
	// Some providers don't issue a new refresh_token on every use — the caller's
	// original refresh token must be echoed back, not dropped, so a non-rotating
	// provider doesn't look like it silently revoked the token.
	oktaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token": "new-at",
			"id_token":     "new-it",
			// refresh_token deliberately omitted.
			"token_type": "Bearer",
		})
	}))
	defer oktaServer.Close()

	h := &AuthHandler{
		cfg: config.OIDCProviderConfig{
			Name:         "okta",
			ClientID:     "test-client-id",
			ClientSecret: "test-client-secret",
			Issuer:       oktaServer.URL,
		},
		endpoints: oidcEndpoints{
			TokenEndpoint: oktaServer.URL,
		},
		httpClient: http.DefaultClient,
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refresh_token":"old-rt"}`))
	w := httptest.NewRecorder()

	h.ServeRefresh(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Data struct {
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.RefreshToken != "old-rt" {
		t.Errorf("refresh_token = %q, want old-rt (echoed back, not dropped)", resp.Data.RefreshToken)
	}
}

func TestAuthHandler_ServeRefresh_MissingRefreshToken(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{}`))
	w := httptest.NewRecorder()

	h.ServeRefresh(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestAuthHandler_ServeRefresh_ProviderRejectsToken(t *testing.T) {
	oktaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":             "invalid_grant",
			"error_description": "refresh token expired",
		})
	}))
	defer oktaServer.Close()

	h := &AuthHandler{
		cfg: config.OIDCProviderConfig{
			Name:         "okta",
			ClientID:     "test-client-id",
			ClientSecret: "test-client-secret",
			Issuer:       oktaServer.URL,
		},
		endpoints: oidcEndpoints{
			TokenEndpoint: oktaServer.URL,
		},
		httpClient: http.DefaultClient,
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refresh_token":"expired-rt"}`))
	w := httptest.NewRecorder()

	h.ServeRefresh(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
}

func TestAuthHandler_RegisterRoutes(t *testing.T) {
	h := newTestAuthHandler()
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	// Test auth config route is registered
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/config", http.NoBody)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("auth/config status = %d, want 200", w.Code)
	}

	// Test login route is registered (should redirect)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/login?port=8457", http.NoBody)
	req.Host = "api.example.com"
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusFound {
		t.Errorf("auth/login status = %d, want 302", w.Code)
	}

	// Test refresh route is registered (missing refresh_token still proves routing, not auth)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{}`))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("auth/refresh status = %d, want 400", w.Code)
	}
}

func TestDiscoverOIDCEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"authorization_endpoint": "https://okta.example.com/oauth2/v1/authorize",
			"token_endpoint":         "https://okta.example.com/oauth2/v1/token",
		})
	}))
	defer srv.Close()

	endpoints, err := discoverOIDCEndpoints(srv.URL)
	if err != nil {
		t.Fatalf("discoverOIDCEndpoints: %v", err)
	}
	if endpoints.AuthorizationEndpoint != "https://okta.example.com/oauth2/v1/authorize" {
		t.Errorf("authorization_endpoint = %q", endpoints.AuthorizationEndpoint)
	}
	if endpoints.TokenEndpoint != "https://okta.example.com/oauth2/v1/token" {
		t.Errorf("token_endpoint = %q", endpoints.TokenEndpoint)
	}
}

func TestRequestBaseURL(t *testing.T) {
	tests := []struct {
		name     string
		host     string
		tls      bool
		fwdProto string
		fwdHost  string
		want     string
	}{
		{
			name: "plain HTTP",
			host: "localhost:8080",
			want: "http://localhost:8080",
		},
		{
			name: "HTTPS via TLS",
			host: "api.example.com",
			tls:  true,
			want: "https://api.example.com",
		},
		{
			name:     "forwarded proto",
			host:     "internal:8080",
			fwdProto: "https",
			want:     "https://internal:8080",
		},
		{
			name:    "forwarded host",
			host:    "internal:8080",
			fwdHost: "api.example.com",
			want:    "http://api.example.com",
		},
		{
			name:     "forwarded both",
			host:     "internal:8080",
			fwdProto: "https",
			fwdHost:  "api.example.com",
			want:     "https://api.example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
			req.Host = tt.host
			if tt.tls {
				req.TLS = &tls.ConnectionState{}
			}
			if tt.fwdProto != "" {
				req.Header.Set("X-Forwarded-Proto", tt.fwdProto)
			}
			if tt.fwdHost != "" {
				req.Header.Set("X-Forwarded-Host", tt.fwdHost)
			}
			got := requestBaseURL(req)
			if got != tt.want {
				t.Errorf("requestBaseURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDiscoverOIDCEndpoints_RejectsPlainHTTPIssuer(t *testing.T) {
	// A non-loopback http issuer must be refused before any request is made: the discovery
	// document names the token endpoint, so accepting it over http hands an on-path
	// attacker every subsequent token exchange.
	tests := []struct {
		name   string
		issuer string
	}{
		{"plain http", "http://idp.example.com"},
		{"no scheme", "idp.example.com"},
		{"empty", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := discoverOIDCEndpoints(tt.issuer); err == nil {
				t.Fatalf("discoverOIDCEndpoints(%q) = nil error, want rejection", tt.issuer)
			}
		})
	}
}

func TestIsLoopbackHost(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{"localhost", true},
		{"127.0.0.1", true},
		{"::1", true},
		{"idp.example.com", false},
		{"10.0.0.1", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isLoopbackHost(tt.host); got != tt.want {
			t.Errorf("isLoopbackHost(%q) = %v, want %v", tt.host, got, tt.want)
		}
	}
}
