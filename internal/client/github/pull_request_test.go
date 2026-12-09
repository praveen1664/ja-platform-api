package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// setupTestClient creates a test client with a mock server.
func setupTestClient(t *testing.T) (*Client, *http.ServeMux, func()) {
	t.Helper()
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)

	ctx := context.Background()
	client := NewClient(ctx, "test-token")
	serverURL, _ := url.Parse(server.URL + "/")
	client.client.BaseURL = serverURL
	client.client.UploadURL = serverURL

	return client, mux, server.Close
}

func TestCreatePullRequest(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("Expected POST request, got %s", r.Method)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, `{"number":1,"title":"Test PR","html_url":"https://github.com/owner/repo/pull/1"}`)
	})

	pr, err := client.CreatePullRequest(ctx, "owner", "repo", "Test PR", "Body", "head", "base")
	if err != nil {
		t.Fatalf("CreatePullRequest returned error: %v", err)
	}
	if pr.GetNumber() != 1 {
		t.Errorf("Expected PR number 1, got %d", pr.GetNumber())
	}
	if pr.GetHTMLURL() != "https://github.com/owner/repo/pull/1" {
		t.Errorf("Expected HTML URL, got %s", pr.GetHTMLURL())
	}
}

func TestCreatePullRequest_Error(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := client.CreatePullRequest(ctx, "owner", "repo", "Test PR", "Body", "head", "base")
	if err == nil {
		t.Fatal("Expected error for CreatePullRequest failure, got nil")
	}
}

func TestGetPullRequest(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/42", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET request, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"number": 42,
			"title": "Test PR",
			"state": "open",
			"merged": false,
			"head": {"sha": "abc123"},
			"html_url": "https://github.com/owner/repo/pull/42"
		}`)
	})

	pr, err := client.GetPullRequest(ctx, "owner", "repo", 42)
	if err != nil {
		t.Fatalf("GetPullRequest returned error: %v", err)
	}
	if pr.GetNumber() != 42 {
		t.Errorf("Expected PR number 42, got %d", pr.GetNumber())
	}
	if pr.GetState() != "open" {
		t.Errorf("Expected state 'open', got %s", pr.GetState())
	}
	if pr.GetHead().GetSHA() != "abc123" {
		t.Errorf("Expected head SHA 'abc123', got %s", pr.GetHead().GetSHA())
	}
}

func TestGetPullRequest_NotFound(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/999", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message": "Not Found"}`)
	})

	_, err := client.GetPullRequest(ctx, "owner", "repo", 999)
	if err == nil {
		t.Fatal("Expected error for non-existent PR, got nil")
	}
}

func TestMergePullRequest(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/42/merge", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("Expected PUT request, got %s", r.Method)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `{"sha": "merge-sha", "merged": true}`)
	})

	err := client.MergePullRequest(ctx, "owner", "repo", 42, "Merge commit message", "squash")
	if err != nil {
		t.Fatalf("MergePullRequest returned error: %v", err)
	}
}

func TestMergePullRequest_Conflict(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/42/merge", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = fmt.Fprint(w, `{"message": "Pull Request is not mergeable"}`)
	})

	err := client.MergePullRequest(ctx, "owner", "repo", 42, "", "merge")
	if err == nil {
		t.Fatal("Expected error for merge conflict, got nil")
	}
}

func TestClosePullRequest(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/42", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("Expected PATCH request, got %s", r.Method)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `{"number": 42, "state": "closed"}`)
	})

	err := client.ClosePullRequest(ctx, "owner", "repo", 42)
	if err != nil {
		t.Fatalf("ClosePullRequest returned error: %v", err)
	}
}

func TestClosePullRequest_Error(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/42", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	err := client.ClosePullRequest(ctx, "owner", "repo", 42)
	if err == nil {
		t.Fatal("Expected error for close failure, got nil")
	}
}

func TestAddLabelsToPullRequest(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/issues/42/labels", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("Expected POST request, got %s", r.Method)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `[{"name": "bug"}, {"name": "enhancement"}]`)
	})

	err := client.AddLabelsToPullRequest(ctx, "owner", "repo", 42, []string{"bug", "enhancement"})
	if err != nil {
		t.Fatalf("AddLabelsToPullRequest returned error: %v", err)
	}
}

