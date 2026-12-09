package service

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"gopkg.in/yaml.v3"
)

// Bounds on outbound Helm repository calls, and how long an index stays cached.
const (
	helmRequestTimeout = 30 * time.Second
	helmIndexCacheTTL  = 5 * time.Minute
)

// Read bounds on remote chart content: an index or schema larger than this is not something
// we want to pull into memory on a request path.
const (
	maxChartIndexBytes  = 10 * 1024 * 1024
	maxChartSchemaBytes = 5 * 1024 * 1024
)

// HelmChartServiceInterface defines operations for fetching Helm chart metadata.
type HelmChartServiceInterface interface {
	// GetValuesSchema fetches the values.schema.json for a chart from a Helm repository.
	// If version is empty, uses the latest version.
	// Returns the raw JSON schema bytes, or error if the chart/schema is not found.
	GetValuesSchema(ctx context.Context, repoURL, chartName, version string) ([]byte, error)

	// GetDefaultValues fetches the default values.yaml for a chart from a Helm repository.
	// Only works with HTTPS repos (not OCI). Returns nil, nil if values.yaml is not found.
	GetDefaultValues(ctx context.Context, repoURL, chartName, version string) ([]byte, error)
}

// HelmChartService fetches Helm chart schemas from remote repositories.
type HelmChartService struct {
	httpClient   *http.Client
	allowedRepos []string
	logger       zerolog.Logger

	// Cache for index.yaml per repo
	indexMu    sync.RWMutex
	indexCache map[string]*cachedIndex

	// Cache for extracted schema bytes
	schemaMu    sync.RWMutex
	schemaCache map[string]*cachedSchema

	indexTTL  time.Duration
	schemaTTL time.Duration
}

type cachedIndex struct {
	data      *helmRepoIndex
	fetchedAt time.Time
}

type cachedSchema struct {
	data      []byte
	fetchedAt time.Time
}

// helmRepoIndex represents the relevant parts of a Helm repo index.yaml.
type helmRepoIndex struct {
	Entries map[string][]helmChartEntry `yaml:"entries"`
}

type helmChartEntry struct {
	Version string   `yaml:"version"`
	URLs    []string `yaml:"urls"`
}

// NewHelmChartService creates a new HelmChartService.
// allowedRepos is a list of allowed Helm repo host prefixes (e.g., "justadvancetechnology.github.io").
// If empty, all HTTPS repos are allowed.
func NewHelmChartService(allowedRepos []string) HelmChartServiceInterface {
	return &HelmChartService{
		httpClient: &http.Client{
			Timeout: helmRequestTimeout,
		},
		allowedRepos: allowedRepos,
		logger:       log.With().Str("service", "helm_chart").Logger(),
		indexCache:   make(map[string]*cachedIndex),
		schemaCache:  make(map[string]*cachedSchema),
		indexTTL:     helmIndexCacheTTL,
		schemaTTL:    1 * time.Hour,
	}
}

// GetValuesSchema fetches values.schema.json from a Helm chart package.
func (svc *HelmChartService) GetValuesSchema(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
	// Validate repo URL
	if err := svc.validateRepoURL(repoURL); err != nil {
		return nil, err
	}

	// Normalize repo URL (strip trailing slash)
	repoURL = strings.TrimRight(repoURL, "/")

	// Check schema cache first (if version is specified)
	if version != "" {
		cacheKey := fmt.Sprintf("%s/%s@%s", repoURL, chartName, version)
		if cached := svc.getCachedSchema(cacheKey); cached != nil {
			svc.logger.Debug().Str("cache_key", cacheKey).Msg("Schema cache hit")
			return cached, nil
		}
	}

	// Fetch and parse index.yaml
	index, err := svc.getIndex(ctx, repoURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch repository index: %w", err)
	}

	// Find chart entry
	entries, ok := index.Entries[chartName]
	if !ok || len(entries) == 0 {
		return nil, &HelmChartError{
			Code:    http.StatusNotFound,
			Message: fmt.Sprintf("chart %q not found in repository %s", chartName, repoURL),
		}
	}

	// Find matching version
	entry, resolvedVersion, err := svc.findEntry(entries, version, chartName, repoURL)
	if err != nil {
		return nil, err
	}

	// Check cache with resolved version
	cacheKey := fmt.Sprintf("%s/%s@%s", repoURL, chartName, resolvedVersion)
	if cached := svc.getCachedSchema(cacheKey); cached != nil {
		svc.logger.Debug().Str("cache_key", cacheKey).Msg("Schema cache hit (after version resolve)")
		return cached, nil
	}

	// Download chart package and extract schema
	schema, err := svc.downloadAndExtractSchema(ctx, repoURL, entry, chartName)
	if err != nil {
		return nil, err
	}

	// Cache the result
	svc.putCachedSchema(cacheKey, schema)

	svc.logger.Info().
		Str("repo", repoURL).
		Str("chart", chartName).
		Str("version", resolvedVersion).
		Int("schema_bytes", len(schema)).
		Msg("Fetched chart schema")

	return schema, nil
}

