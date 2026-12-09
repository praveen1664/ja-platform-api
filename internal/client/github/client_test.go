package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestNewClient(t *testing.T) {
	ctx := context.Background()
	token := "test-token"
	client := NewClient(ctx, token)

	if client == nil {
		t.Fatal("NewClient returned nil")
	}
	if client.client == nil {
		t.Fatal("NewClient.client is nil")
	}
	if client.graphql == nil {
		t.Fatal("NewClient.graphql is nil")
	}
}

func TestCheckRateLimit(t *testing.T) {
	// Setup mock server
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	// Setup client
	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL
	client.client.UploadURL = serverURL

	// Mock RateLimits endpoint
	mux.HandleFunc("/rate_limit", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `{"resources":{"core":{"limit":5000,"remaining":4999,"reset":1372700873}}}`)
	})

	// Test
	limits, err := client.CheckRateLimit(ctx)
	if err != nil {
		t.Fatalf("CheckRateLimit returned error: %v", err)
	}
	if limits.Limit != 5000 {
		t.Errorf("Expected limit 5000, got %d", limits.Limit)
	}
}

func TestCheckRateLimit_Error(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL

	mux.HandleFunc("/rate_limit", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := client.CheckRateLimit(ctx)
	if err == nil {
		t.Fatal("Expected error for rate limit failure, got nil")
	}
}

func TestGetRepository(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL
	client.client.UploadURL = serverURL

	mux.HandleFunc("/repos/owner/repo", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET request, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"id": 12345,
			"name": "repo",
			"full_name": "owner/repo",
			"default_branch": "main",
			"private": false
		}`)
	})

	repo, err := client.GetRepository(ctx, "owner", "repo")
	if err != nil {
		t.Fatalf("GetRepository returned error: %v", err)
	}
	if repo.GetName() != "repo" {
		t.Errorf("Expected repo name 'repo', got '%s'", repo.GetName())
	}
	if repo.GetDefaultBranch() != "main" {
		t.Errorf("Expected default branch 'main', got '%s'", repo.GetDefaultBranch())
	}
}

func TestGetRepository_NotFound(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL

	mux.HandleFunc("/repos/owner/nonexistent", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message": "Not Found"}`)
	})

	_, err := client.GetRepository(ctx, "owner", "nonexistent")
	if err == nil {
		t.Fatal("Expected error for non-existent repository, got nil")
	}
}
