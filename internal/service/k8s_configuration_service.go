package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/singleflight"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/repository"
	domainTypes "github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// Bound on the detached stale-while-revalidate refresh.
const backgroundRefreshTimeout = 30 * time.Second

// GitOps tree layout: provider/clusters/<cluster>/<project>/<app>/... A path shorter than
// this is not an app directory.
const (
	appDirSegments  = 5
	appFileSegments = 6
)

// K8sConfigurationServiceInterface defines the operations exposed by K8sConfigurationService for handlers.
type K8sConfigurationServiceInterface interface {
	// Query methods - all methods check cache freshness on-demand
	ListAll(ctx context.Context) ([]domain.K8sConfiguration, error)
	// ListAllStale returns cached data immediately (even if stale) and triggers
	// an async background refresh. On cold start (empty cache), blocks like ListAll.
	ListAllStale(ctx context.Context) ([]domain.K8sConfiguration, error)
	ListByGroup(ctx context.Context, group string) ([]domain.K8sConfiguration, error)
	GetByID(ctx context.Context, id string) (*domain.K8sConfiguration, error)
	GetByName(ctx context.Context, name string) (*domain.K8sConfiguration, error) // Deprecated: Use GetByID for unique identification
	GetApp(ctx context.Context, configurationID, appName string) (*domain.K8sApp, error)
}

// K8sConfigurationService manages the in-memory cache of K8s configurations from the GitOps repository.
// It uses on-demand cache validation, checking remote HEAD SHA on each request.
type K8sConfigurationService struct {
	github       GitHubServiceInterface
	repo         *repository.K8sConfigurationRepository
	repoOwner    string
	repoName     string
	baseBranch   string
	logger       zerolog.Logger
	refreshGroup singleflight.Group
}

// NewK8sConfigurationService creates a new K8s configuration service.
func NewK8sConfigurationService(gh GitHubServiceInterface, repo *repository.K8sConfigurationRepository, repoOwner, repoName, baseBranch string) K8sConfigurationServiceInterface {
	if baseBranch == "" {
		baseBranch = "main"
	}
	return &K8sConfigurationService{
		github:     gh,
		repo:       repo,
		repoOwner:  repoOwner,
		repoName:   repoName,
		baseBranch: baseBranch,
		logger:     log.With().Str("service", "k8s_configuration").Logger(),
	}
}

