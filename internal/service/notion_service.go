package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/errgroup"
)

// ErrInvalidPageURL is returned (wrapped) when a Notion page URL does not
// contain a recognizable Notion page ID.
var ErrInvalidPageURL = errors.New("invalid notion page url")

// NotionAPIError represents a non-2xx response from the Notion API.
// Defined in the service package so handlers can use errors.As without
// creating an import cycle with the client package.
type NotionAPIError struct {
	StatusCode int
	Body       string
}

func (e *NotionAPIError) Error() string {
	return fmt.Sprintf("notion API error (status %d): %s", e.StatusCode, e.Body)
}

// NotionBlock is a single (already text-flattened) Notion block.
type NotionBlock struct {
	ID          string
	Type        string
	Text        string // concatenated plain_text for text-bearing block types; empty otherwise
	HasChildren bool
}

// NotionBlockPage is a single page of the "retrieve block children" response.
type NotionBlockPage struct {
	Results    []NotionBlock
	HasMore    bool
	NextCursor string
}

// NotionClientInterface abstracts the Notion API operations used by NotionService.
// Defined in the service package (where consumed), not the client package —
// matches the SyncClientInterface convention used for ArgoCD.
type NotionClientInterface interface {
	// GetBlockChildren retrieves one page of a block's children.
	// Pass an empty startCursor to fetch the first page.
	GetBlockChildren(ctx context.Context, blockID, startCursor string) (*NotionBlockPage, error)
}

// NotionPage is the resolved, flattened text content of a Notion page.
type NotionPage struct {
	URL    string
	PageID string
	Text   string
}

// NotionServiceInterface abstracts read-only Notion page resolution for handlers/tests.
type NotionServiceInterface interface {
	// GetPage resolves any Notion page URL to its full plain-text content,
	// recursively reading nested blocks. Read-only — the page must be shared
	// with JAS's Notion integration.
	GetPage(ctx context.Context, pageURL string) (*NotionPage, error)
}

// defaultFetchConcurrency bounds the number of concurrent Notion "retrieve
// block children" requests issued while resolving a single page. A page tree
// fans out roughly one request per nested block, so a sequential recursion
// issues hundreds of serial round-trips; this caps in-flight requests instead
// of serializing them.
const defaultFetchConcurrency = 8

// NotionService implements NotionServiceInterface using the Notion "retrieve
// block children" API, recursing into nested blocks and following pagination.
type NotionService struct {
	client         NotionClientInterface
	logger         zerolog.Logger
	maxConcurrency int
}

// NewNotionService creates a new read-only Notion page-fetching service.
func NewNotionService(client NotionClientInterface) NotionServiceInterface {
	return newNotionService(client, defaultFetchConcurrency)
}

// newNotionService builds a NotionService with an explicit concurrency limit.
// Unexported — used by tests that assert the bound is honored.
func newNotionService(client NotionClientInterface, maxConcurrency int) *NotionService {
	if maxConcurrency < 1 {
		maxConcurrency = 1
	}
	return &NotionService{
		client:         client,
		logger:         log.With().Str("service", "notion").Logger(),
		maxConcurrency: maxConcurrency,
	}
}

// GetPage resolves a Notion page URL (e.g.
// "https://www.notion.so/my-workspace/My-Page-342360fc38d0806b88d0c49038a726d2")
// to its full plain-text content, recursing into nested blocks.
func (s *NotionService) GetPage(ctx context.Context, pageURL string) (*NotionPage, error) {
	pageID, err := extractNotionPageID(pageURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPageURL, err)
	}

	// sem bounds concurrent block-children requests across the whole recursion.
	sem := make(chan struct{}, s.maxConcurrency)
	text, err := s.fetchText(ctx, pageID, sem)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch page content: %w", err)
	}

	return &NotionPage{URL: pageURL, PageID: pageID, Text: text}, nil
}