func (svc *HelmChartService) validateRepoURL(repoURL string) error {
	if !strings.HasPrefix(repoURL, "https://") {
		return &HelmChartError{
			Code:    http.StatusBadRequest,
			Message: "repository URL must use HTTPS",
		}
	}

	if len(svc.allowedRepos) == 0 {
		return nil
	}

	parsedRepo, parseErr := url.Parse(repoURL)
	if parseErr != nil {
		return &HelmChartError{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf("invalid repository URL %q: %v", repoURL, parseErr),
		}
	}

	for _, allowed := range svc.allowedRepos {
		parsedAllowed, err := url.Parse(allowed)
		if err != nil {
			continue
		}
		if parsedRepo.Host == parsedAllowed.Host {
			return nil
		}
	}

	return &HelmChartError{
		Code:    http.StatusForbidden,
		Message: fmt.Sprintf("repository %s is not in the allowed list", repoURL),
	}
}

func (svc *HelmChartService) getIndex(ctx context.Context, repoURL string) (*helmRepoIndex, error) {
	// Check cache
	svc.indexMu.RLock()
	cached, ok := svc.indexCache[repoURL]
	svc.indexMu.RUnlock()
	if ok && time.Since(cached.fetchedAt) < svc.indexTTL {
		return cached.data, nil
	}

	// Fetch index.yaml
	indexURL := repoURL + "/index.yaml"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, indexURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request for %s: %w", indexURL, err)
	}

	resp, err := svc.httpClient.Do(req)
	if err != nil {
		return nil, &HelmChartError{
			Code:    http.StatusBadGateway,
			Message: fmt.Sprintf("failed to fetch index from %s: %s", indexURL, err),
		}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, &HelmChartError{
			Code:    http.StatusBadGateway,
			Message: fmt.Sprintf("unexpected status %d fetching %s", resp.StatusCode, indexURL),
		}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxChartIndexBytes)) // 10MB limit
	if err != nil {
		return nil, fmt.Errorf("failed to read index from %s: %w", indexURL, err)
	}

	var index helmRepoIndex
	if err := yaml.Unmarshal(body, &index); err != nil {
		return nil, fmt.Errorf("failed to parse index from %s: %w", indexURL, err)
	}

	// Cache
	svc.indexMu.Lock()
	svc.indexCache[repoURL] = &cachedIndex{data: &index, fetchedAt: time.Now()}
	svc.indexMu.Unlock()

	return &index, nil
}

func (svc *HelmChartService) findEntry(entries []helmChartEntry, version, chartName, repoURL string) (*helmChartEntry, string, error) {
	if version == "" {
		// Sort by version descending (simple string sort works for semver with same-length components)
		// For robust sorting we'd need a semver library, but the first entry in index.yaml is typically latest
		if len(entries) > 0 && entries[0].Version != "" {
			return &entries[0], entries[0].Version, nil
		}
		// Fallback: sort
		sorted := make([]helmChartEntry, len(entries))
		copy(sorted, entries)
		sort.Slice(sorted, func(i, j int) bool {
			return sorted[i].Version > sorted[j].Version
		})
		return &sorted[0], sorted[0].Version, nil
	}

	for i := range entries {
		if entries[i].Version == version {
			return &entries[i], version, nil
		}
	}

	return nil, "", &HelmChartError{
		Code:    http.StatusNotFound,
		Message: fmt.Sprintf("version %q of chart %q not found in repository %s", version, chartName, repoURL),
	}
}

func (svc *HelmChartService) downloadAndExtractSchema(ctx context.Context, repoURL string, entry *helmChartEntry, chartName string) ([]byte, error) {
	if len(entry.URLs) == 0 {
		return nil, &HelmChartError{
			Code:    http.StatusNotFound,
			Message: fmt.Sprintf("no download URL for chart %q", chartName),
		}
	}

	// Resolve the download URL (may be relative to repo URL)
	downloadURL := entry.URLs[0]
	if !strings.HasPrefix(downloadURL, "http://") && !strings.HasPrefix(downloadURL, "https://") {
		downloadURL = repoURL + "/" + downloadURL
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request for %s: %w", downloadURL, err)
	}

	resp, err := svc.httpClient.Do(req)
	if err != nil {
		return nil, &HelmChartError{
			Code:    http.StatusBadGateway,
			Message: fmt.Sprintf("failed to download chart from %s: %s", downloadURL, err),
		}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, &HelmChartError{
			Code:    http.StatusBadGateway,
			Message: fmt.Sprintf("unexpected status %d downloading chart from %s", resp.StatusCode, downloadURL),
		}
	}

	// Decompress gzip
	gzReader, err := gzip.NewReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to decompress chart package: %w", err)
	}
	defer func() { _ = gzReader.Close() }()

	// Read tar entries looking for values.schema.json
	tarReader := tar.NewReader(gzReader)
	targetPath := chartName + "/values.schema.json"

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read chart package: %w", err)
		}

		if header.Name == targetPath {
			schema, err := io.ReadAll(io.LimitReader(tarReader, maxChartSchemaBytes)) // 5MB limit
			if err != nil {
				return nil, fmt.Errorf("failed to read schema from chart package: %w", err)
			}
			return schema, nil
		}
	}

	return nil, &HelmChartError{
		Code:    http.StatusNotFound,
		Message: fmt.Sprintf("chart %q does not contain values.schema.json", chartName),
	}
}

