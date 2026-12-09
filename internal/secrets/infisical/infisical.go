// Package infisical implements the secrets.SecretStore interface using
// Infisical's v3 REST API. Authentication is via Machine Identity (Universal Auth).
package infisical

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/secrets"
)

// Upstream API calls are bounded: a hung upstream must not become a hung request.
const secretStoreTimeout = 30 * time.Second

// Client implements secrets.SecretStore for Infisical.
type Client struct {
	baseURL      string
	httpClient   *http.Client
	clientID     string
	clientSecret string
	mu           sync.RWMutex
	accessToken  string
	tokenExpiry  time.Time

	// Cached project list for slug → UUID resolution (avoids repeated API calls)
	projectsMu     sync.RWMutex
	cachedProjects []secrets.Project
	projectsTTL    time.Time
}

const projectCacheDuration = 24 * time.Hour

// New creates a new Infisical client using Universal Auth credentials.
func New(baseURL, clientID, clientSecret string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: secretStoreTimeout,
		},
		clientID:     clientID,
		clientSecret: clientSecret,
	}
}

// NewWithHTTPClient creates a client with a custom http.Client (for testing).
func NewWithHTTPClient(baseURL, clientID, clientSecret string, httpClient *http.Client) *Client {
	c := New(baseURL, clientID, clientSecret)
	c.httpClient = httpClient
	return c
}

// --- API response types (internal) ---