func TestAddLabelsToPullRequest_Error(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/issues/42/labels", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	err := client.AddLabelsToPullRequest(ctx, "owner", "repo", 42, []string{"label"})
	if err == nil {
		t.Fatal("Expected error for adding labels failure, got nil")
	}
}

func TestGetCombinedCheckStatus_Success(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	// Mock check runs endpoint
	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"total_count": 2,
			"check_runs": [
				{"name": "build", "status": "completed", "conclusion": "success"},
				{"name": "test", "status": "completed", "conclusion": "success"}
			]
		}`)
	})

	// Mock combined status endpoint
	mux.HandleFunc("/repos/owner/repo/commits/abc123/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"state": "success", "statuses": []}`)
	})

	status, checks, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err != nil {
		t.Fatalf("GetCombinedCheckStatus returned error: %v", err)
	}
	if status != "success" {
		t.Errorf("Expected status 'success', got '%s'", status)
	}
	if len(checks) != 2 {
		t.Errorf("Expected 2 checks, got %d", len(checks))
	}
}

func TestGetCombinedCheckStatus_Pending(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"total_count": 2,
			"check_runs": [
				{"name": "build", "status": "completed", "conclusion": "success"},
				{"name": "test", "status": "in_progress", "conclusion": ""}
			]
		}`)
	})

	mux.HandleFunc("/repos/owner/repo/commits/abc123/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"state": "pending", "statuses": []}`)
	})

	status, _, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err != nil {
		t.Fatalf("GetCombinedCheckStatus returned error: %v", err)
	}
	if status != "pending" {
		t.Errorf("Expected status 'pending', got '%s'", status)
	}
}

func TestGetCombinedCheckStatus_Failure(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"total_count": 2,
			"check_runs": [
				{"name": "build", "status": "completed", "conclusion": "success"},
				{"name": "test", "status": "completed", "conclusion": "failure"}
			]
		}`)
	})

	mux.HandleFunc("/repos/owner/repo/commits/abc123/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"state": "failure", "statuses": []}`)
	})

	status, _, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err != nil {
		t.Fatalf("GetCombinedCheckStatus returned error: %v", err)
	}
	if status != "failure" {
		t.Errorf("Expected status 'failure', got '%s'", status)
	}
}

func TestGetCombinedCheckStatus_NoChecks(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"total_count": 0, "check_runs": []}`)
	})

	mux.HandleFunc("/repos/owner/repo/commits/abc123/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"state": "pending", "statuses": []}`)
	})

	status, _, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err != nil {
		t.Fatalf("GetCombinedCheckStatus returned error: %v", err)
	}
	if status != "no_checks" {
		t.Errorf("Expected status 'no_checks', got '%s'", status)
	}
}

func TestGetCombinedCheckStatus_WithExternalStatus(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"total_count": 0, "check_runs": []}`)
	})

	mux.HandleFunc("/repos/owner/repo/commits/abc123/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"state": "success",
			"statuses": [
				{"context": "ci/jenkins", "state": "success"}
			]
		}`)
	})

	status, checks, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err != nil {
		t.Fatalf("GetCombinedCheckStatus returned error: %v", err)
	}
	if status != "success" {
		t.Errorf("Expected status 'success', got '%s'", status)
	}
	if len(checks) != 1 {
		t.Fatalf("Expected 1 check, got %d", len(checks))
	}
	if checks[0].Name != "ci/jenkins" {
		t.Errorf("Expected check name 'ci/jenkins', got '%s'", checks[0].Name)
	}
}

func TestGetCombinedCheckStatus_SkippedAndNeutral(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"total_count": 3,
			"check_runs": [
				{"name": "build", "status": "completed", "conclusion": "success"},
				{"name": "optional", "status": "completed", "conclusion": "skipped"},
				{"name": "info", "status": "completed", "conclusion": "neutral"}
			]
		}`)
	})

	mux.HandleFunc("/repos/owner/repo/commits/abc123/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"state": "success", "statuses": []}`)
	})

	status, _, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err != nil {
		t.Fatalf("GetCombinedCheckStatus returned error: %v", err)
	}
	if status != "success" {
		t.Errorf("Expected status 'success' (skipped/neutral should pass), got '%s'", status)
	}
}

