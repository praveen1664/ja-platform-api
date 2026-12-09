package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// AuthentikUserResolver resolves a user's email to their groups via the authentik Core API.
// Uses a static API token for authentication (created for a service account in authentik).
// Results are cached in memory with a configurable TTL.
type AuthentikUserResolver struct {
	authentikURL string
	apiToken     string
	cacheTTL     time.Duration
	client       *http.Client

	mu    sync.RWMutex
	cache map[string]cachedUser
}

// NewAuthentikUserResolver creates a resolver that looks up user groups via the authentik Core API.
// authentikURL is the base URL (e.g., "https://authentik.justadvancetechnology.dev").
// apiToken is a service account API token with read access to users and groups.
func NewAuthentikUserResolver(authentikURL, apiToken string, cacheTTL time.Duration) *AuthentikUserResolver {
	return &AuthentikUserResolver{
		authentikURL: strings.TrimRight(authentikURL, "/"),
		apiToken:     apiToken,
		cacheTTL:     cacheTTL,
		client:       &http.Client{Timeout: idpClientTimeout},
		cache:        make(map[string]cachedUser),
	}
}

// Resolve looks up a user by email and returns their groups.
// Uses a single API call — authentik returns groups inline with the user object.
func (r *AuthentikUserResolver) Resolve(email string) (ResolvedUser, error) {
	// Check cache first
	r.mu.RLock()
	if cached, ok := r.cache[email]; ok && time.Now().Before(cached.expiresAt) {
		r.mu.RUnlock()
		return cached.user, nil
	}
	r.mu.RUnlock()

	// Query authentik Core API — single call returns user + groups
	reqURL := fmt.Sprintf("%s/api/v3/core/users/?email=%s", r.authentikURL, url.QueryEscape(email))

	// The resolver interface carries no context, so this call gets its own deadline
	// rather than none at all: an unbounded call to the Authentik API would hang a request.
	reqCtx, cancel := context.WithTimeout(context.Background(), idpRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL, http.NoBody) //nolint:gosec // G704: URL is built from the configured Authentik org URL, not from the request
	if err != nil {
		return ResolvedUser{}, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+r.apiToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "JAS-API/1.0")

	resp, err := r.client.Do(req) //nolint:gosec // G704: URL is built from the configured Authentik org URL, not from the request
	if err != nil {
		return ResolvedUser{}, fmt.Errorf("calling authentik users API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return ResolvedUser{}, fmt.Errorf("authentik users API returned %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Results []struct {
			PK        int    `json:"pk"`
			Username  string `json:"username"`
			Name      string `json:"name"`
			Email     string `json:"email"`
			GroupsObj []struct {
				PK   string `json:"pk"`
				Name string `json:"name"`
			} `json:"groups_obj"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return ResolvedUser{}, fmt.Errorf("decoding authentik response: %w", err)
	}

	if len(result.Results) == 0 {
		return ResolvedUser{}, fmt.Errorf("user not found in authentik: %s", email)
	}

	user := result.Results[0]
	var groups []string
	for _, g := range user.GroupsObj {
		if strings.HasPrefix(g.Name, "role_") {
			groups = append(groups, g.Name)
		}
	}

	resolved := ResolvedUser{
		Email:  user.Email,
		Name:   user.Name,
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