type apiSecret struct {
	ID                string `json:"id"`
	SecretKey         string `json:"secretKey"`
	SecretValue       string `json:"secretValue"`
	SecretComment     string `json:"secretComment"`
	SecretPath        string `json:"secretPath"`
	Version           int    `json:"version"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
	SecretValueHidden bool   `json:"secretValueHidden"`
}

type apiWorkspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type listWorkspacesResponse struct {
	Workspaces []apiWorkspace `json:"workspaces"`
}

type apiFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type listFoldersResponse struct {
	Folders []apiFolder `json:"folders"`
}

type createFolderResponse struct {
	Folder apiFolder `json:"folder"`
}

type listResponse struct {
	Secrets []apiSecret `json:"secrets"`
}

type singleResponse struct {
	Secret apiSecret `json:"secret"`
}

type authResponse struct {
	AccessToken string `json:"accessToken"`
	ExpiresIn   int    `json:"expiresIn"`
}

// toSecret converts an API response secret to the domain type.
func (s *apiSecret) toSecret() secrets.Secret {
	return secrets.Secret{
		Key:       s.SecretKey,
		Value:     s.SecretValue,
		Comment:   s.SecretComment,
		Path:      s.SecretPath,
		Version:   s.Version,
		CreatedAt: s.CreatedAt,
		UpdatedAt: s.UpdatedAt,
	}
}

// --- Auth Helper ---

func (c *Client) getValidToken(ctx context.Context) (string, error) {
	if c.clientID == "" || c.clientSecret == "" {
		return "", errors.New("no infisical credentials configured (set INFISICAL_UNIVERSAL_AUTH_CLIENT_ID and INFISICAL_UNIVERSAL_AUTH_CLIENT_SECRET)")
	}

	c.mu.RLock()
	if c.accessToken != "" && time.Now().Before(c.tokenExpiry) {
		token := c.accessToken
		c.mu.RUnlock()
		return token, nil
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.accessToken != "" && time.Now().Before(c.tokenExpiry) {
		return c.accessToken, nil
	}

	payload := map[string]string{
		"clientId":     c.clientID,
		"clientSecret": c.clientSecret,
	}
	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshalling auth payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/auth/universal-auth/login", strings.NewReader(string(jsonBody)))
	if err != nil {
		return "", fmt.Errorf("creating auth request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("executing auth request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("auth failed (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	var authResp authResponse
	if err := json.NewDecoder(resp.Body).Decode(&authResp); err != nil {
		return "", fmt.Errorf("parsing auth response: %w", err)
	}

	c.accessToken = authResp.AccessToken
	c.tokenExpiry = time.Now().Add(time.Duration(authResp.ExpiresIn)*time.Second - 30*time.Second)

	return c.accessToken, nil
}

// --- SecretStore implementation ---

// ListProjects returns all projects the user's token can access.
// Results are cached for 5 minutes to avoid repeated API calls during slug resolution.
func (c *Client) ListProjects(ctx context.Context) ([]secrets.Project, error) {
	c.projectsMu.RLock()
	if c.cachedProjects != nil && time.Now().Before(c.projectsTTL) {
		cached := c.cachedProjects
		c.projectsMu.RUnlock()
		return cached, nil
	}
	c.projectsMu.RUnlock()

	body, err := c.doRequest(ctx, http.MethodGet, "/api/v1/workspace", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("listing workspaces: %w", err)
	}

	var resp listWorkspacesResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing workspace list response: %w", err)
	}

	result := make([]secrets.Project, len(resp.Workspaces))
	for i, w := range resp.Workspaces {
		result[i] = secrets.Project{
			ID:   w.ID,
			Name: w.Name,
			Slug: w.Slug,
		}
	}

	c.projectsMu.Lock()
	c.cachedProjects = result
	c.projectsTTL = time.Now().Add(projectCacheDuration)
	c.projectsMu.Unlock()

	return result, nil
}

// List returns all secrets at the given path. Pass
// secrets.WithExpandReferences() to resolve any ${...} references server-side.
func (c *Client) List(ctx context.Context, projectID, environment, secretPath string, opts ...secrets.ReadOption) ([]secrets.Secret, error) {
	o := secrets.ApplyReadOptions(opts)
	params := url.Values{
		"workspaceId": {projectID},
		"environment": {environment},
		"secretPath":  {secretPath},
	}
	if o.ExpandReferences {
		params.Set("expandSecretReferences", "true")
	}

	body, err := c.doRequest(ctx, http.MethodGet, "/api/v3/secrets/raw", params, nil)
	if err != nil {
		return nil, fmt.Errorf("listing secrets: %w", err)
	}

	var resp listResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing list response: %w", err)
	}

	result := make([]secrets.Secret, len(resp.Secrets))
	for i, s := range resp.Secrets {
		result[i] = s.toSecret()
	}
	return result, nil
}

// Get retrieves a single secret by name. Pass secrets.WithExpandReferences()
// to resolve a ${...} reference server-side.
func (c *Client) Get(ctx context.Context, projectID, environment, secretPath, secretName string, opts ...secrets.ReadOption) (*secrets.Secret, error) {
	o := secrets.ApplyReadOptions(opts)
	params := url.Values{
		"workspaceId": {projectID},
		"environment": {environment},
		"secretPath":  {secretPath},
	}
	if o.ExpandReferences {
		params.Set("expandSecretReferences", "true")
	}

	endpoint := "/api/v3/secrets/raw/" + url.PathEscape(secretName)
	body, err := c.doRequest(ctx, http.MethodGet, endpoint, params, nil)
	if err != nil {
		return nil, fmt.Errorf("getting secret %q: %w", secretName, err)
	}

	var resp singleResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing get response: %w", err)
	}

	s := resp.Secret.toSecret()
	return &s, nil
}

// Create adds a new secret.
func (c *Client) Create(ctx context.Context, projectID, environment, secretPath, secretName, secretValue string) (*secrets.Secret, error) {
	payload := map[string]string{
		"workspaceId":   projectID,
		"environment":   environment,
		"secretPath":    secretPath,
		"secretName":    secretName,
		"secretValue":   secretValue,
		"secretComment": "",
		"type":          "shared",
	}

	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshalling create payload: %w", err)
	}

	body, err := c.doRequest(ctx, http.MethodPost, "/api/v3/secrets/raw/"+url.PathEscape(secretName), nil, jsonBody)
	if err != nil {
		return nil, fmt.Errorf("creating secret %q: %w", secretName, err)
	}

	var resp singleResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing create response: %w", err)
	}

	s := resp.Secret.toSecret()
	return &s, nil
}

// Update modifies an existing secret's value.
func (c *Client) Update(ctx context.Context, projectID, environment, secretPath, secretName, newValue string) (*secrets.Secret, error) {
	payload := map[string]string{
		"workspaceId": projectID,
		"environment": environment,
		"secretPath":  secretPath,
		"secretValue": newValue,
		"type":        "shared",
	}

	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshalling update payload: %w", err)
	}

	body, err := c.doRequest(ctx, http.MethodPatch, "/api/v3/secrets/raw/"+url.PathEscape(secretName), nil, jsonBody)
	if err != nil {
		return nil, fmt.Errorf("updating secret %q: %w", secretName, err)
	}

	var resp singleResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing update response: %w", err)
	}

	s := resp.Secret.toSecret()
	return &s, nil
}

// Delete removes a secret by name.
func (c *Client) Delete(ctx context.Context, projectID, environment, secretPath, secretName string) error {
	payload := map[string]string{
		"workspaceId": projectID,
		"environment": environment,
		"secretPath":  secretPath,
		"type":        "shared",
	}

	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshalling delete payload: %w", err)
	}

	_, err = c.doRequest(ctx, http.MethodDelete, "/api/v3/secrets/raw/"+url.PathEscape(secretName), nil, jsonBody)
	if err != nil {
		return fmt.Errorf("deleting secret %q: %w", secretName, err)
	}

	return nil
}

// ListFolders returns folders at the given path within a project/environment.
func (c *Client) ListFolders(ctx context.Context, projectID, environment, secretPath string) ([]secrets.Folder, error) {
	params := url.Values{
		"workspaceId": {projectID},
		"environment": {environment},
		"path":        {secretPath},
	}

	body, err := c.doRequest(ctx, http.MethodGet, "/api/v1/folders", params, nil)
	if err != nil {
		return nil, fmt.Errorf("listing folders: %w", err)
	}

	var resp listFoldersResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing folders response: %w", err)
	}

	result := make([]secrets.Folder, len(resp.Folders))
	for i, f := range resp.Folders {
		result[i] = secrets.Folder{ID: f.ID, Name: f.Name}
	}
	return result, nil
}

// CreateFolder creates a new folder at the given path.
func (c *Client) CreateFolder(ctx context.Context, projectID, environment, secretPath, folderName string) (*secrets.Folder, error) {
	payload := map[string]string{
		"workspaceId": projectID,
		"environment": environment,
		"path":        secretPath,
		"name":        folderName,
	}
	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshalling create folder payload: %w", err)
	}
	body, err := c.doRequest(ctx, http.MethodPost, "/api/v1/folders", nil, jsonBody)
	if err != nil {
		return nil, fmt.Errorf("creating folder %q: %w", folderName, err)
	}
	var resp createFolderResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing create folder response: %w", err)
	}
	return &secrets.Folder{ID: resp.Folder.ID, Name: resp.Folder.Name}, nil
}

// DeleteFolder deletes a folder by name at the given path.
func (c *Client) DeleteFolder(ctx context.Context, projectID, environment, secretPath, folderName string) error {
	payload := map[string]string{
		"workspaceId": projectID,
		"environment": environment,
		"path":        secretPath,
	}
	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshalling delete folder payload: %w", err)
	}
	_, err = c.doRequest(ctx, http.MethodDelete, "/api/v1/folders/"+url.PathEscape(folderName), nil, jsonBody)
	if err != nil {
		return fmt.Errorf("deleting folder %q: %w", folderName, err)
	}
	return nil
}

// ResolveProjectID resolves a project slug to its UUID.
// Returns the input unchanged if it looks like a UUID.
func (c *Client) ResolveProjectID(ctx context.Context, slugOrID string) (string, error) {
	// UUIDs contain hyphens at specific positions and are 36 chars
	if len(slugOrID) == 36 && slugOrID[8] == '-' && slugOrID[13] == '-' {
		return slugOrID, nil
	}

	projects, err := c.ListProjects(ctx)
	if err != nil {
		return "", fmt.Errorf("resolving project slug %q: %w", slugOrID, err)
	}
	for _, p := range projects {
		if p.Slug == slugOrID {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("project %q not found", slugOrID)
}

// --- HTTP helper ---

// doRequest executes an authenticated HTTP request against the Infisical API.
// It handles auth headers, error responses, and token expiry detection.
func (c *Client) doRequest(ctx context.Context, method, path string, params url.Values, jsonBody []byte) ([]byte, error) {
	token, err := c.getValidToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting machine auth token: %w", err)
	}

	reqURL := c.baseURL + path
	if len(params) > 0 {
		reqURL += "?" + params.Encode()
	}

	var bodyReader io.Reader
	if jsonBody != nil {
		bodyReader = strings.NewReader(string(jsonBody))
	}

	req, err := http.NewRequestWithContext(ctx, method, reqURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token)
	if jsonBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		c.mu.Lock()
		c.accessToken = ""
		c.tokenExpiry = time.Time{}
		c.mu.Unlock()
		return nil, fmt.Errorf("HTTP %d from secrets provider: %w", resp.StatusCode, secrets.ErrAuthFailed)
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("HTTP %d from secrets provider: %w", resp.StatusCode, secrets.ErrSecretNotFound)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Message    string `json:"message"`
			Error      string `json:"error"`
			StatusCode int    `json:"statusCode"`
		}
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Message != "" {
			return nil, fmt.Errorf("API error (HTTP %d): %s", resp.StatusCode, apiErr.Message)
		}
		return nil, fmt.Errorf("API error (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}
