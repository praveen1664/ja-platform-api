package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"gopkg.in/yaml.v3"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/commit"
	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/repository"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// CacheListener is called when the project cache refreshes with the updated project list.
type CacheListener func(projects []domain.Project)

// projectRefreshTimeout bounds a cache refresh once it's detached from the
// triggering request's context (see refreshWithLock). Generous relative to the
// ~1-3.5s a full 38-file refresh normally takes, so it only bites on a genuine
// GitHub outage/rate-limit, not on ordinary latency.
const projectRefreshTimeout = 60 * time.Second

// ProjectServiceInterface defines the operations exposed by ProjectService for handlers.
type ProjectServiceInterface interface {
	ListAll(ctx context.Context) ([]domain.Project, error)
	ListByGroup(ctx context.Context, group string) ([]domain.Project, error)
	GetByID(ctx context.Context, id string) (*domain.Project, error)
	GetConfig(ctx context.Context, input GetProjectConfigInput) (string, string, error)
	UpdateConfig(ctx context.Context, input UpdateProjectConfigInput) (int, string, error)
	GetSchema(ctx context.Context) ([]byte, error)
	ListProjectPullRequests(ctx context.Context, input ListProjectPullRequestsInput) (*ListProjectPullRequestsOutput, error)
	AddCacheListener(fn CacheListener)
	GetHeadSHA() string
}

// ProjectService manages the in-memory cache of projects from the infrastructure repository.
// It uses on-demand cache validation, checking remote HEAD SHA on each request.
// Uses pure dynamic architecture - all schema-driven data is stored as map[string]interface{}.
type ProjectService struct {
	github          GitHubServiceInterface
	repo            *repository.ProjectRepository
	repoOwner       string
	repoName        string
	baseBranch      string
	schemaPath      string // Path in the GitHub repo (remote)
	localSchemaPath string // Local file path (checked first)
	validator       *util.SchemaValidator
	schemaContent   []byte // Raw JSON schema content for serving via API
	logger          zerolog.Logger
	listeners       []CacheListener

	// Synchronization for cache refresh
	refreshMu   sync.Mutex
	refreshing  bool
	refreshCond *sync.Cond
}

// NewProjectService creates a new project service
// Parameters:
//   - github: GitHub service interface for API calls
//   - repo: Repository for caching projects
//   - repoOwner, repoName: GitHub repository coordinates
//   - baseBranch: Branch to read from (defaults to "main")
//   - remoteSchemaPath: Path to schema in GitHub repo (e.g., ".schemas/project.schema.json")
//   - localSchemaPath: Local file path to check first (e.g., "schemas/project.schema.json")
//
// Schema loading order: local first, then remote (for development convenience).
func NewProjectService(gh GitHubServiceInterface, repo *repository.ProjectRepository, repoOwner, repoName, baseBranch, remoteSchemaPath, localSchemaPath string) (ProjectServiceInterface, error) {
	if baseBranch == "" {
		baseBranch = "main"
	}

	logger := log.With().Str("service", "project").Logger()

	logger.Info().
		Str("owner", repoOwner).
		Str("repo", repoName).
		Str("remote_schema_path", remoteSchemaPath).
		Str("local_schema_path", localSchemaPath).
		Msg("Loading schema (local first, then remote)")

	var schemaBytes []byte
	var err error

	// Try local file first (for development)
	schemaBytes, err = loadSchemaFromLocalFile(localSchemaPath)
	if err == nil {
		logger.Info().Str("path", localSchemaPath).Msg("Loaded schema from local file")
	} else {
		// Local file not found, try remote
		logger.Debug().
			Err(err).
			Str("local_path", localSchemaPath).
			Msg("Local schema not found, fetching from GitHub")

		schemaBytes, err = fetchSchemaFromGitHub(context.Background(), gh, repoOwner, repoName, remoteSchemaPath, baseBranch)
		if err != nil {
			return nil, fmt.Errorf("failed to load schema from local (%s) or remote (%s): %w", localSchemaPath, remoteSchemaPath, err)
		}
		logger.Info().Str("path", remoteSchemaPath).Msg("Loaded schema from GitHub")
	}

	// Initialize schema validator from content
	validator, err := util.NewSchemaValidatorFromContent(schemaBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize schema validator: %w", err)
	}

	logger.Info().Msg("Schema validator initialized successfully (dynamic architecture)")

	svc := &ProjectService{
		github:          gh,
		repo:            repo,
		repoOwner:       repoOwner,
		repoName:        repoName,
		baseBranch:      baseBranch,
		schemaPath:      remoteSchemaPath,
		localSchemaPath: localSchemaPath,
		validator:       validator,
		schemaContent:   schemaBytes,
		logger:          logger,
		refreshing:      false,
	}
	svc.refreshCond = sync.NewCond(&svc.refreshMu)

	return svc, nil
}

