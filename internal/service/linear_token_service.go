package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/config"
	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

const linearRequestTimeout = 15 * time.Second

const (
	linearOAuthTokenURL   = "https://api.linear.app/oauth/token" //nolint:gosec // G101: secret store path, not a credential
	linearAgentBasePath   = config.SecretPathAgent
	linearRefreshTokenKey = "linear_refresh_token"
	linearClientIDKey     = "linear_client_id"
	linearClientSecretKey = "linear_client_secret" //nolint:gosec // G101: secret store path, not a credential

	// tokenExpiryBuffer is the minimum remaining validity required before we consider a token fresh.
	tokenExpiryBuffer = 5 * time.Minute
)

// LinearTokenService manages the Linear OAuth access token lifecycle.
// It caches the access token in memory and refreshes it transparently when
// it is within tokenExpiryBuffer of expiry.
type LinearTokenService struct {
	store       secrets.SecretStore
	projectSlug string
	environment string

	mu          sync.Mutex
	accessToken string
	expiresAt   time.Time

	// httpClient is injectable for tests; defaults to http.DefaultClient.
	httpClient *http.Client
}

// NewLinearTokenService creates a LinearTokenService.
func NewLinearTokenService(store secrets.SecretStore, projectSlug, environment string) *LinearTokenService {
	return &LinearTokenService{
		store:       store,
		projectSlug: projectSlug,
		environment: environment,
		httpClient:  &http.Client{Timeout: linearRequestTimeout},
	}
}

// GetAccessToken returns a valid Linear access token, refreshing via OAuth if needed.
func (s *LinearTokenService) GetAccessToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.accessToken != "" && time.Now().Add(tokenExpiryBuffer).Before(s.expiresAt) {
		return s.accessToken, nil
	}

	return s.refresh(ctx)
}

// linearTokenResponse is the JSON payload returned by Linear's /oauth/token endpoint.
type linearTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

// refresh performs the OAuth refresh flow and updates the in-memory cache.
// Must be called with s.mu held.
func (s *LinearTokenService) refresh(ctx context.Context) (string, error) {
	projectID, err := s.store.ResolveProjectID(ctx, s.projectSlug)
	if err != nil {
		return "", fmt.Errorf("linear token refresh: resolve project: %w", err)
	}

	refreshToken, err := s.readSecret(ctx, projectID, linearRefreshTokenKey)
	if err != nil {
		return "", fmt.Errorf("linear token refresh: read refresh token: %w", err)
	}

	clientID, err := s.readSecret(ctx, projectID, linearClientIDKey)
	if err != nil {
		return "", fmt.Errorf("linear token refresh: read client_id: %w", err)
	}

	clientSecret, err := s.readSecret(ctx, projectID, linearClientSecretKey)
	if err != nil {
		return "", fmt.Errorf("linear token refresh: read client_secret: %w", err)
	}

	tokenResp, err := s.callLinearOAuth(ctx, clientID, clientSecret, refreshToken)
	if err != nil {
		return "", fmt.Errorf("linear token refresh: oauth call: %w", err)
	}

	// Persist new refresh token if Linear rotated it.
	if tokenResp.RefreshToken != "" && tokenResp.RefreshToken != refreshToken {
		if _, err := s.store.Update(ctx, projectID, s.environment, linearAgentBasePath, linearRefreshTokenKey, tokenResp.RefreshToken); err != nil {
			return "", fmt.Errorf("linear token refresh: persist new refresh token: %w", err)
		}
	}

	expiry := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)
	s.accessToken = tokenResp.AccessToken
	s.expiresAt = expiry

	return s.accessToken, nil
}

// callLinearOAuth performs the form-encoded POST to Linear's token endpoint.
func (s *LinearTokenService) callLinearOAuth(ctx context.Context, clientID, clientSecret, refreshToken string) (*linearTokenResponse, error) {
	formData := url.Values{}
	formData.Set("grant_type", "refresh_token")
	formData.Set("client_id", clientID)
	formData.Set("client_secret", clientSecret)
	formData.Set("refresh_token", refreshToken)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, linearOAuthTokenURL, strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("linear oauth returned status %d", resp.StatusCode)
	}

	var tokenResp linearTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, errors.New("linear oauth returned empty access token")
	}

	return &tokenResp, nil
}

// readSecret is a thin helper that reads a single secret from the agent base path.
// Reference expansion is requested so environment-specific values can be routed
// via Infisical's ${...} reference syntax.
func (s *LinearTokenService) readSecret(ctx context.Context, projectID, key string) (string, error) {
	sec, err := s.store.Get(ctx, projectID, s.environment, linearAgentBasePath, key, secrets.WithExpandReferences())
	if err != nil {
		return "", err
	}
	if sec == nil {
		return "", fmt.Errorf("secret %q not found in %s", key, linearAgentBasePath)
	}
	return sec.Value, nil
}

// SetHTTPClientForTest replaces the internal HTTP client.
// Intended for use in tests only; do not call in production code.
func (s *LinearTokenService) SetHTTPClientForTest(c *http.Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.httpClient = c
}