func TestDeleteBranch(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/git/refs/heads/feature-branch", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("Expected DELETE request, got %s", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	err := client.DeleteBranch(ctx, "owner", "repo", "feature-branch")
	if err != nil {
		t.Fatalf("DeleteBranch returned error: %v", err)
	}
}

func TestDeleteBranch_NotFound(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/git/refs/heads/non-existent", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message": "Reference not found"}`)
	})

	err := client.DeleteBranch(ctx, "owner", "repo", "non-existent")
	if err == nil {
		t.Fatal("Expected error for non-existent branch, got nil")
	}
}

func TestListOpenPullRequests(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET request, got %s", r.Method)
		}
		if r.URL.Query().Get("state") != "open" {
			t.Errorf("Expected state=open, got %s", r.URL.Query().Get("state"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `[
			{"number": 1, "title": "PR 1", "state": "open", "head": {"ref": "branch1", "sha": "sha1"}},
			{"number": 2, "title": "PR 2", "state": "open", "head": {"ref": "branch2", "sha": "sha2"}}
		]`)
	})

	prs, err := client.ListOpenPullRequests(ctx, "owner", "repo")
	if err != nil {
		t.Fatalf("ListOpenPullRequests returned error: %v", err)
	}
	if len(prs) != 2 {
		t.Errorf("Expected 2 PRs, got %d", len(prs))
	}
	if prs[0].GetNumber() != 1 {
		t.Errorf("Expected first PR number 1, got %d", prs[0].GetNumber())
	}
}

func TestListOpenPullRequests_EmptyList(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `[]`)
	})

	prs, err := client.ListOpenPullRequests(ctx, "owner", "repo")
	if err != nil {
		t.Fatalf("ListOpenPullRequests returned error: %v", err)
	}
	if len(prs) != 0 {
		t.Errorf("Expected 0 PRs, got %d", len(prs))
	}
}

func TestListOpenPullRequests_Error(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := client.ListOpenPullRequests(ctx, "owner", "repo")
	if err == nil {
		t.Fatal("Expected error for ListOpenPullRequests failure, got nil")
	}
}

func TestListPullRequestReviews(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/42/reviews", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET request, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `[
			{"id": 1, "user": {"login": "reviewer1"}, "state": "APPROVED"},
			{"id": 2, "user": {"login": "reviewer2"}, "state": "CHANGES_REQUESTED"}
		]`)
	})

	reviews, err := client.ListPullRequestReviews(ctx, "owner", "repo", 42)
	if err != nil {
		t.Fatalf("ListPullRequestReviews returned error: %v", err)
	}
	if len(reviews) != 2 {
		t.Errorf("Expected 2 reviews, got %d", len(reviews))
	}
	if reviews[0].GetUser().GetLogin() != "reviewer1" {
		t.Errorf("Expected first reviewer 'reviewer1', got '%s'", reviews[0].GetUser().GetLogin())
	}
	if reviews[0].GetState() != "APPROVED" {
		t.Errorf("Expected first review state 'APPROVED', got '%s'", reviews[0].GetState())
	}
}

func TestListPullRequestReviews_NotFound(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/999/reviews", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message": "Not Found"}`)
	})

	_, err := client.ListPullRequestReviews(ctx, "owner", "repo", 999)
	if err == nil {
		t.Fatal("Expected error for non-existent PR reviews, got nil")
	}
}

func TestListPullRequestReviews_EmptyList(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/42/reviews", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `[]`)
	})

	reviews, err := client.ListPullRequestReviews(ctx, "owner", "repo", 42)
	if err != nil {
		t.Fatalf("ListPullRequestReviews returned error: %v", err)
	}
	if len(reviews) != 0 {
		t.Errorf("Expected 0 reviews, got %d", len(reviews))
	}
}

