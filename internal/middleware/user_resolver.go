package middleware

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Lifetime of the signed client assertion sent to the IdP token endpoint.
const clientAssertionTTL = 5 * time.Minute

// The resolver interface carries no request context, so its calls carry their own bounds.
const (
	idpClientTimeout  = 10 * time.Second
	idpRequestTimeout = 15 * time.Second
)

// ResolvedUser holds the resolved identity information for a user.
type ResolvedUser struct {
	Email  string
	Name   string
	Groups []string
}

// UserResolver resolves a user's email to their Okta groups.
// Results are cached in memory with a configurable TTL.
// Authenticates to the Okta Management API using OAuth2 client credentials
// with private_key_jwt (ES256 JWT assertion).
type UserResolver struct {
	oktaURL    string
	clientID   string
	privateKey *ecdsa.PrivateKey
	keyID      string
	cacheTTL   time.Duration
	client     *http.Client

	// Token management (OAuth2 client credentials)
	tokenMu     sync.RWMutex
	accessToken string
	tokenExpiry time.Time

	// User resolution cache
	mu    sync.RWMutex
	cache map[string]cachedUser
}

type cachedUser struct {
	user      ResolvedUser
	expiresAt time.Time
}

// NewUserResolver creates a resolver that looks up user groups via the Okta Management API.
// oktaURL is the Okta org URL (e.g., "https://trial-123.okta.com").
// clientID is the OAuth2 service app client ID.
// privateKeyPEM is the PEM-encoded EC private key (P-256) for JWT assertion signing.
// keyID is the JWK key ID (kid) registered with the Okta app.
func NewUserResolver(oktaURL, clientID, privateKeyPEM, keyID string, cacheTTL time.Duration) (*UserResolver, error) {
	block, _ := pem.Decode([]byte(privateKeyPEM))
	if block == nil {
		return nil, errors.New("failed to decode PEM block from private key")
	}

	// Try EC private key first, then PKCS8 as fallback
	key, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		parsed, err2 := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err2 != nil {
			return nil, fmt.Errorf("failed to parse private key (EC: %w, PKCS8: %w)", err, err2)
		}
		var ok bool
		key, ok = parsed.(*ecdsa.PrivateKey)
		if !ok {
			return nil, errors.New("private key is not ECDSA")
		}
	}

	if key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("private key must use P-256 curve, got %s", key.Curve.Params().Name)
	}

	return &UserResolver{
		oktaURL:    oktaURL,
		clientID:   clientID,
		privateKey: key,
		keyID:      keyID,
		cacheTTL:   cacheTTL,
		client:     &http.Client{Timeout: idpClientTimeout},
		cache:      make(map[string]cachedUser),
	}, nil
}

