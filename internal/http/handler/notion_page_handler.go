package handler

import (
	"errors"
	"net/http"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// NotionPageHandler serves read-only access to arbitrary Notion pages.
// service may be nil — handler returns 501 for all endpoints when not configured
// (i.e. when no Notion integration token is available).
type NotionPageHandler struct {
	service service.NotionServiceInterface
}

// NewNotionPageHandler creates a new Notion page handler. Pass a nil service
// to disable the feature (endpoints will return 501).
func NewNotionPageHandler(notionService service.NotionServiceInterface) *NotionPageHandler {
	return &NotionPageHandler{service: notionService}
}

// RegisterRoutes registers all Notion page API routes.
func (h *NotionPageHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/notion-pages", h.GetPage)
}

// checkAvailable returns false (and writes 501) if the Notion service is nil.
func (h *NotionPageHandler) checkAvailable(w http.ResponseWriter) bool {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "not_implemented", "notion pages not available (Notion integration not configured)")
		return false
	}
	return true
}

type notionPageResponse struct {
	URL    string `json:"url"`
	PageID string `json:"page_id"`
	Text   string `json:"text"`
}

// GetPage handles GET /api/v1/notion-pages?url=<notion-page-url>.
func (h *NotionPageHandler) GetPage(w http.ResponseWriter, r *http.Request) {
	user := requireUser(w, r)
	if user == nil {
		return
	}
	if !h.checkAvailable(w) {
		return
	}

	pageURL := r.URL.Query().Get("url")
	if pageURL == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "url query parameter is required")
		return
	}

	page, err := h.service.GetPage(r.Context(), pageURL)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidPageURL):
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		case isNotionNotFound(err):
			writeError(w, http.StatusNotFound, "not_found", "page not found or not shared with the JAS Notion integration")
			return
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to fetch notion page: "+err.Error())
			return
		}
	}

	writeJSON(w, notionPageResponse{
		URL:    page.URL,
		PageID: page.PageID,
		Text:   page.Text,
	})
}

// isNotionNotFound reports whether err wraps a Notion 404 response.
func isNotionNotFound(err error) bool {
	var apiErr *service.NotionAPIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusNotFound
	}
	return false
}
