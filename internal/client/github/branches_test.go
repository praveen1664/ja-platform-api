package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestListBranches(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL
	client.client.UploadURL = serverURL

	mux.HandleFunc("/repos/owner/repo/branches", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET request, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `[
			{"name": "main", "commit": {"sha": "sha1"}},
			{"name": "develop", "commit": {"sha": "sha2"}},
			{"name": "feature-1", "commit": {"sha": "sha3"}}
		]`)
	})

	branches, err := client.ListBranches(ctx, "owner", "repo")
	if err != nil {
		t.Fatalf("ListBranches returned error: %v", err)
	}
	if len(branches) != 3 {
		t.Errorf("Expected 3 branches, got %d", len(branches))
	}
	if branches[0].GetName() != "main" {
		t.Errorf("Expected first branch 'main', got '%s'", branches[0].GetName())
	}
}

func TestListBranches_Empty(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL
	client.client.UploadURL = serverURL

	mux.HandleFunc("/repos/owner/repo/branches", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `[]`)
	})

	branches, err := client.ListBranches(ctx, "owner", "repo")
	if err != nil {
		t.Fatalf("ListBranches returned error: %v", err)
	}
	if len(branches) != 0 {
		t.Errorf("Expected 0 branches, got %d", len(branches))
	}
}

func TestListBranches_Error(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL

	mux.HandleFunc("/repos/owner/repo/branches", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, err := client.ListBranches(ctx, "owner", "repo")
	if err == nil {
		t.Fatal("Expected error for list branches failure, got nil")
	}
}

func TestGetBranch(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL
	client.client.UploadURL = serverURL

	mux.HandleFunc("/repos/owner/repo/branches/main", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"name":"main","commit":{"sha":"test-sha"}}`)
	})

	branch, err := client.GetBranch(ctx, "owner", "repo", "main")
	if err != nil {
		t.Fatalf("GetBranch returned error: %v", err)
	}
	if branch.GetName() != "main" {
		t.Errorf("Expected branch name 'main', got '%s'", branch.GetName())
	}
}

func TestGetBranch_NotFound(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL

	mux.HandleFunc("/repos/owner/repo/branches/nonexistent", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, err := client.GetBranch(ctx, "owner", "repo", "nonexistent")
	if err == nil {
		t.Fatal("Expected error for non-existent branch, got nil")
	}
}

func TestCreateBranch(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL
	client.client.UploadURL = serverURL

	// Mock GetRef for base branch
	mux.HandleFunc("/repos/owner/repo/git/ref/heads/main", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"ref":"refs/heads/main","object":{"sha":"base-sha"}}`)
	})

	// Mock CreateRef for new branch
	mux.HandleFunc("/repos/owner/repo/git/refs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("Expected POST request, got %s", r.Method)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, `{"ref":"refs/heads/new-feature"}`)
	})

	err := client.CreateBranch(ctx, "owner", "repo", "main", "new-feature")
	if err != nil {
		t.Fatalf("CreateBranch returned error: %v", err)
	}
}

func TestCreateBranch_GetRefError(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL

	mux.HandleFunc("/repos/owner/repo/git/ref/heads/main", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	err := client.CreateBranch(ctx, "owner", "repo", "main", "new-feature")
	if err == nil {
		t.Fatal("Expected error when base branch missing, got nil")
	}
}

func TestCreateBranch_CreateRefError(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL
	client.client.UploadURL = serverURL

	mux.HandleFunc("/repos/owner/repo/git/ref/heads/main", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"ref":"refs/heads/main","object":{"sha":"base-sha"}}`)
	})

	mux.HandleFunc("/repos/owner/repo/git/refs", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = fmt.Fprint(w, `{"message": "Reference already exists"}`)
	})

	err := client.CreateBranch(ctx, "owner", "repo", "main", "existing-branch")
	if err == nil {
		t.Fatal("Expected error when branch already exists, got nil")
	}
}