// getValidToken returns a valid OAuth2 access token, refreshing it if expired.
// Uses double-check locking for thread-safe token caching.
// Authenticates via private_key_jwt: signs a JWT assertion with the RSA private key.
func (r *UserResolver) getValidToken() (string, error) {
	r.tokenMu.RLock()
	if r.accessToken != "" && time.Now().Before(r.tokenExpiry) {
		token := r.accessToken
		r.tokenMu.RUnlock()
		return token, nil
	}
	r.tokenMu.RUnlock()

	r.tokenMu.Lock()
	defer r.tokenMu.Unlock()

	// Double-check after acquiring write lock
	if r.accessToken != "" && time.Now().Before(r.tokenExpiry) {
		return r.accessToken, nil
	}

	tokenURL := r.oktaURL + "/oauth2/v1/token"

	// Build JWT assertion for private_key_jwt authentication
	assertion, err := r.buildJWTAssertion(tokenURL)
	if err != nil {
		return "", fmt.Errorf("building JWT assertion: %w", err)
	}

	// Exchange JWT assertion for access token
	body := url.Values{
		"grant_type":            {"client_credentials"},
		"scope":                 {"okta.users.read okta.groups.read"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {assertion},
	}.Encode()

	// The resolver interface carries no context, so this call gets its own deadline
	// rather than none at all: an unbounded call to the Okta Management API would hang a request.
	reqCtx, cancel := context.WithTimeout(context.Background(), idpRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, tokenURL, strings.NewReader(body)) //nolint:gosec // G704: URL is built from the configured Okta org URL, not from the request
	if err != nil {
		return "", fmt.Errorf("creating token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := r.client.Do(req) //nolint:gosec // G704: URL is built from the configured Okta org URL, not from the request
	if err != nil {
		return "", fmt.Errorf("executing token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("token request failed (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		TokenType   string `json:"token_type"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", fmt.Errorf("parsing token response: %w", err)
	}

	r.accessToken = tokenResp.AccessToken
	r.tokenExpiry = time.Now().Add(time.Duration(tokenResp.ExpiresIn)*time.Second - 30*time.Second)

	return r.accessToken, nil
}

// buildJWTAssertion creates a signed ES256 JWT for private_key_jwt authentication.
// Claims: iss=clientID, sub=clientID, aud=tokenURL, exp=now+5min, jti=uuid.
func (r *UserResolver) buildJWTAssertion(tokenURL string) (string, error) {
	now := time.Now()

	header, _ := json.Marshal(map[string]string{
		"alg": "ES256",
		"typ": "JWT",
		"kid": r.keyID,
	})

	claims, _ := json.Marshal(map[string]interface{}{
		"iss": r.clientID,
		"sub": r.clientID,
		"aud": tokenURL,
		"iat": now.Unix(),
		"exp": now.Add(clientAssertionTTL).Unix(),
		"jti": uuid.New().String(),
	})

	headerB64 := base64.RawURLEncoding.EncodeToString(header)
	claimsB64 := base64.RawURLEncoding.EncodeToString(claims)
	signingInput := headerB64 + "." + claimsB64

	// ES256: sign with ECDSA-SHA256, encode as JWS (R || S, each 32 bytes)
	hash := sha256.Sum256([]byte(signingInput))
	sigR, sigS, err := ecdsa.Sign(rand.Reader, r.privateKey, hash[:])
	if err != nil {
		return "", fmt.Errorf("signing JWT: %w", err)
	}

	// JWS requires fixed-length R and S (32 bytes each for P-256)
	const keySize = 32
	rBytes := padLeft(sigR.Bytes(), keySize)
	sBytes := padLeft(sigS.Bytes(), keySize)
	signature := make([]byte, 0, 2*keySize)
	signature = append(signature, rBytes...)
	signature = append(signature, sBytes...)

	signatureB64 := base64.RawURLEncoding.EncodeToString(signature)
	return signingInput + "." + signatureB64, nil
}

// padLeft pads a byte slice with leading zeros to the given length.
func padLeft(b []byte, size int) []byte {
	if len(b) >= size {
		return b[:size]
	}
	padded := make([]byte, size)
	copy(padded[size-len(b):], b)
	return padded
}

// Resolve looks up a user by email and returns their groups.
// Returns an error if the user is not found or the Okta API call fails.
func (r *UserResolver) Resolve(email string) (ResolvedUser, error) {
	// Check cache first
	r.mu.RLock()
	if cached, ok := r.cache[email]; ok && time.Now().Before(cached.expiresAt) {
		r.mu.RUnlock()
		return cached.user, nil
	}
	r.mu.RUnlock()

	// Look up user by email
	userID, name, err := r.findUserByEmail(email)
	if err != nil {
		return ResolvedUser{}, err
	}

	// Get user's groups
	groups, err := r.getUserGroups(userID)
	if err != nil {
		return ResolvedUser{}, fmt.Errorf("fetching groups for %s: %w", email, err)
	}

	resolved := ResolvedUser{
		Email:  email,
		Name:   name,
		Groups: groups,
	}

	// Cache the result
	r.mu.Lock()
	r.cache[email] = cachedUser{
		user:      resolved,
		expiresAt: time.Now().Add(r.cacheTTL),
	}
	r.mu.Unlock()

	return resolved, nil
}

// findUserByEmail searches for a user by email via the Okta Management API.
// Returns the user's Okta ID and display name.
func (r *UserResolver) findUserByEmail(email string) (userID, displayName string, err error) {
	token, err := r.getValidToken()
	if err != nil {
		return "", "", fmt.Errorf("getting access token: %w", err)
	}

	search := fmt.Sprintf("profile.email eq %q", email)
	reqURL := fmt.Sprintf("%s/api/v1/users?search=%s", r.oktaURL, url.QueryEscape(search))

	// The resolver interface carries no context, so this call gets its own deadline
	// rather than none at all: an unbounded call to the Okta Management API would hang a request.
	reqCtx, cancel := context.WithTimeout(context.Background(), idpRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL, http.NoBody) //nolint:gosec // G704: URL is built from the configured Okta org URL, not from the request
	if err != nil {
		return "", "", fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := r.client.Do(req) //nolint:gosec // G704: URL is built from the configured Okta org URL, not from the request
	if err != nil {
		return "", "", fmt.Errorf("calling Okta users API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("okta users API returned %d", resp.StatusCode)
	}

	var users []struct {
		ID      string `json:"id"`
		Profile struct {
			Email     string `json:"email"`
			FirstName string `json:"firstName"`
			LastName  string `json:"lastName"`
		} `json:"profile"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
		return "", "", fmt.Errorf("decoding Okta response: %w", err)
	}

	if len(users) == 0 {
		return "", "", fmt.Errorf("user not found in Okta: %s", email)
	}

	u := users[0]
	name := u.Profile.FirstName + " " + u.Profile.LastName
	return u.ID, name, nil
}

// getUserGroups fetches all groups for a given Okta user ID.
// Returns group names (from the profile.name field).
func (r *UserResolver) getUserGroups(userID string) ([]string, error) {
	token, err := r.getValidToken()
	if err != nil {
		return nil, fmt.Errorf("getting access token: %w", err)
	}

	reqURL := fmt.Sprintf("%s/api/v1/users/%s/groups", r.oktaURL, userID)

	// The resolver interface carries no context, so this call gets its own deadline
	// rather than none at all: an unbounded call to the Okta Management API would hang a request.
	reqCtx, cancel := context.WithTimeout(context.Background(), idpRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL, http.NoBody) //nolint:gosec // G704: URL is built from the configured Okta org URL, not from the request
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := r.client.Do(req) //nolint:gosec // G704: URL is built from the configured Okta org URL, not from the request
	if err != nil {
		return nil, fmt.Errorf("calling Okta groups API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("okta groups API returned %d", resp.StatusCode)
	}

	var groups []struct {
		Profile struct {
			Name string `json:"name"`
		} `json:"profile"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&groups); err != nil {
		return nil, fmt.Errorf("decoding Okta groups response: %w", err)
	}

	var names []string
	for _, g := range groups {
		if strings.HasPrefix(g.Profile.Name, "role_") {
			names = append(names, g.Profile.Name)
		}
	}
	return names, nil
}