// fetchSchemaFromGitHub fetches schema content from GitHub.
func fetchSchemaFromGitHub(ctx context.Context, gh GitHubServiceInterface, repoOwner, repoName, schemaPath, baseBranch string) ([]byte, error) {
	schemaContent, _, err := gh.GetFile(ctx, repoOwner, repoName, schemaPath, baseBranch)
	if err != nil {
		return nil, err
	}
	return []byte(schemaContent), nil
}

// loadSchemaFromLocalFile loads schema content from a local file (for development).
func loadSchemaFromLocalFile(path string) ([]byte, error) {
	content, err := os.ReadFile(path) //nolint:gosec // G304: path is the configured local schema file, resolved at boot, not caller input
	if err != nil {
		return nil, fmt.Errorf("failed to read local schema file: %w", err)
	}
	return content, nil
}

// ensureFresh validates cache freshness and refreshes if needed.
// Uses mutex to prevent concurrent refreshes.
func (svc *ProjectService) ensureFresh(ctx context.Context) error {
	// 1. If cache is empty, fetch immediately
	if svc.repo.IsEmpty() {
		svc.logger.Info().Msg("Cache empty, fetching from remote")
		return svc.refreshWithLock(ctx)
	}

	// 2. Get remote HEAD SHA
	branch, err := svc.github.GetBranch(ctx, svc.repoOwner, svc.repoName, svc.baseBranch)
	if err != nil {
		return fmt.Errorf("failed to get branch: %w", err)
	}
	remoteHeadSHA := branch.GetCommit().GetSHA()

	// 3. Compare with cached HEAD SHA
	cachedHeadSHA := svc.repo.GetHeadSHA()
	if cachedHeadSHA == remoteHeadSHA {
		svc.logger.Debug().
			Str("head_sha", remoteHeadSHA).
			Msg("Cache is fresh")
		return nil
	}

	// 4. Cache is stale, refresh
	svc.logger.Info().
		Str("cached_sha", cachedHeadSHA).
		Str("remote_sha", remoteHeadSHA).
		Msg("Cache stale, refreshing")

	return svc.refreshWithLock(ctx)
}

// refreshSchema reloads the JSON schema (local first, then remote).
func (svc *ProjectService) refreshSchema(ctx context.Context) error {
	svc.logger.Info().
		Str("local_path", svc.localSchemaPath).
		Str("remote_path", svc.schemaPath).
		Msg("Refreshing schema (local first, then remote)")

	var schemaBytes []byte
	var err error

	// Try local file first (for development)
	schemaBytes, err = loadSchemaFromLocalFile(svc.localSchemaPath)
	if err == nil {
		svc.logger.Debug().Str("path", svc.localSchemaPath).Msg("Refreshed schema from local file")
	} else {
		// Local file not found, try remote
		schemaBytes, err = fetchSchemaFromGitHub(ctx, svc.github, svc.repoOwner, svc.repoName, svc.schemaPath, svc.baseBranch)
		if err != nil {
			return fmt.Errorf("failed to refresh schema from local (%s) or remote (%s): %w", svc.localSchemaPath, svc.schemaPath, err)
		}
		svc.logger.Debug().Str("path", svc.schemaPath).Msg("Refreshed schema from GitHub")
	}

	// Create new schema validator from content
	validator, err := util.NewSchemaValidatorFromContent(schemaBytes)
	if err != nil {
		return fmt.Errorf("failed to create schema validator: %w", err)
	}

	// Replace the old validator and schema content with the new ones
	svc.validator = validator
	svc.schemaContent = schemaBytes

	svc.logger.Info().Msg("Schema refreshed successfully")
	return nil
}