func TestGetCombinedCheckStatus_CheckRunsError(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, _, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err == nil {
		t.Fatal("Expected error when check-runs fails, got nil")
	}
}

func TestGetCombinedCheckStatus_CombinedStatusError(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"total_count": 0, "check_runs": []}`)
	})

	mux.HandleFunc("/repos/owner/repo/commits/abc123/status", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, _, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err == nil {
		t.Fatal("Expected error when combined status fails, got nil")
	}
}

func TestGetCombinedCheckStatus_ExternalPendingStatus(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"total_count": 0, "check_runs": []}`)
	})

	mux.HandleFunc("/repos/owner/repo/commits/abc123/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"state": "pending",
			"statuses": [
				{"context": "ci/jenkins", "state": "pending"}
			]
		}`)
	})

	status, checks, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err != nil {
		t.Fatalf("GetCombinedCheckStatus returned error: %v", err)
	}
	if status != "pending" {
		t.Errorf("Expected status 'pending', got '%s'", status)
	}
	if len(checks) != 1 {
		t.Errorf("Expected 1 check, got %d", len(checks))
	}
}

func TestGetCombinedCheckStatus_ExternalFailureStatus(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/commits/abc123/check-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"total_count": 0, "check_runs": []}`)
	})

	mux.HandleFunc("/repos/owner/repo/commits/abc123/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"state": "failure",
			"statuses": [
				{"context": "ci/jenkins", "state": "failure"}
			]
		}`)
	})

	status, _, err := client.GetCombinedCheckStatus(ctx, "owner", "repo", "abc123")
	if err != nil {
		t.Fatalf("GetCombinedCheckStatus returned error: %v", err)
	}
	if status != "failure" {
		t.Errorf("Expected status 'failure', got '%s'", status)
	}
}

// Note: EnableAutoMerge, DisableAutoMerge, and MarkPullRequestReady use GraphQL
// which is harder to mock with the current setup. These would require a more
// sophisticated test setup or integration tests.

func TestCreateDraftPullRequest(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("Expected POST request, got %s", r.Method)
		}
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if draft, ok := body["draft"].(bool); !ok || !draft {
			t.Errorf("Expected draft=true in request body, got %v", body["draft"])
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, `{"number":1,"title":"Test PR","draft":true,"html_url":"https://github.com/owner/repo/pull/1"}`)
	})

	pr, err := client.CreateDraftPullRequest(ctx, "owner", "repo", "Test PR", "Body", "head", "base")
	if err != nil {
		t.Fatalf("CreateDraftPullRequest returned error: %v", err)
	}
	if !pr.GetDraft() {
		t.Error("Expected draft PR")
	}
	if pr.GetNumber() != 1 {
		t.Errorf("Expected PR number 1, got %d", pr.GetNumber())
	}
}

func TestUpdatePullRequestBody(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	mux.HandleFunc("/repos/owner/repo/pulls/42", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("Expected PATCH request, got %s", r.Method)
		}
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["body"] != "new body text" {
			t.Errorf("Expected body='new body text', got %v", body["body"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"number":42,"body":"new body text"}`)
	})

	err := client.UpdatePullRequestBody(ctx, "owner", "repo", 42, "new body text")
	if err != nil {
		t.Fatalf("UpdatePullRequestBody returned error: %v", err)
	}
}

func TestMarkPullRequestReady(t *testing.T) {
	client, mux, cleanup := setupTestClient(t)
	defer cleanup()

	ctx := context.Background()

	// Mock the REST call to get node ID
	mux.HandleFunc("/repos/owner/repo/pulls/42", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"number":42,"node_id":"PR_abc123","draft":true}`)
	})

	// MarkPullRequestReady will fail at GraphQL step (no mock), but we verify it reaches that point
	err := client.MarkPullRequestReady(ctx, "owner", "repo", 42)
	// Expect GraphQL error (server not mocked for GraphQL), not a REST error
	if err == nil {
		t.Log("MarkPullRequestReady succeeded (GraphQL may have been skipped)")
	} else if !strings.Contains(err.Error(), "failed to mark pull request as ready") {
		t.Fatalf("Unexpected error: %v", err)
	}
}
