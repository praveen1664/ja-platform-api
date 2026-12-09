// Package argocd is a thin client for the ArgoCD HTTP API, used for application
// state, sync and diagnostics.
package argocd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// Upstream API calls are bounded: a hung upstream must not become a hung request.
const argoCDRequestTimeout = 30 * time.Second

// Client is an HTTP client for the ArgoCD REST API.
// Implements service.SyncClientInterface.
type Client struct {
	baseURL    string
	authToken  string
	httpClient *http.Client
}

// NewClient creates a new ArgoCD API client.
func NewClient(baseURL, authToken string) *Client {
	return &Client{
		baseURL:   baseURL,
		authToken: authToken,
		httpClient: &http.Client{
			Timeout: argoCDRequestTimeout,
		},
	}
}

// Verify interface compliance at compile time.
var _ service.SyncClientInterface = (*Client)(nil)

// SyncApp triggers a sync for the named application.
func (c *Client) SyncApp(ctx context.Context, appName string, prune, dryRun bool) (*service.SyncResult, error) {
	body := map[string]interface{}{}
	if prune {
		body["prune"] = true
	}
	if dryRun {
		body["dryRun"] = true
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal sync request: %w", err)
	}

	reqURL := fmt.Sprintf("%s/api/v1/applications/%s/sync", c.baseURL, url.PathEscape(appName))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.authToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sync request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sync failed (status %d): %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Status struct {
			Sync struct {
				Status   string `json:"status"`
				Revision string `json:"revision"`
			} `json:"sync"`
		} `json:"status"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse sync response: %w", err)
	}

	return &service.SyncResult{
		Status:   result.Status.Sync.Status,
		Revision: result.Status.Sync.Revision,
	}, nil
}

// GetAppStatus returns the current sync and health status of an application.
func (c *Client) GetAppStatus(ctx context.Context, appName string) (*service.AppStatus, error) {
	reqURL := fmt.Sprintf("%s/api/v1/applications/%s", c.baseURL, url.PathEscape(appName))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.authToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("status request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get status failed (status %d): %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Status struct {
			Sync struct {
				Status   string `json:"status"`
				Revision string `json:"revision"`
			} `json:"sync"`
			Health struct {
				Status string `json:"status"`
			} `json:"health"`
		} `json:"status"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse status response: %w", err)
	}

	return &service.AppStatus{
		SyncStatus:   result.Status.Sync.Status,
		HealthStatus: result.Status.Health.Status,
		Revision:     result.Status.Sync.Revision,
	}, nil
}

// ListApps returns applications matching the given project filter, including their destination cluster.
// Queries ArgoCD API: GET /api/v1/applications?project={project}.
func (c *Client) ListApps(ctx context.Context, project string) ([]service.ArgoApp, error) {
	reqURL := fmt.Sprintf("%s/api/v1/applications?project=%s", c.baseURL, url.QueryEscape(project))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.authToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list apps request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list apps failed (status %d): %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Destination struct {
					Name string `json:"name"`
				} `json:"destination"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse list response: %w", err)
	}

	apps := make([]service.ArgoApp, 0, len(result.Items))
	for _, item := range result.Items {
		apps = append(apps, service.ArgoApp{
			Name:    item.Metadata.Name,
			Cluster: item.Spec.Destination.Name,
		})
	}
	return apps, nil
}

// GetManifests returns the rendered K8s manifests for an application.
func (c *Client) GetManifests(ctx context.Context, appName string) ([]service.RawManifest, error) {
	reqURL := fmt.Sprintf("%s/api/v1/applications/%s/manifests", c.baseURL, url.PathEscape(appName))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.authToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("manifests request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get manifests failed (status %d): %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Manifests []string `json:"manifests"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse manifests response: %w", err)
	}

	var manifests []service.RawManifest
	for _, raw := range result.Manifests {
		var content map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &content); err != nil {
			continue // skip unparseable manifests
		}

		kind, _ := content["kind"].(string)
		metadata, _ := content["metadata"].(map[string]interface{})
		name := ""
		namespace := ""
		if metadata != nil {
			name, _ = metadata["name"].(string)
			namespace, _ = metadata["namespace"].(string)
		}

		manifests = append(manifests, service.RawManifest{
			Kind:      kind,
			Name:      name,
			Namespace: namespace,
			Content:   content,
		})
	}

	return manifests, nil
}
