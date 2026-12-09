package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// MockNotionClient mocks NotionClientInterface for tests. Thread-safe: the
// service fetches sibling subtrees concurrently, so GetBlockChildren may be
// called from multiple goroutines at once.
type MockNotionClient struct {
	mu sync.Mutex
	// pages maps blockID -> ordered pages returned for successive calls
	// (indexed by call count for that blockID).
	pages map[string][]*NotionBlockPage
	calls map[string]int
	err   error
}

func newMockNotionClient() *MockNotionClient {
	return &MockNotionClient{
		pages: make(map[string][]*NotionBlockPage),
		calls: make(map[string]int),
	}
}

func (m *MockNotionClient) GetBlockChildren(_ context.Context, blockID, _ string) (*NotionBlockPage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return nil, m.err
	}
	pages := m.pages[blockID]
	idx := m.calls[blockID]
	m.calls[blockID]++
	if idx >= len(pages) {
		return &NotionBlockPage{}, nil
	}
	return pages[idx], nil
}

func TestExtractNotionPageID(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		want    string
		wantErr bool
	}{
		{
			name: "full page URL with workspace",
			url:  "https://www.notion.so/example-workspace/Example-Page-Title-342360fc38d0806b88d0c49038a726d2",
			want: "342360fc-38d0-806b-88d0-c49038a726d2",
		},
		{
			name: "URL without workspace segment",
			url:  "https://www.notion.so/My-Page-342360fc38d0806b88d0c49038a726d2",
			want: "342360fc-38d0-806b-88d0-c49038a726d2",
		},
		{
			name: "raw 32-char hex ID",
			url:  "342360fc38d0806b88d0c49038a726d2",
			want: "342360fc-38d0-806b-88d0-c49038a726d2",
		},
		{
			name: "already hyphenated UUID",
			url:  "342360fc-38d0-806b-88d0-c49038a726d2",
			want: "342360fc-38d0-806b-88d0-c49038a726d2",
		},
		{
			name:    "empty URL",
			url:     "",
			wantErr: true,
		},
		{
			name:    "no ID present",
			url:     "https://www.notion.so/example-workspace/not-a-valid-page",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extractNotionPageID(tt.url)
			if (err != nil) != tt.wantErr {
				t.Fatalf("extractNotionPageID() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got != tt.want {
				t.Errorf("extractNotionPageID() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNotionService_GetPage_Simple(t *testing.T) {
	pageID := "342360fc-38d0-806b-88d0-c49038a726d2"
	client := newMockNotionClient()
	client.pages[pageID] = []*NotionBlockPage{
		{
			Results: []NotionBlock{
				{ID: "b1", Type: "heading_1", Text: "Page Title"},
				{ID: "b2", Type: "paragraph", Text: "Some content."},
				{ID: "b3", Type: "divider", Text: ""},
			},
			HasMore: false,
		},
	}

	svc := NewNotionService(client)
	page, err := svc.GetPage(context.Background(), "https://www.notion.so/example-workspace/Example-Page-Title-342360fc38d0806b88d0c49038a726d2")
	if err != nil {
		t.Fatalf("GetPage() error = %v", err)
	}
	if page.PageID != pageID {
		t.Errorf("PageID = %q, want %q", page.PageID, pageID)
	}
	want := "Page Title\nSome content."
	if page.Text != want {
		t.Errorf("Text = %q, want %q", page.Text, want)
	}
}

func TestNotionService_GetPage_Pagination(t *testing.T) {
	pageID := "342360fc-38d0-806b-88d0-c49038a726d2"
	client := newMockNotionClient()
	client.pages[pageID] = []*NotionBlockPage{
		{
			Results:    []NotionBlock{{ID: "b1", Type: "paragraph", Text: "page one"}},
			HasMore:    true,
			NextCursor: "cursor-1",
		},
		{
			Results: []NotionBlock{{ID: "b2", Type: "paragraph", Text: "page two"}},
			HasMore: false,
		},
	}

	svc := NewNotionService(client)
	page, err := svc.GetPage(context.Background(), pageID)
	if err != nil {
		t.Fatalf("GetPage() error = %v", err)
	}
	want := "page one\npage two"
	if page.Text != want {
		t.Errorf("Text = %q, want %q", page.Text, want)
	}
}

func TestNotionService_GetPage_NestedBlocks(t *testing.T) {
	pageID := "342360fc-38d0-806b-88d0-c49038a726d2"
	client := newMockNotionClient()
	client.pages[pageID] = []*NotionBlockPage{
		{
			Results: []NotionBlock{
				{ID: "toggle-1", Type: "toggle", Text: "Click to expand", HasChildren: true},
			},
			HasMore: false,
		},
	}
	client.pages["toggle-1"] = []*NotionBlockPage{
		{
			Results: []NotionBlock{
				{ID: "nested-1", Type: "paragraph", Text: "Nested content"},
			},
			HasMore: false,
		},
	}

	svc := NewNotionService(client)
	page, err := svc.GetPage(context.Background(), pageID)
	if err != nil {
		t.Fatalf("GetPage() error = %v", err)
	}
	want := "Click to expand\nNested content"
	if page.Text != want {
		t.Errorf("Text = %q, want %q", page.Text, want)
	}
}

func TestNotionService_GetPage_Empty(t *testing.T) {
	pageID := "342360fc-38d0-806b-88d0-c49038a726d2"
	client := newMockNotionClient()
	client.pages[pageID] = []*NotionBlockPage{{Results: nil, HasMore: false}}

	svc := NewNotionService(client)
	page, err := svc.GetPage(context.Background(), pageID)
	if err != nil {
		t.Fatalf("GetPage() error = %v", err)
	}
	if page.Text != "" {
		t.Errorf("Text = %q, want empty", page.Text)
	}
}

func TestNotionService_GetPage_InvalidURL(t *testing.T) {
	svc := NewNotionService(newMockNotionClient())
	_, err := svc.GetPage(context.Background(), "not a notion url")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, ErrInvalidPageURL) {
		t.Errorf("expected ErrInvalidPageURL, got %v", err)
	}
}

func TestNotionService_GetPage_ClientError(t *testing.T) {
	client := newMockNotionClient()
	client.err = errors.New("boom")

	svc := NewNotionService(client)
	_, err := svc.GetPage(context.Background(), "342360fc38d0806b88d0c49038a726d2")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// fanOutMock models a page whose root has `children` child_page blocks, each
// holding a single paragraph. It records the peak number of concurrent
// GetBlockChildren calls so tests can assert the concurrency bound.
type fanOutMock struct {
	rootID   string
	children int
	delay    time.Duration

	mu          sync.Mutex
	inFlight    int
	maxInFlight int
}

func (m *fanOutMock) enter() {
	m.mu.Lock()
	m.inFlight++
	if m.inFlight > m.maxInFlight {
		m.maxInFlight = m.inFlight
	}
	m.mu.Unlock()
}

func (m *fanOutMock) leave() {
	m.mu.Lock()
	m.inFlight--
	m.mu.Unlock()
}

func (m *fanOutMock) GetBlockChildren(_ context.Context, blockID, _ string) (*NotionBlockPage, error) {
	m.enter()
	defer m.leave()
	time.Sleep(m.delay) // hold the slot so concurrent calls actually overlap

	if blockID == m.rootID {
		results := make([]NotionBlock, m.children)
		for i := range m.children {
			results[i] = NotionBlock{ID: fmt.Sprintf("child-%03d", i), Type: "child_page", HasChildren: true}
		}
		return &NotionBlockPage{Results: results}, nil
	}
	// Leaf: one paragraph whose text encodes the block ID, to assert ordering.
	return &NotionBlockPage{Results: []NotionBlock{{ID: blockID + "-p", Type: "paragraph", Text: "text-" + blockID}}}, nil
}

func TestNotionService_GetPage_ConcurrencyBoundedAndOrdered(t *testing.T) {
	rootID := "342360fc-38d0-806b-88d0-c49038a726d2"
	const n = 12
	const limit = 3
	mock := &fanOutMock{rootID: rootID, children: n, delay: 10 * time.Millisecond}

	svc := newNotionService(mock, limit)
	page, err := svc.GetPage(context.Background(), rootID)
	if err != nil {
		t.Fatalf("GetPage() error = %v", err)
	}

	// Output stays in document order despite out-of-order completion.
	wantLines := make([]string, n)
	for i := range n {
		wantLines[i] = fmt.Sprintf("text-child-%03d", i)
	}
	want := strings.Join(wantLines, "\n")
	if page.Text != want {
		t.Errorf("Text mismatch:\n got=%q\nwant=%q", page.Text, want)
	}

	// Concurrency bound honored, and real parallelism actually occurred.
	if mock.maxInFlight > limit {
		t.Errorf("maxInFlight = %d, exceeds limit %d", mock.maxInFlight, limit)
	}
	if mock.maxInFlight < 2 {
		t.Errorf("maxInFlight = %d, expected concurrent fetches (>=2)", mock.maxInFlight)
	}
}

// childErrMock returns an error for one specific child block, to verify the
// error propagates out of the concurrent fan-out.
type childErrMock struct {
	rootID  string
	failID  string
	failErr error
}

func (m *childErrMock) GetBlockChildren(_ context.Context, blockID, _ string) (*NotionBlockPage, error) {
	switch blockID {
	case m.rootID:
		return &NotionBlockPage{Results: []NotionBlock{
			{ID: "child-ok", Type: "child_page", HasChildren: true},
			{ID: m.failID, Type: "child_page", HasChildren: true},
		}}, nil
	case m.failID:
		return nil, m.failErr
	default:
		return &NotionBlockPage{Results: []NotionBlock{{ID: blockID + "-p", Type: "paragraph", Text: "ok"}}}, nil
	}
}

func TestNotionService_GetPage_ChildErrorPropagates(t *testing.T) {
	rootID := "342360fc-38d0-806b-88d0-c49038a726d2"
	sentinel := errors.New("child boom")
	mock := &childErrMock{rootID: rootID, failID: "child-bad", failErr: sentinel}

	svc := newNotionService(mock, 4)
	_, err := svc.GetPage(context.Background(), rootID)
	if err == nil {
		t.Fatal("expected error from failing child, got nil")
	}
	if !errors.Is(err, sentinel) {
		t.Errorf("expected wrapped sentinel error, got %v", err)
	}
}
