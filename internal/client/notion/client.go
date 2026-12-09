// Package notion provides a thin, read-only HTTP client for the Notion API.
// It is used to resolve runbook links (e.g. shared in Slack) to their full
// text content by recursively reading block children.
//
// See: https://developers.notion.com/guides/data-apis/working-with-page-content
// See: https://developers.notion.com/reference/get-block-children
package notion

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// Upstream API calls are bounded: a hung upstream must not become a hung request.
const notionRequestTimeout = 30 * time.Second

const (
	// defaultBaseURL is the Notion API base URL.
	defaultBaseURL = "https://api.notion.com"
	// notionVersion is the API version pinned for all requests. Required by
	// Notion — omitting it returns a 400 "missing_version" error.
	notionVersion = "2026-03-11"
	// blockChildrenPageSize is the max page size Notion allows per request.
	blockChildrenPageSize = 100
)

// textBlockTypes are the block types whose text lives in a "rich_text" array
// under the type-named key. Other block types (dividers, images, etc.) carry
// no primary body text and are skipped.
var textBlockTypes = map[string]bool{
	"paragraph":          true,
	"heading_1":          true,
	"heading_2":          true,
	"heading_3":          true,
	"heading_4":          true,
	"bulleted_list_item": true,
	"numbered_list_item": true,
	"to_do":              true,
	"toggle":             true,
	"code":               true,
	"quote":              true,
	"callout":            true,
	"template":           true,
}

// Client is a read-only HTTP client for the Notion API.
// Implements service.NotionClientInterface.
type Client struct {
	baseURL    string
	authToken  string
	httpClient *http.Client
}

// NewClient creates a new Notion API client authenticated with an internal
// integration token (see https://developers.notion.com/guides/get-started/internal-connections).
func NewClient(authToken string) *Client {
	return &Client{
		baseURL:   defaultBaseURL,
		authToken: authToken,
		httpClient: &http.Client{
			Timeout: notionRequestTimeout,
		},
	}
}

// newClientWithBaseURL creates a client pointed at a custom base URL.
// Intended for tests (e.g. httptest.Server).
func newClientWithBaseURL(baseURL, authToken string) *Client {
	c := NewClient(authToken)
	c.baseURL = baseURL
	return c
}

// Verify interface compliance at compile time.
var _ service.NotionClientInterface = (*Client)(nil)

// notionBlockChildrenResponse mirrors the Notion "retrieve block children" response.
type notionBlockChildrenResponse struct {
	Results    []json.RawMessage `json:"results"`
	HasMore    bool              `json:"has_more"`
	NextCursor *string           `json:"next_cursor"`
}

// notionBlock mirrors the common fields of a Notion block object. Type-specific
// content (e.g. "paragraph") is decoded separately via richTextPayload.
type notionBlock struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	HasChildren bool   `json:"has_children"`
}

// richTextObject mirrors a single Notion rich text object.
type richTextObject struct {
	PlainText string `json:"plain_text"`
}

// GetBlockChildren retrieves one page of blockID's children from the Notion API.
// Pass an empty startCursor to fetch the first page.
func (c *Client) GetBlockChildren(ctx context.Context, blockID, startCursor string) (*service.NotionBlockPage, error) {
	reqURL := fmt.Sprintf("%s/v1/blocks/%s/children", c.baseURL, url.PathEscape(blockID))

	q := url.Values{}
	q.Set("page_size", strconv.Itoa(blockChildrenPageSize))
	if startCursor != "" {
		q.Set("start_cursor", startCursor)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL+"?"+q.Encode(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.authToken)
	req.Header.Set("Notion-Version", notionVersion)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get block children request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, &service.NotionAPIError{StatusCode: resp.StatusCode, Body: string(respBody)}
	}

	var raw notionBlockChildrenResponse
	if err := json.Unmarshal(respBody, &raw); err != nil {
		return nil, fmt.Errorf("failed to parse block children response: %w", err)
	}

	page := &service.NotionBlockPage{
		HasMore: raw.HasMore,
	}
	if raw.NextCursor != nil {
		page.NextCursor = *raw.NextCursor
	}

	for _, rawBlock := range raw.Results {
		block, err := decodeBlock(rawBlock)
		if err != nil {
			return nil, fmt.Errorf("failed to parse block: %w", err)
		}
		page.Results = append(page.Results, block)
	}

	return page, nil
}

// decodeBlock decodes a single raw block object into a flattened service.NotionBlock,
// extracting plain text from the type-specific rich_text array when present.
func decodeBlock(raw json.RawMessage) (service.NotionBlock, error) {
	var b notionBlock
	if err := json.Unmarshal(raw, &b); err != nil {
		return service.NotionBlock{}, err
	}

	block := service.NotionBlock{
		ID:          b.ID,
		Type:        b.Type,
		HasChildren: b.HasChildren,
	}

	if !textBlockTypes[b.Type] {
		return block, nil
	}

	// The type-specific payload lives under a key named after the block type,
	// e.g. {"type": "paragraph", "paragraph": {"rich_text": [...]}}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		return block, nil //nolint:nilerr // best-effort: skip text extraction on malformed payload
	}

	typePayload, ok := payload[b.Type]
	if !ok {
		return block, nil
	}

	var content struct {
		RichText []richTextObject `json:"rich_text"`
	}
	if err := json.Unmarshal(typePayload, &content); err != nil {
		return block, nil //nolint:nilerr // best-effort: skip text extraction on malformed payload
	}

	var texts []string
	for _, rt := range content.RichText {
		if rt.PlainText != "" {
			texts = append(texts, rt.PlainText)
		}
	}
	block.Text = strings.Join(texts, "")

	return block, nil
}