// GetDefaultValues fetches the default values.yaml for a chart from a Helm repository.
// Only works with HTTPS repos. Returns nil, nil if values.yaml not found in the chart.
func (svc *HelmChartService) GetDefaultValues(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
	if err := svc.validateRepoURL(repoURL); err != nil {
		return nil, err
	}
	repoURL = strings.TrimRight(repoURL, "/")

	// Check cache
	cacheKey := fmt.Sprintf("%s/%s@%s/values", repoURL, chartName, version)
	if cached := svc.getCachedSchema(cacheKey); cached != nil {
		return cached, nil
	}

	index, err := svc.getIndex(ctx, repoURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch repository index: %w", err)
	}

	entries, ok := index.Entries[chartName]
	if !ok || len(entries) == 0 {
		return nil, &HelmChartError{
			Code:    http.StatusNotFound,
			Message: fmt.Sprintf("chart %q not found in repository %s", chartName, repoURL),
		}
	}

	entry, resolvedVersion, err := svc.findEntry(entries, version, chartName, repoURL)
	if err != nil {
		return nil, err
	}

	// Update cache key with resolved version
	cacheKey = fmt.Sprintf("%s/%s@%s/values", repoURL, chartName, resolvedVersion)
	if cached := svc.getCachedSchema(cacheKey); cached != nil {
		return cached, nil
	}

	values, err := svc.downloadAndExtractFile(ctx, repoURL, entry, chartName, valuesFileName)
	if err != nil {
		return nil, err
	}

	svc.putCachedSchema(cacheKey, values)
	return values, nil
}

// downloadAndExtractFile downloads a chart tarball and extracts a specific file.
func (svc *HelmChartService) downloadAndExtractFile(ctx context.Context, repoURL string, entry *helmChartEntry, chartName, targetFile string) ([]byte, error) {
	if len(entry.URLs) == 0 {
		return nil, &HelmChartError{
			Code:    http.StatusNotFound,
			Message: fmt.Sprintf("no download URL for chart %q", chartName),
		}
	}

	downloadURL := entry.URLs[0]
	if !strings.HasPrefix(downloadURL, "http://") && !strings.HasPrefix(downloadURL, "https://") {
		downloadURL = repoURL + "/" + downloadURL
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request for %s: %w", downloadURL, err)
	}

	resp, err := svc.httpClient.Do(req)
	if err != nil {
		return nil, &HelmChartError{
			Code:    http.StatusBadGateway,
			Message: fmt.Sprintf("failed to download chart from %s: %s", downloadURL, err),
		}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, &HelmChartError{
			Code:    http.StatusBadGateway,
			Message: fmt.Sprintf("unexpected status %d downloading chart from %s", resp.StatusCode, downloadURL),
		}
	}

	gzReader, err := gzip.NewReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to decompress chart package: %w", err)
	}
	defer func() { _ = gzReader.Close() }()

	tarReader := tar.NewReader(gzReader)
	targetPath := chartName + "/" + targetFile

	for {
		header, tarErr := tarReader.Next()
		if tarErr == io.EOF {
			break
		}
		if tarErr != nil {
			return nil, fmt.Errorf("failed to read chart package: %w", tarErr)
		}

		if header.Name == targetPath {
			data, readErr := io.ReadAll(io.LimitReader(tarReader, maxChartSchemaBytes))
			if readErr != nil {
				return nil, fmt.Errorf("failed to read %s from chart package: %w", targetFile, readErr)
			}
			return data, nil
		}
	}

	return nil, nil // file not found in chart — not an error for values.yaml
}

func (svc *HelmChartService) getCachedSchema(key string) []byte {
	svc.schemaMu.RLock()
	defer svc.schemaMu.RUnlock()
	cached, ok := svc.schemaCache[key]
	if !ok || time.Since(cached.fetchedAt) >= svc.schemaTTL {
		return nil
	}
	return cached.data
}

func (svc *HelmChartService) putCachedSchema(key string, data []byte) {
	svc.schemaMu.Lock()
	defer svc.schemaMu.Unlock()
	svc.schemaCache[key] = &cachedSchema{data: data, fetchedAt: time.Now()}
}

// HelmChartError represents an error with an associated HTTP status code.
type HelmChartError struct {
	Code    int
	Message string
}

func (e *HelmChartError) Error() string {
	return e.Message
}