// refreshWithLock ensures only one goroutine refreshes at a time.
// If a refresh is already in progress, other goroutines wait for it to complete.
func (svc *ProjectService) refreshWithLock(ctx context.Context) error {
	svc.refreshMu.Lock()

	// If another goroutine is already refreshing, wait for it
	for svc.refreshing {
		svc.logger.Debug().Msg("Refresh already in progress, waiting...")
		svc.refreshCond.Wait()
		// After waking up, check if cache is now populated
		if !svc.repo.IsEmpty() {
			svc.refreshMu.Unlock()
			svc.logger.Debug().Msg("Cache populated by another goroutine")
			return nil
		}
	}

	// Mark that we're starting a refresh
	svc.refreshing = true
	svc.refreshMu.Unlock()

	// The refresh populates a cache shared by every caller, so it must not die
	// with whichever single request happened to trigger it — that previously let
	// one client's disconnect/timeout cancel the concurrent fetch of every other
	// project file mid-flight (JA-3084), silently truncating the shared RBAC
	// policy for everyone. Detach from the caller's cancellation and give it its
	// own bounded timeout instead.
	refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), projectRefreshTimeout)
	defer cancel()

	// Perform the actual refresh (without holding the lock)
	err := svc.refresh(refreshCtx)

	// Mark refresh as complete and notify waiting goroutines
	svc.refreshMu.Lock()
	svc.refreshing = false
	svc.refreshCond.Broadcast()
	svc.refreshMu.Unlock()

	return err
}

// refresh scans the repository and updates the cache.
func (svc *ProjectService) refresh(ctx context.Context) error {
	svc.logger.Info().
		Str("owner", svc.repoOwner).
		Str("repo", svc.repoName).
		Str("branch", svc.baseBranch).
		Msg("Scanning repository for projects")

	startTime := time.Now()

	// Refresh the schema first to ensure we're using the latest version
	if err := svc.refreshSchema(ctx); err != nil {
		// Log warning but don't fail the entire refresh if schema update fails
		svc.logger.Warn().
			Err(err).
			Msg("Failed to refresh schema, continuing with existing schema")
	}

	// Get the branch to obtain the HEAD SHA
	branch, err := svc.github.GetBranch(ctx, svc.repoOwner, svc.repoName, svc.baseBranch)
	if err != nil {
		return fmt.Errorf("failed to get branch: %w", err)
	}
	headSHA := branch.GetCommit().GetSHA()

	// Get the full tree recursively
	entries, err := svc.github.GetTree(ctx, svc.repoOwner, svc.repoName, svc.baseBranch, true)
	if err != nil {
		return fmt.Errorf("failed to get tree: %w", err)
	}

	svc.logger.Info().
		Int("entries", len(entries)).
		Dur("duration_ms", time.Since(startTime)).
		Msg("Tree retrieved")

	// Parse the tree into domain models
	projects, interrupted := svc.parseTreeIntoProjects(ctx, entries)
	if interrupted {
		// One or more files failed because the fetch itself was aborted (context
		// canceled/deadline exceeded), not because of a genuine per-file parse or
		// validation error. That's a systemic signal the whole batch is suspect,
		// not a reason to distrust one file — so refuse to overwrite the
		// last-known-good cache with this partial result (JA-3084).
		return errors.New("refresh interrupted (context canceled/deadline exceeded) before all project files were fetched, keeping existing cache")
	}

	// Update repository with projects and the actual commit SHA
	svc.repo.SetAll(projects)
	svc.repo.SetHeadSHA(headSHA)

	// Notify listeners of cache refresh
	for _, fn := range svc.listeners {
		fn(projects)
	}

	svc.logger.Info().
		Int("projects", len(projects)).
		Str("head_sha", headSHA).
		Dur("total_duration_ms", time.Since(startTime)).
		Msg("Projects refreshed successfully")

	return nil
}

