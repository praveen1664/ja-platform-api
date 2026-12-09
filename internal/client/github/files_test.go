package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
)

func TestGetFile(t *testing.T) {
	// Setup mock server
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	// Setup client
	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL
	client.client.UploadURL = baseURL

	// Test case: Success
	mux.HandleFunc("/repos/owner/repo/contents/path/to/file.txt", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET request, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		content := base64.StdEncoding.EncodeToString([]byte("file content"))
		resp := map[string]interface{}{
			"content":  content,
			"encoding": "base64",
			"sha":      "test-sha",
			"type":     "file",
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	content, sha, err := client.GetFile(ctx, "owner", "repo", "path/to/file.txt", "main")
	if err != nil {
		t.Fatalf("GetFile returned error: %v", err)
	}
	if content != "file content" {
		t.Errorf("Expected content 'file content', got '%s'", content)
	}
	if sha != "test-sha" {
		t.Errorf("Expected SHA 'test-sha', got '%s'", sha)
	}
}

func TestGetFile_NotFound(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL

	mux.HandleFunc("/repos/owner/repo/contents/missing.txt", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, _, err := client.GetFile(ctx, "owner", "repo", "missing.txt", "main")
	if err == nil {
		t.Fatal("Expected error for missing file, got nil")
	}
}

func TestUpdateFile(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := authctx.WithUser(context.Background(), &authctx.User{Name: "Test User", Email: "test@example.com"})
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL
	client.client.UploadURL = baseURL

	mux.HandleFunc("/repos/owner/repo/contents/existing-file.txt", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("Expected PUT request, got %s", r.Method)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `{"content":{"name":"existing-file.txt"}}`)
	})

	err := client.UpdateFile(ctx, "owner", "repo", "existing-file.txt", "content", "sha", "msg", "main")
	if err != nil {
		t.Fatalf("UpdateFile returned error: %v", err)
	}
}

func TestUpdateFile_Error(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := authctx.WithUser(context.Background(), &authctx.User{Name: "Test User", Email: "test@example.com"})
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL

	mux.HandleFunc("/repos/owner/repo/contents/existing-file.txt", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	err := client.UpdateFile(ctx, "owner", "repo", "existing-file.txt", "content", "sha", "msg", "main")
	if err == nil {
		t.Fatal("Expected error for UpdateFile failure, got nil")
	}
}

func TestListDirectoryFiles(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL
	client.client.UploadURL = baseURL

	// Mock the directory listing
	mux.HandleFunc("/repos/owner/repo/contents/test-dir", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET request, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		resp := []map[string]interface{}{
			{
				"name": "file1.txt",
				"path": "test-dir/file1.txt",
				"type": "file",
				"sha":  "sha1",
			},
			{
				"name": "file2.yaml",
				"path": "test-dir/file2.yaml",
				"type": "file",
				"sha":  "sha2",
			},
			{
				"name": "subdir",
				"path": "test-dir/subdir",
				"type": "dir",
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	// Mock file contents
	mux.HandleFunc("/repos/owner/repo/contents/test-dir/file1.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		content := base64.StdEncoding.EncodeToString([]byte("content1"))
		resp := map[string]interface{}{
			"content":  content,
			"encoding": "base64",
			"sha":      "sha1",
			"type":     "file",
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	mux.HandleFunc("/repos/owner/repo/contents/test-dir/file2.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		content := base64.StdEncoding.EncodeToString([]byte("content2"))
		resp := map[string]interface{}{
			"content":  content,
			"encoding": "base64",
			"sha":      "sha2",
			"type":     "file",
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	// Mock subdirectory contents
	mux.HandleFunc("/repos/owner/repo/contents/test-dir/subdir", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := []map[string]interface{}{
			{
				"name": "file3.json",
				"path": "test-dir/subdir/file3.json",
				"type": "file",
				"sha":  "sha3",
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	mux.HandleFunc("/repos/owner/repo/contents/test-dir/subdir/file3.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		content := base64.StdEncoding.EncodeToString([]byte("content3"))
		resp := map[string]interface{}{
			"content":  content,
			"encoding": "base64",
			"sha":      "sha3",
			"type":     "file",
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	files, err := client.ListDirectoryFiles(ctx, "owner", "repo", "test-dir", "main")
	if err != nil {
		t.Fatalf("ListDirectoryFiles returned error: %v", err)
	}

	if len(files) != 3 {
		t.Fatalf("Expected 3 files, got %d", len(files))
	}

	// Verify file contents
	expectedFiles := map[string]string{
		"test-dir/file1.txt":         "content1",
		"test-dir/file2.yaml":        "content2",
		"test-dir/subdir/file3.json": "content3",
	}

	for _, file := range files {
		expectedContent, exists := expectedFiles[file.Path]
		if !exists {
			t.Errorf("Unexpected file path: %s", file.Path)
		}
		if file.Content != expectedContent {
			t.Errorf("File %s: expected content '%s', got '%s'", file.Path, expectedContent, file.Content)
		}
		if file.Type != "file" {
			t.Errorf("File %s: expected type 'file', got '%s'", file.Path, file.Type)
		}
	}
}

func TestListDirectoryFiles_NotFound(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL

	mux.HandleFunc("/repos/owner/repo/contents/missing-dir", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, err := client.ListDirectoryFiles(ctx, "owner", "repo", "missing-dir", "main")
	if err == nil {
		t.Fatal("Expected error for missing directory, got nil")
	}
}

func TestListDirectories(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL

	mux.HandleFunc("/repos/owner/repo/contents/test-dir", func(w http.ResponseWriter, r *http.Request) {
		resp := []map[string]interface{}{
			{
				"name": "dir1",
				"path": "test-dir/dir1",
				"type": "dir",
			},
			{
				"name": "file1.txt",
				"path": "test-dir/file1.txt",
				"type": "file",
			},
			{
				"name": "dir2",
				"path": "test-dir/dir2",
				"type": "dir",
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	dirs, err := client.ListDirectories(ctx, "owner", "repo", "test-dir", "main")
	if err != nil {
		t.Fatalf("ListDirectories returned error: %v", err)
	}

	if len(dirs) != 2 {
		t.Fatalf("Expected 2 directories, got %d", len(dirs))
	}

	expectedDirs := map[string]bool{"dir1": true, "dir2": true}
	for _, dir := range dirs {
		if !expectedDirs[dir] {
			t.Errorf("Unexpected directory: %s", dir)
		}
	}
}

func TestListDirectories_NotFound(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL

	mux.HandleFunc("/repos/owner/repo/contents/missing-dir", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, err := client.ListDirectories(ctx, "owner", "repo", "missing-dir", "main")
	if err == nil {
		t.Fatal("Expected error for missing directory, got nil")
	}
}

func TestGetTree(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL

	// Mock commit endpoint
	mux.HandleFunc("/repos/owner/repo/commits/main", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET request, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]interface{}{
			"sha": "commit-sha",
			"commit": map[string]interface{}{
				"tree": map[string]interface{}{
					"sha": "tree-sha",
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	// Mock tree endpoint
	mux.HandleFunc("/repos/owner/repo/git/trees/tree-sha", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET request, got %s", r.Method)
		}
		recursive := r.URL.Query().Get("recursive")
		if recursive != "1" {
			t.Error("Expected recursive=1 query parameter")
		}
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]interface{}{
			"sha": "tree-sha",
			"tree": []map[string]interface{}{
				{
					"path": "README.md",
					"type": "blob",
					"sha":  "readme-sha",
					"size": 1234,
					"mode": "100644",
				},
				{
					"path": "src",
					"type": "tree",
					"sha":  "src-sha",
					"mode": "040000",
				},
				{
					"path": "src/main.go",
					"type": "blob",
					"sha":  "main-sha",
					"size": 567,
					"mode": "100644",
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	entries, err := client.GetTree(ctx, "owner", "repo", "main", true)
	if err != nil {
		t.Fatalf("GetTree returned error: %v", err)
	}

	if len(entries) != 3 {
		t.Fatalf("Expected 3 tree entries, got %d", len(entries))
	}

	// Verify entries
	expectedEntries := map[string]struct {
		Type string
		SHA  string
		Size int
		Mode string
	}{
		"README.md":   {Type: "blob", SHA: "readme-sha", Size: 1234, Mode: "100644"},
		"src":         {Type: "tree", SHA: "src-sha", Size: 0, Mode: "040000"},
		"src/main.go": {Type: "blob", SHA: "main-sha", Size: 567, Mode: "100644"},
	}

	for _, entry := range entries {
		expected, exists := expectedEntries[entry.Path]
		if !exists {
			t.Errorf("Unexpected tree entry: %s", entry.Path)
			continue
		}
		if entry.Type != expected.Type {
			t.Errorf("Entry %s: expected type %s, got %s", entry.Path, expected.Type, entry.Type)
		}
		if entry.SHA != expected.SHA {
			t.Errorf("Entry %s: expected SHA %s, got %s", entry.Path, expected.SHA, entry.SHA)
		}
		if entry.Size != expected.Size {
			t.Errorf("Entry %s: expected size %d, got %d", entry.Path, expected.Size, entry.Size)
		}
		if entry.Mode != expected.Mode {
			t.Errorf("Entry %s: expected mode %s, got %s", entry.Path, expected.Mode, entry.Mode)
		}
	}
}

func TestGetTree_CommitNotFound(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL

	mux.HandleFunc("/repos/owner/repo/commits/nonexistent", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, err := client.GetTree(ctx, "owner", "repo", "nonexistent", true)
	if err == nil {
		t.Fatal("Expected error for nonexistent commit, got nil")
	}
}

func TestGetTree_TreeNotFound(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	baseURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = baseURL

	mux.HandleFunc("/repos/owner/repo/commits/main", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]interface{}{
			"sha": "commit-sha",
			"commit": map[string]interface{}{
				"tree": map[string]interface{}{
					"sha": "tree-sha",
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	mux.HandleFunc("/repos/owner/repo/git/trees/tree-sha", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, err := client.GetTree(ctx, "owner", "repo", "main", true)
	if err == nil {
		t.Fatal("Expected error for missing tree, got nil")
	}
}

func TestUpdateFile_SetsCoAuthor(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := authctx.WithUser(context.Background(), &authctx.User{
		Name:  "Advancetechie",
		Email: "advancetechie@justadvancetechnology.io",
	})
	client := NewClient(ctx, "test-token")
	u, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = u
	client.client.UploadURL = u

	mux.HandleFunc("/repos/owner/repo/contents/file.txt", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}

		msg, _ := body["message"].(string)
		wantTrailer := "Co-authored-by: Advancetechie <advancetechie@justadvancetechnology.io>"
		if !strings.Contains(msg, wantTrailer) {
			t.Errorf("message missing Co-authored-by trailer.\ngot:  %q\nwant: contains %q", msg, wantTrailer)
		}

		// Author and Committer should NOT be set — let GitHub App handle both
		if _, has := body["author"]; has {
			t.Error("request body should NOT contain 'author' — let GitHub App default for verified signature")
		}

		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `{"content":{"name":"file.txt"}}`)
	})

	err := client.UpdateFile(ctx, "owner", "repo", "file.txt", "content", "sha", "msg", "main")
	if err != nil {
		t.Fatalf("UpdateFile returned error: %v", err)
	}
}

func TestCreateFilesAsCommit_SetsCoAuthor(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx := authctx.WithUser(context.Background(), &authctx.User{
		Name:  "Advancetechie",
		Email: "advancetechie@justadvancetechnology.io",
	})
	client := NewClient(ctx, "test-token")
	u, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = u
	client.client.UploadURL = u

	mux.HandleFunc("/repos/owner/repo/git/ref/heads/main", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"ref":"refs/heads/main","object":{"sha":"base-sha"}}`)
	})

	mux.HandleFunc("/repos/owner/repo/git/trees", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"sha":"tree-sha"}`)
	})

	mux.HandleFunc("/repos/owner/repo/git/commits", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode CreateCommit body: %v", err)
		}

		msg, _ := body["message"].(string)
		wantTrailer := "Co-authored-by: Advancetechie <advancetechie@justadvancetechnology.io>"
		if !strings.Contains(msg, wantTrailer) {
			t.Errorf("message missing Co-authored-by trailer.\ngot:  %q\nwant: contains %q", msg, wantTrailer)
		}

		// Author and Committer should NOT be set — let GitHub App default for signing
		if _, has := body["author"]; has {
			t.Error("should NOT contain 'author' — let GitHub App default")
		}
		if _, has := body["committer"]; has {
			t.Error("should NOT contain 'committer' — let GitHub App default")
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"sha":"commit-sha"}`)
	})

	mux.HandleFunc("/repos/owner/repo/git/refs/heads/main", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"ref":"refs/heads/main","object":{"sha":"commit-sha"}}`)
	})

	err := client.CreateFilesAsCommit(ctx, "owner", "repo", "main", "feat: verified commit", []NewFileEntry{
		{Path: "config.yaml", Content: "key: value"},
	})
	if err != nil {
		t.Fatalf("CreateFilesAsCommit returned error: %v", err)
	}
}

func TestCreateFilesAsCommit_RejectsNoUser(t *testing.T) {
	c := &Client{} // nil inner client is fine — we should fail before any API call
	err := c.CreateFilesAsCommit(context.Background(), "owner", "repo", "main", "msg", nil)
	if err == nil {
		t.Fatal("CreateFilesAsCommit() with no user in context should return error")
	}
	want := "commit author required: no authenticated user in context"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestCreateFile_RejectsNoUser(t *testing.T) {
	c := &Client{}
	err := c.CreateFile(context.Background(), "owner", "repo", "path", "content", "msg", "main")
	if err == nil {
		t.Fatal("CreateFile() with no user in context should return error")
	}
	want := "commit author required: no authenticated user in context"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestUpdateFile_RejectsNoUser(t *testing.T) {
	c := &Client{}
	err := c.UpdateFile(context.Background(), "owner", "repo", "path", "content", "sha", "msg", "main")
	if err == nil {
		t.Fatal("UpdateFile() with no user in context should return error")
	}
	want := "commit author required: no authenticated user in context"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestCreateFilesAsCommit_AcceptsUserInContext(t *testing.T) {
	// Verify the method gets past the user check (will fail on nil GitHub client, which is expected)
	user := &authctx.User{Name: "Test", Email: "test@example.com"}
	ctx := authctx.WithUser(context.Background(), user)

	c := &Client{} // nil inner client — will panic/fail on API call, but we only test the guard

	defer func() {
		if r := recover(); r != nil {
			// Panic means we got past the guard — nil client dereference is expected
			t.Logf("recovered expected panic from nil client: %v", r)
		}
	}()

	err := c.CreateFilesAsCommit(ctx, "owner", "repo", "main", "msg", nil)
	if err == nil {
		t.Skip("unexpected nil error — GitHub client mock may be needed")
	}
	// The error should NOT be about missing user
	if err.Error() == "commit author required: no authenticated user in context" {
		t.Error("CreateFilesAsCommit() rejected valid user in context")
	}
}
