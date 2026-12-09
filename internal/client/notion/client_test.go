package notion

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

func TestClient_GetBlockChildren(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expectedPath := "/v1/blocks/test-block-id/children"
		if r.URL.Path != expectedPath {
			t.Errorf("unexpected path: got %s, want %s", r.URL.Path, expectedPath)
		}
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method: got %s, want GET", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("missing or wrong auth header: got %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Notion-Version") != notionVersion {
			t.Errorf("missing or wrong Notion-Version header: got %q", r.Header.Get("Notion-Version"))
		}
		if r.URL.Query().Get("page_size") != "100" {
			t.Errorf("expected page_size=100, got %q", r.URL.Query().Get("page_size"))
		}

		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"results": []map[string]interface{}{
				{
					"id":           "block-1",
					"type":         "paragraph",
					"has_children": false,
					"paragraph": map[string]interface{}{
						"rich_text": []map[string]interface{}{
							{"plain_text": "Hello "},
							{"plain_text": "world"},
						},
					},
				},
				{
					"id":           "block-2",
					"type":         "divider",
					"has_children": false,
					"divider":      map[string]interface{}{},
				},
				{
					"id":           "block-3",
					"type":         "toggle",
					"has_children": true,
					"toggle": map[string]interface{}{
						"rich_text": []map[string]interface{}{
							{"plain_text": "Nested toggle"},
						},
					},
				},
			},
			"has_more":    false,
			"next_cursor": nil,
		})
	}))
	defer server.Close()

	client := newClientWithBaseURL(server.URL, "test-token")
	page, err := client.GetBlockChildren(context.Background(), "test-block-id", "")
	if err != nil {
		t.Fatalf("GetBlockChildren() error = %v", err)
	}

	if len(page.Results) != 3 {
		t.Fatalf("expected 3 blocks, got %d", len(page.Results))
	}
	if page.Results[0].Text != "Hello world" {
		t.Errorf("block[0].Text = %q, want %q", page.Results[0].Text, "Hello world")
	}
	if page.Results[1].Text != "" {
		t.Errorf("block[1] (divider) Text = %q, want empty", page.Results[1].Text)
	}
	if !page.Results[2].HasChildren {
		t.Errorf("block[2].HasChildren = false, want true")
	}
	if page.Results[2].Text != "Nested toggle" {
		t.Errorf("block[2].Text = %q, want %q", page.Results[2].Text, "Nested toggle")
	}
	if page.HasMore {
		t.Errorf("HasMore = true, want false")
	}
}

func TestClient_GetBlockChildren_Pagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cursor := r.URL.Query().Get("start_cursor")
		if cursor == "" {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"results": []map[string]interface{}{
					{
						"id": "block-1", "type": "paragraph", "has_children": false,
						"paragraph": map[string]interface{}{"rich_text": []map[string]interface{}{{"plain_text": "page1"}}},
					},
				},
				"has_more":    true,
				"next_cursor": "cursor-abc",
			})
			return
		}
		if cursor != "cursor-abc" {
			t.Errorf("unexpected cursor: got %q", cursor)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"results": []map[string]interface{}{
				{
					"id": "block-2", "type": "paragraph", "has_children": false,
					"paragraph": map[string]interface{}{"rich_text": []map[string]interface{}{{"plain_text": "page2"}}},
				},
			},
			"has_more":    false,
			"next_cursor": nil,
		})
	}))
	defer server.Close()

	client := newClientWithBaseURL(server.URL, "test-token")

	page1, err := client.GetBlockChildren(context.Background(), "root", "")
	if err != nil {
		t.Fatalf("GetBlockChildren() page1 error = %v", err)
	}
	if !page1.HasMore || page1.NextCursor != "cursor-abc" {
		t.Fatalf("page1 pagination fields wrong: %+v", page1)
	}

	page2, err := client.GetBlockChildren(context.Background(), "root", page1.NextCursor)
	if err != nil {
		t.Fatalf("GetBlockChildren() page2 error = %v", err)
	}
	if page2.HasMore {
		t.Errorf("page2.HasMore = true, want false")
	}
	if page2.Results[0].Text != "page2" {
		t.Errorf("page2.Results[0].Text = %q, want %q", page2.Results[0].Text, "page2")
	}
}

func TestClient_GetBlockChildren_Errors(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
	}{
		{"unauthorized", http.StatusUnauthorized},
		{"not found", http.StatusNotFound},
		{"rate limited", http.StatusTooManyRequests},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"message": "error"})
			}))
			defer server.Close()

			client := newClientWithBaseURL(server.URL, "test-token")
			_, err := client.GetBlockChildren(context.Background(), "test-block-id", "")
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			var apiErr *service.NotionAPIError
			if !asNotionAPIError(err, &apiErr) {
				t.Fatalf("expected *service.NotionAPIError, got %T: %v", err, err)
			}
			if apiErr.StatusCode != tt.statusCode {
				t.Errorf("StatusCode = %d, want %d", apiErr.StatusCode, tt.statusCode)
			}
		})
	}
}

// asNotionAPIError is a small errors.As wrapper kept local to avoid importing
// "errors" solely for this helper in multiple test functions.
func asNotionAPIError(err error, target **service.NotionAPIError) bool {
	e := &service.NotionAPIError{}
	if errors.As(err, &e) {
		*target = e
		return true
	}
	return false
}