// parseTreeIntoProjects parses Git tree entries into domain models
// Expected structure: config/project_*.yaml
// Fetches all project files concurrently (one goroutine per file).
// A genuine per-file parse/validation/not-found error is logged and skipped,
// allowing partial success. A context cancellation/deadline error is different:
// it means the fetch itself was aborted, not that the file is bad, so it's
// reported back via the interrupted return value instead of being swallowed —
// the caller must not treat the resulting (incomplete) project list as authoritative.
func (svc *ProjectService) parseTreeIntoProjects(ctx context.Context, entries []github.TreeEntry) (projects []domain.Project, interrupted bool) {
	// Find all project files matching config/project_*.yaml
	var projectFiles []github.TreeEntry
	for _, entry := range entries {
		if entry.Type != treeEntryBlob {
			continue
		}

		if strings.HasPrefix(entry.Path, "config/project_") && strings.HasSuffix(entry.Path, ".yaml") {
			projectFiles = append(projectFiles, entry)
		}
	}

	svc.logger.Info().
		Int("project_files", len(projectFiles)).
		Msg("Found project files")

	// Fetch and parse project files using a bounded worker pool
	const maxWorkers = 10
	type result struct {
		project *domain.Project
		err     error
		path    string
	}
	results := make([]result, len(projectFiles))
	jobs := make(chan int)

	workerCount := maxWorkers
	if len(projectFiles) < workerCount {
		workerCount = len(projectFiles)
	}

	var wg sync.WaitGroup
	wg.Add(workerCount)
	for range workerCount {
		go func() {
			defer wg.Done()
			for idx := range jobs {
				filePath := projectFiles[idx].Path
				project, err := svc.parseProjectFile(ctx, filePath)
				results[idx] = result{project: project, err: err, path: filePath}
			}
		}()
	}
	for i := range projectFiles {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	// Collect successful results (preserving order)
	projects = make([]domain.Project, 0, len(projectFiles))
	for _, r := range results {
		if r.err != nil {
			svc.logger.Error().
				Err(r.err).
				Str("file", r.path).
				Msg("Failed to parse project file, skipping")
			if errors.Is(r.err, context.Canceled) || errors.Is(r.err, context.DeadlineExceeded) {
				interrupted = true
			}
			continue
		}
		projects = append(projects, *r.project)
	}

	return projects, interrupted
}

// parseProjectFile fetches and parses a single project YAML file.
func (svc *ProjectService) parseProjectFile(ctx context.Context, filePath string) (*domain.Project, error) {
	// Extract project information from filename
	projectInfo, err := util.ExtractProjectInfo(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract project info: %w", err)
	}

	// Fetch file content from GitHub
	contentStr, _, err := svc.github.GetFile(ctx, svc.repoOwner, svc.repoName, filePath, svc.baseBranch)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch file content: %w", err)
	}
	content := []byte(contentStr)

	// Validate against schema
	if err := svc.validator.ValidateYAML(content); err != nil {
		return nil, fmt.Errorf("schema validation failed: %w", err)
	}

	// Parse YAML into dynamic map - schema validation already passed
	var data map[string]interface{}
	if err := yaml.Unmarshal(content, &data); err != nil {
		return nil, fmt.Errorf("failed to unmarshal YAML: %w", err)
	}

	// Create project with metadata and dynamic data
	project := &domain.Project{
		ID:       projectInfo.ID,
		Name:     projectInfo.Name,
		Group:    projectInfo.Group,
		FilePath: filePath,
		Data:     data, // Pure dynamic - adapts to any schema
	}

	return project, nil
}

// ListAll returns all cached projects after ensuring cache freshness.
func (svc *ProjectService) ListAll(ctx context.Context) ([]domain.Project, error) {
	if err := svc.ensureFresh(ctx); err != nil {
		return nil, fmt.Errorf("failed to refresh cache: %w", err)
	}
	return svc.repo.GetAll(), nil
}

