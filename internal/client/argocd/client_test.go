package argocd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClient_SyncApp(t *testing.T) {
	tests := []struct {
		name       string
		appName    string
		prune      bool
		dryRun     bool
		statusCode int
		response   map[string]interface{}
		wantErr    bool
	}{
		{
			name:       "successful sync",
			appName:    "ja-testing-echo",
			prune:      false,
			dryRun:     false,
			statusCode: http.StatusOK,
			response: map[string]interface{}{
				"status": map[string]interface{}{
					"sync": map[string]interface{}{
						"status":   "Synced",
						"revision": "abc123",
					},
				},
			},
			wantErr: false,
		},
		{
			name:       "app not found",
			appName:    "nonexistent-app",
			statusCode: http.StatusNotFound,
			response:   map[string]interface{}{"message": "application not found"},
			wantErr:    true,
		},
		{
			name:       "sync with prune",
			appName:    "ja-testing-echo",
			prune:      true,
			dryRun:     false,
			statusCode: http.StatusOK,
			response: map[string]interface{}{
				"status": map[string]interface{}{
					"sync": map[string]interface{}{
						"status":   "Synced",
						"revision": "def456",
					},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				expectedPath := "/api/v1/applications/" + tt.appName + "/sync"
				if r.URL.Path != expectedPath {
					t.Errorf("unexpected path: got %s, want %s", r.URL.Path, expectedPath)
				}
				if r.Method != http.MethodPost {
					t.Errorf("unexpected method: got %s, want POST", r.Method)
				}
				if r.Header.Get("Authorization") != "Bearer test-token" {
					t.Errorf("missing or wrong auth header")
				}

				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				if tt.prune {
					if prune, ok := body["prune"].(bool); !ok || !prune {
						t.Errorf("expected prune=true in request body")
					}
				}
				if tt.dryRun {
					if dryRun, ok := body["dryRun"].(bool); !ok || !dryRun {
						t.Errorf("expected dryRun=true in request body")
					}
				}

				w.WriteHeader(tt.statusCode)
				_ = json.NewEncoder(w).Encode(tt.response)
			}))
			defer server.Close()

			client := NewClient(server.URL, "test-token")
			result, err := client.SyncApp(context.Background(), tt.appName, tt.prune, tt.dryRun)
			if (err != nil) != tt.wantErr {
				t.Errorf("SyncApp() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && result == nil {
				t.Error("SyncApp() returned nil result on success")
			}
		})
	}
}

func TestClient_GetAppStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method: got %s, want GET", r.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status": map[string]interface{}{
				"sync": map[string]interface{}{
					"status":   "Synced",
					"revision": "abc123",
				},
				"health": map[string]interface{}{
					"status": "Healthy",
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-token")
	status, err := client.GetAppStatus(context.Background(), "test-app")
	if err != nil {
		t.Fatalf("GetAppStatus() error = %v", err)
	}
	if status.SyncStatus != "Synced" {
		t.Errorf("SyncStatus = %q, want %q", status.SyncStatus, "Synced")
	}
	if status.HealthStatus != "Healthy" {
		t.Errorf("HealthStatus = %q, want %q", status.HealthStatus, "Healthy")
	}
}

func TestClient_ListApps(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method: got %s, want GET", r.Method)
		}
		if r.URL.Query().Get("project") != "ja-testing" {
			t.Errorf("unexpected project query: got %s", r.URL.Query().Get("project"))
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"items": []map[string]interface{}{
				{
					"metadata": map[string]interface{}{"name": "apps-dev-1-jatproj81-echo"},
					"spec":     map[string]interface{}{"destination": map[string]interface{}{"name": "apps-dev-1"}},
				},
				{
					"metadata": map[string]interface{}{"name": "apps-dev-1-jatproj81-api"},
					"spec":     map[string]interface{}{"destination": map[string]interface{}{"name": "apps-dev-1"}},
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-token")
	apps, err := client.ListApps(context.Background(), "ja-testing")
	if err != nil {
		t.Fatalf("ListApps() error = %v", err)
	}
	if len(apps) != 2 {
		t.Errorf("ListApps() returned %d apps, want 2", len(apps))
	}
	if apps[0].Name != "apps-dev-1-jatproj81-echo" {
		t.Errorf("apps[0].Name = %q, want apps-dev-1-jatproj81-echo", apps[0].Name)
	}
	if apps[0].Cluster != "apps-dev-1" {
		t.Errorf("apps[0].Cluster = %q, want apps-dev-1", apps[0].Cluster)
	}
}