// ensureFresh validates cache freshness and refreshes if needed.
// Flow:
// 1. If cache is empty, fetch immediately
// 2. Get remote HEAD SHA and compare with cached SHA
// 3. If equal, cache is fresh - return nil
// 4. If different, refresh cache.
func (svc *K8sConfigurationService) ensureFresh(ctx context.Context) error {
	// 1. If cache is empty, fetch immediately
	if svc.repo.IsEmpty() {
		svc.logger.Info().Msg("Cache empty, fetching from remote")
		return svc.refresh(ctx)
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

	return svc.refresh(ctx)
}

// refresh scans the repository and updates the cache.
func (svc *K8sConfigurationService) refresh(ctx context.Context) error {
	svc.logger.Info().
		Str("owner", svc.repoOwner).
		Str("repo", svc.repoName).
		Str("branch", svc.baseBranch).
		Msg("Scanning repository for K8s configurations")

	startTime := time.Now()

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
	configurations := svc.parseTreeIntoConfigurations(entries)

	// Update repository with configurations and the actual commit SHA
	svc.repo.SetAll(configurations)
	svc.repo.SetHeadSHA(headSHA)

	svc.logger.Info().
		Int("configurations", len(configurations)).
		Str("head_sha", headSHA).
		Dur("total_duration_ms", time.Since(startTime)).
		Msg("K8s configurations refreshed successfully")

	return nil
}

// parseTreeIntoConfigurations parses Git tree entries into domain models
// Expected structure: <provider>/clusters/<cluster>/<group>-<configuration>/<app>/...
// Example: aws/clusters/apps-dev-1/ja-testing/echo/values.yaml
// App definition files: aws/clusters/apps-dev-1/ja-testing/app-echo.yaml
// Note: Only files inside app directories are processed for app discovery.
// App definition files (app-*.yaml) in the configuration directory are tracked separately.
func (svc *K8sConfigurationService) parseTreeIntoConfigurations(entries []github.TreeEntry) []domain.K8sConfiguration {
	// Map to collect unique configurations and their apps
	configurationMap := make(map[string]*domain.K8sConfiguration)

	// Track unique apps per configuration (to avoid duplicates from multiple files)
	type appKey struct {
		configurationName string
		appName           string
		cluster           string
		provider          string
	}
	seenApps := make(map[appKey]bool)

	// Track app definition file paths: key is "provider/cluster/configurationDir/appName"
	appFilePaths := make(map[string]string)

	// First pass: collect app definition files (app-*.yaml in configuration directories)
	for _, entry := range entries {
		if entry.Type != treeEntryBlob {
			continue
		}

		parts := strings.Split(entry.Path, "/")
		// App definition files are at configuration level: provider/clusters/cluster/configuration/app-name.yaml (5 parts)
		if len(parts) != appDirSegments {
			continue
		}

		if parts[1] != "clusters" {
			continue
		}

		fileName := parts[4]
		// Check if this is an app definition file (app-*.yaml)
		if strings.HasPrefix(fileName, "app-") && strings.HasSuffix(fileName, ".yaml") {
			// Extract app name from "app-{name}.yaml"
			appName := strings.TrimPrefix(fileName, "app-")
			appName = strings.TrimSuffix(appName, ".yaml")

			provider := parts[0]
			cluster := parts[2]
			configurationDir := parts[3]

			// Store the full path keyed by provider/cluster/configurationDir/appName
			key := fmt.Sprintf("%s/%s/%s/%s", provider, cluster, configurationDir, appName)
			appFilePaths[key] = entry.Path
		}
	}

	// Second pass: collect apps from app directories
	for _, entry := range entries {
		// Only process files (blobs), not directories (trees)
		if entry.Type != treeEntryBlob {
			continue
		}

		// Parse path: <provider>/clusters/<cluster>/<group>-<configuration>/<app>/...
		parts := strings.Split(entry.Path, "/")
		if len(parts) < appFileSegments {
			// Files must be inside app directories (at least 6 segments: provider/clusters/cluster/configuration/app/file)
			// This ensures we skip files directly in the configuration directory
			continue
		}

		// Validate structure: parts[1] should be "clusters"
		if parts[1] != "clusters" {
			continue
		}

		provider := parts[0]         // e.g., "aws"
		cluster := parts[2]          // e.g., "apps-dev-1"
		configurationDir := parts[3] // e.g., "alpha-lima" or "ja-platform"
		appName := parts[4]          // e.g., "echo"

		// Parse configuration directory to extract group and configuration name
		// Format: <group>-<configuration> where group is the first part before the first dash
		group := util.ArgoCD.ExtractGroup(configurationDir)
		configurationName := util.ArgoCD.TrimGroupPrefix(configurationDir, group)

		// Generate configuration ID: group-name (same as directory name)
		configurationID := fmt.Sprintf("%s-%s", group, configurationName)

		// Get or create configuration
		configuration, exists := configurationMap[configurationID]
		if !exists {
			configuration = &domain.K8sConfiguration{
				ID:    configurationID,
				Name:  configurationName,
				Group: group,
				Apps:  make([]domain.K8sApp, 0),
			}
			configurationMap[configurationID] = configuration
		}

		// Add app if not already seen (same app can have multiple files)
		key := appKey{
			configurationName: configurationName,
			appName:           appName,
			cluster:           cluster,
			provider:          provider,
		}
		if !seenApps[key] {
			// Look up the app definition file path
			appFileKey := fmt.Sprintf("%s/%s/%s/%s", provider, cluster, configurationDir, appName)
			appFilePath := appFilePaths[appFileKey]

			configuration.Apps = append(configuration.Apps, domain.K8sApp{
				Name:        appName,
				Cluster:     cluster,
				Provider:    provider,
				AppFilePath: appFilePath,
			})
			seenApps[key] = true
		}
	}

	// Convert map to slice
	configurations := make([]domain.K8sConfiguration, 0, len(configurationMap))
	for _, configuration := range configurationMap {
		configurations = append(configurations, *configuration)
	}

	return configurations
}

// ListAll returns all cached K8s configurations after ensuring cache freshness.
func (svc *K8sConfigurationService) ListAll(ctx context.Context) ([]domain.K8sConfiguration, error) {
	if err := svc.ensureFresh(ctx); err != nil {
		return nil, fmt.Errorf("failed to refresh cache: %w", err)
	}
	return svc.repo.GetAll(), nil
}

// ListAllStale returns cached data immediately without blocking on freshness checks.
// If the cache is empty (cold start), it falls back to the blocking ListAll.
// Otherwise, it returns the current cache contents and triggers a singleflight-guarded
// background refresh so the next request gets fresh data.
func (svc *K8sConfigurationService) ListAllStale(ctx context.Context) ([]domain.K8sConfiguration, error) {
	// Cold start: no cached data to return, must block
	if svc.repo.IsEmpty() {
		svc.logger.Info().Msg("ListAllStale: cache empty, falling back to blocking ListAll")
		return svc.ListAll(ctx)
	}

	// Return cached data immediately
	configs := svc.repo.GetAll()

	// Trigger async refresh (deduplicated via singleflight)
	go func() { //nolint:contextcheck // detached stale-while-revalidate refresh with its own 30s bound
		_, _, _ = svc.refreshGroup.Do("refresh", func() (interface{}, error) {
			// Detached on purpose: this is a stale-while-revalidate refresh that outlives
			// the request that triggered it, with its own bound.
			refreshCtx, cancel := context.WithTimeout(context.Background(), backgroundRefreshTimeout) //nolint:contextcheck // detached background refresh, see comment above
			defer cancel()
			err := svc.ensureFresh(refreshCtx)
			if err != nil {
				svc.logger.Warn().Err(err).Msg("Background refresh failed")
			}
			return nil, err
		})
	}()

	return configs, nil
}

// ListByGroup returns all K8s configurations belonging to a specific group after ensuring cache freshness.
func (svc *K8sConfigurationService) ListByGroup(ctx context.Context, group string) ([]domain.K8sConfiguration, error) {
	if err := svc.ensureFresh(ctx); err != nil {
		return nil, fmt.Errorf("failed to refresh cache: %w", err)
	}
	return svc.repo.GetByGroup(group), nil
}

// GetByID returns a specific K8s configuration by ID (format: "group-name") after ensuring cache freshness.
func (svc *K8sConfigurationService) GetByID(ctx context.Context, id string) (*domain.K8sConfiguration, error) {
	if err := svc.ensureFresh(ctx); err != nil {
		return nil, fmt.Errorf("failed to refresh cache: %w", err)
	}
	configuration, exists := svc.repo.GetByID(id)
	if !exists {
		return nil, fmt.Errorf("K8s configuration %s: %w", id, domainTypes.ErrNotFound)
	}
	return configuration, nil
}

// GetByName returns a specific K8s configuration by name (searches all groups, returns first match).
//
// Deprecated: Use GetByID for unique identification. This method may return the wrong configuration
// if multiple groups have configurations with the same name.
func (svc *K8sConfigurationService) GetByName(ctx context.Context, name string) (*domain.K8sConfiguration, error) {
	if err := svc.ensureFresh(ctx); err != nil {
		return nil, fmt.Errorf("failed to refresh cache: %w", err)
	}
	configuration, exists := svc.repo.GetByName(name)
	if !exists {
		return nil, fmt.Errorf("K8s configuration %s: %w", name, domainTypes.ErrNotFound)
	}
	return configuration, nil
}

// GetApp returns a specific app from a K8s configuration by configuration ID after ensuring cache freshness.
func (svc *K8sConfigurationService) GetApp(ctx context.Context, configurationID, appName string) (*domain.K8sApp, error) {
	configuration, err := svc.GetByID(ctx, configurationID)
	if err != nil {
		return nil, err
	}

	for _, app := range configuration.Apps {
		if app.Name == appName {
			return &app, nil
		}
	}

	return nil, fmt.Errorf("app %s in K8s configuration %s: %w", appName, configurationID, domainTypes.ErrNotFound)
}