// ListByGroup returns all projects belonging to a specific group after ensuring cache freshness.
func (svc *ProjectService) ListByGroup(ctx context.Context, group string) ([]domain.Project, error) {
	if err := svc.ensureFresh(ctx); err != nil {
		return nil, fmt.Errorf("failed to refresh cache: %w", err)
	}
	return svc.repo.GetByGroup(group), nil
}

// GetByID returns a specific project by ID after ensuring cache freshness.
func (svc *ProjectService) GetByID(ctx context.Context, id string) (*domain.Project, error) {
	if err := svc.ensureFresh(ctx); err != nil {
		return nil, fmt.Errorf("failed to refresh cache: %w", err)
	}
	project, exists := svc.repo.GetByID(id)
	if !exists {
		return nil, fmt.Errorf("project %s: %w", id, domainTypes.ErrNotFound)
	}
	return project, nil
}

// GetConfig returns the raw configuration file content for a project.
func (svc *ProjectService) GetConfig(ctx context.Context, input GetProjectConfigInput) (filePath, content string, err error) {
	// Ensure cache is fresh to get the correct file path
	if refreshErr := svc.ensureFresh(ctx); refreshErr != nil {
		return "", "", fmt.Errorf("failed to refresh cache: %w", refreshErr)
	}

	// Get project to retrieve file path
	project, exists := svc.repo.GetByID(input.ID)
	if !exists {
		return "", "", fmt.Errorf("project %s: %w", input.ID, domainTypes.ErrNotFound)
	}

	// Resolve read branch (PR branch or default)
	readBranch, err := prutil.ResolveReadBranch(ctx, svc.github, svc.repoOwner, svc.repoName, input.PRNumber)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve read branch: %w", err)
	}

	// Use resolved branch or fall back to baseBranch
	branch := svc.baseBranch
	if readBranch != "" {
		branch = readBranch
	}

	// Fetch file content from GitHub
	content, _, err = svc.github.GetFile(ctx, svc.repoOwner, svc.repoName, project.FilePath, branch)
	if err != nil {
		return "", "", fmt.Errorf("failed to fetch file content: %w", err)
	}

	return project.FilePath, content, nil
}

// UpdateConfig creates a pull request to update a project configuration file.
func (svc *ProjectService) UpdateConfig(ctx context.Context, input UpdateProjectConfigInput) (prNumber int, prURL string, err error) {
	// Validate PR flags
	if flagsErr := prutil.ValidatePRFlags(input.PRNumber, input.Draft); flagsErr != nil {
		return 0, "", flagsErr
	}

	// Verify project exists
	if refreshErr := svc.ensureFresh(ctx); refreshErr != nil {
		return 0, "", fmt.Errorf("failed to refresh cache: %w", refreshErr)
	}

	project, exists := svc.repo.GetByID(input.ID)
	if !exists {
		return 0, "", fmt.Errorf("project %s: %w", input.ID, domainTypes.ErrNotFound)
	}

	// Validate that the file path matches the project
	if input.FilePath != project.FilePath {
		return 0, "", fmt.Errorf("file path mismatch: expected %s, got %s", project.FilePath, input.FilePath)
	}

	// Validate content against schema
	if yamlErr := svc.validator.ValidateYAML([]byte(input.Content)); yamlErr != nil {
		return 0, "", fmt.Errorf("schema validation failed: %w", yamlErr)
	}

	// Resolve branch (existing PR or new branch)
	newBranchName := ""
	if input.PRNumber == 0 {
		newBranchName = svc.buildBranchName(input.ID)
	}
	branch, baseBranch, cleanup, err := prutil.ResolveBranch(
		ctx, svc.github,
		svc.repoOwner, svc.repoName,
		input.PRNumber, newBranchName,
	)
	if err != nil {
		return 0, "", err
	}

	// Get current file SHA to update it
	_, sha, err := svc.github.GetFile(ctx, svc.repoOwner, svc.repoName, input.FilePath, branch)
	if err != nil {
		cleanup()
		return 0, "", fmt.Errorf("failed to get file %s: %w", input.FilePath, err)
	}

	// Update the file with new content
	projectShortName := util.ArgoCD.ExtractProject(input.ID)
	commitMsg := commit.Message("chore", projectShortName, "update configuration")
	if updateErr := svc.github.UpdateFile(ctx, svc.repoOwner, svc.repoName, input.FilePath, input.Content, sha, commitMsg, branch); updateErr != nil {
		cleanup()
		return 0, "", fmt.Errorf("failed to update file %s: %w", input.FilePath, updateErr)
	}

	// Finalize: create new PR or append to existing
	labels := svc.buildLabels(input.ID)
	summaryLine := fmt.Sprintf("Update project `%s` configuration", input.ID)
	prNumber, prURL, err = prutil.Finalize(
		ctx, svc.github,
		svc.repoOwner, svc.repoName,
		input.PRNumber, input.Draft,
		input.Title, summaryLine, branch, baseBranch,
		labels, false,
	)
	if err != nil {
		cleanup()
		return 0, "", fmt.Errorf("failed to finalize pull request: %w", err)
	}

	svc.logger.Info().
		Str("project_id", input.ID).
		Int("pr_number", prNumber).
		Str("pr_url", prURL).
		Msg("Created/updated pull request for project update")

	return prNumber, prURL, nil
}