// fetchText fetches and flattens the text of blockID's children in document
// order. Child subtrees (has_children == true) are fetched concurrently,
// bounded by sem; pagination within a single block is followed serially since
// it is a cursor chain. The output is identical to a sequential DFS walk.
func (s *NotionService) fetchText(ctx context.Context, blockID string, sem chan struct{}) (string, error) {
	blocks, err := s.listAllChildren(ctx, blockID, sem)
	if err != nil {
		return "", err
	}

	// Fan out into child subtrees, writing each result into its own slot so the
	// final assembly stays in document order regardless of completion order.
	childTexts := make([]string, len(blocks))
	g, gctx := errgroup.WithContext(ctx)
	for i, block := range blocks {
		if !block.HasChildren {
			continue
		}
		g.Go(func() error {
			text, err := s.fetchText(gctx, block.ID, sem)
			if err != nil {
				return err
			}
			childTexts[i] = text
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return "", err
	}

	var sb strings.Builder
	for i, block := range blocks {
		appendNonEmpty(&sb, block.Text)
		appendNonEmpty(&sb, childTexts[i])
	}
	return sb.String(), nil
}

// listAllChildren returns every child block of blockID, following pagination
// (next_cursor) to completion. Each request is gated by sem.
func (s *NotionService) listAllChildren(ctx context.Context, blockID string, sem chan struct{}) ([]NotionBlock, error) {
	var blocks []NotionBlock
	cursor := ""
	for {
		page, err := s.getChildren(ctx, blockID, cursor, sem)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, page.Results...)
		if !page.HasMore || page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	return blocks, nil
}

// getChildren issues a single "retrieve block children" request, blocking until
// a concurrency slot is free (or ctx is cancelled). The slot is released before
// the caller recurses into children — that is what prevents deadlock: a
// goroutine never holds a slot while waiting on the children it spawned.
func (s *NotionService) getChildren(ctx context.Context, blockID, cursor string, sem chan struct{}) (*NotionBlockPage, error) {
	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-sem }()
	return s.client.GetBlockChildren(ctx, blockID, cursor)
}

// appendNonEmpty appends text to sb, separated by a newline, skipping empty text.
func appendNonEmpty(sb *strings.Builder, text string) {
	if text == "" {
		return
	}
	if sb.Len() > 0 {
		sb.WriteString("\n")
	}
	sb.WriteString(text)
}

// hexIDPattern matches a trailing 32-character hex Notion object ID, optionally
// followed by a query string or fragment.
var hexIDPattern = regexp.MustCompile(`[0-9a-fA-F]{32}$`)

// hyphenatedUUIDPattern matches an already-hyphenated UUID (8-4-4-4-12).
var hyphenatedUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// extractNotionPageID extracts the Notion page ID from a page URL (or a raw
// page ID) and returns it in canonical hyphenated UUID form.
func extractNotionPageID(pageURL string) (string, error) {
	trimmed := strings.TrimSpace(pageURL)
	if trimmed == "" {
		return "", errors.New("page URL is empty")
	}

	candidate := trimmed
	if u, err := url.Parse(trimmed); err == nil && u.Path != "" {
		segments := strings.Split(strings.Trim(u.Path, "/"), "/")
		candidate = segments[len(segments)-1]
	}

	if match := hexIDPattern.FindString(candidate); match != "" {
		return hyphenateUUID(strings.ToLower(match)), nil
	}

	if hyphenatedUUIDPattern.MatchString(candidate) {
		return strings.ToLower(candidate), nil
	}

	return "", fmt.Errorf("could not find a Notion page ID in %q", pageURL)
}

// hyphenateUUID formats a 32-character hex string as an 8-4-4-4-12 UUID.
func hyphenateUUID(hex string) string {
	return fmt.Sprintf("%s-%s-%s-%s-%s", hex[0:8], hex[8:12], hex[12:16], hex[16:20], hex[20:32])
}
