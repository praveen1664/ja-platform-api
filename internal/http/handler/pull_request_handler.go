package handler

import (
	"net/http"
	"strconv"

	"github.com/jinzhu/copier"

	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// PullRequestMonitorHandler handles HTTP requests for pull request monitoring.
type PullRequestMonitorHandler struct {
	service      service.PullRequestServiceInterface
	authzService service.AuthorizationServiceInterface
}

// NewPullRequestMonitorHandler creates a new pull request monitor handler.
func NewPullRequestMonitorHandler(svc service.PullRequestServiceInterface, authzService service.AuthorizationServiceInterface) *PullRequestMonitorHandler {
	return &PullRequestMonitorHandler{
		service:      svc,
		authzService: authzService,
	}
}

// RegisterRoutes registers all pull request monitor API routes.
func (h *PullRequestMonitorHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/pull-requests", h.ListPullRequests)
	mux.HandleFunc("GET /api/v1/pull-requests/{number}", h.GetPullRequestStatus)
	mux.HandleFunc("POST /api/v1/pull-requests/{number}/ready", h.MarkPullRequestReady)
}

// ListPullRequests handles GET /api/v1/pull-requests?owner=X&repo=Y&group=Z&project=P&app=A&provider=Pr&cluster=C&state=S.
func (h *PullRequestMonitorHandler) ListPullRequests(w http.ResponseWriter, r *http.Request) {
	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	input := service.ListPullRequestsInput{
		Owner:    r.URL.Query().Get("owner"),
		Repo:     r.URL.Query().Get("repo"),
		Group:    r.URL.Query().Get("group"),
		Project:  r.URL.Query().Get("project"),
		App:      r.URL.Query().Get("app"),
		Provider: r.URL.Query().Get("provider"),
		Cluster:  r.URL.Query().Get("cluster"),
		State:    r.URL.Query().Get("state"),
	}

	// If a group filter is specified, verify the user can read at least one project in that group
	if input.Group != "" && !h.authzService.CanReadAnyProjectInGroup(user, input.Group) {
		writeError(w, http.StatusForbidden, "Forbidden", "you don't have permission to access this resource")
		return
	}

	prs, err := h.service.ListPullRequests(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list pull requests", err.Error())
		return
	}

	var resp []types.PullRequestStatus
	_ = copier.Copy(&resp, &prs)
	writeJSON(w, resp)
}

// GetPullRequestStatus handles GET /api/v1/pull-requests/{number}?owner=X&repo=Y.
func (h *PullRequestMonitorHandler) GetPullRequestStatus(w http.ResponseWriter, r *http.Request) {
	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	numberStr := r.PathValue("number")
	if numberStr == "" {
		writeError(w, http.StatusBadRequest, "Missing PR number", "PR number is required")
		return
	}

	number, err := strconv.Atoi(numberStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid PR number", "PR number must be an integer")
		return
	}

	input := service.GetPullRequestStatusInput{
		Owner:  r.URL.Query().Get("owner"),
		Repo:   r.URL.Query().Get("repo"),
		Number: number,
	}

	status, err := h.service.GetPullRequestStatus(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to get pull request status", err.Error())
		return
	}

	var resp types.PullRequestStatus
	_ = copier.Copy(&resp, status)
	writeJSON(w, &resp)
}

// MarkPullRequestReady handles POST /api/v1/pull-requests/{number}/ready.
func (h *PullRequestMonitorHandler) MarkPullRequestReady(w http.ResponseWriter, r *http.Request) {
	// Authorization check
	user := requireUser(w, r)
	if user == nil {
		return
	}

	numberStr := r.PathValue("number")
	if numberStr == "" {
		writeError(w, http.StatusBadRequest, "Missing PR number", "PR number is required")
		return
	}

	number, err := strconv.Atoi(numberStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid PR number", "PR number must be an integer")
		return
	}

	input := service.MarkPullRequestReadyInput{
		Owner:  r.URL.Query().Get("owner"),
		Repo:   r.URL.Query().Get("repo"),
		Number: number,
	}

	status, err := h.service.MarkPullRequestReady(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to mark PR as ready", err.Error())
		return
	}

	var resp types.PullRequestStatus
	_ = copier.Copy(&resp, status)
	writeJSON(w, &resp)
}