// GetSchema returns the raw JSON schema content
// It ensures the cache is fresh so the schema is up-to-date with the repository.
func (svc *ProjectService) GetSchema(ctx context.Context) ([]byte, error) {
	// Ensure cache is fresh - this will also refresh the schema if needed
	if err := svc.ensureFresh(ctx); err != nil {
		// Even if cache refresh fails, return the current schema if we have one
		if svc.schemaContent != nil {
			svc.logger.Warn().
				Err(err).
				Msg("Cache refresh failed, returning cached schema")
			return svc.schemaContent, nil
		}
		return nil, fmt.Errorf("failed to refresh cache and no cached schema available: %w", err)
	}
	return svc.schemaContent, nil
}

// buildBranchName creates a branch name in the format: platform/{project-id}/{random-id}.
func (svc *ProjectService) buildBranchName(projectID string) string {
	randomID := util.GenerateRandomID()
	return fmt.Sprintf("platform/%s/%s", projectID, randomID)
}

// buildLabels creates the standard labels for project PRs.
func (svc *ProjectService) buildLabels(projectID string) []string {
	return []string{
		apiCreatedLabel,
		"type:infrastructure",
		"project:" + projectID,
	}
}

// ListProjectPullRequests lists open PRs for a specific project by querying GitHub with label filters.
func (svc *ProjectService) ListProjectPullRequests(ctx context.Context, input ListProjectPullRequestsInput) (*ListProjectPullRequestsOutput, error) {
	// Build labels for filtering (same labels used when creating PRs)
	labels := svc.buildLabels(input.ProjectID)

	// Query GitHub for open PRs with these labels
	prs, err := svc.github.ListPullRequestsByLabels(ctx, svc.repoOwner, svc.repoName, "open", labels)
	if err != nil {
		return nil, fmt.Errorf("failed to list pull requests: %w", err)
	}

	// Map to slim output model
	result := make([]PullRequestRef, 0, len(prs))
	for _, pr := range prs {
		result = append(result, PullRequestRef{
			Number: pr.GetNumber(),
			Title:  pr.GetTitle(),
			URL:    pr.GetHTMLURL(),
		})
	}

	svc.logger.Info().
		Str("owner", svc.repoOwner).
		Str("repo", svc.repoName).
		Str("project_id", input.ProjectID).
		Int("count", len(result)).
		Msg("Listed project pull requests")

	return &ListProjectPullRequestsOutput{
		PullRequests: result,
		Total:        len(result),
	}, nil
}

// AddCacheListener registers a function to be called when the cache refreshes.
func (svc *ProjectService) AddCacheListener(fn CacheListener) {
	svc.listeners = append(svc.listeners, fn)
}

// GetHeadSHA returns the current cached HEAD SHA.
func (svc *ProjectService) GetHeadSHA() string {
	return svc.repo.GetHeadSHA()
}
