package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/justadvancetechnology/ja-platform-api/internal/auth"
)

// The CLI blocks on this fetch before it can build its commands.
const schemaFetchTimeout = 5 * time.Second

// Cache directory is owner-only: it holds the schema the CLI trusts to build its commands.
const cacheDirPerm = 0o700

// FetchRemoteSchemas fetches the schema envelope from the API.
func FetchRemoteSchemas(apiBase string) (*SchemaEnvelope, error) {
	client := &http.Client{Timeout: schemaFetchTimeout}
	req, err := http.NewRequest(http.MethodGet, apiBase+"/api/v1/infra/schemas/all", http.NoBody) //nolint:noctx // CLI startup fetch, own 5s client timeout, no caller context yet
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}

	// Attach stored auth tokens if available
	if tokens, tokenErr := auth.LoadTokenConfig(); tokenErr == nil && tokens.AccessToken != "" {
		req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
		if tokens.IDToken != "" {
			req.Header.Set("X-Id-Token", tokens.IDToken)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching schemas: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("schema endpoint returned HTTP %d", resp.StatusCode)
	}

	var envelope SchemaEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, fmt.Errorf("parsing schema envelope: %w", err)
	}
	return &envelope, nil
}

// SchemaCachePath returns the path to the cached schemas file.
func SchemaCachePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "jas", "schemas.json")
}

// LoadCachedSchemas reads the schema envelope from the local cache file.
func LoadCachedSchemas() (*SchemaEnvelope, error) {
	path := SchemaCachePath()
	if path == "" {
		return nil, errors.New("cannot determine home directory")
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: path is the CLI's own cache file under the user config dir, not caller input
	if err != nil {
		return nil, err
	}
	var envelope SchemaEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	return &envelope, nil
}

// SaveSchemasToCache atomically writes the schema envelope to the local cache file.
// Uses write-to-temp-then-rename to prevent corruption if the process is killed mid-write
// (e.g., os.Exit from CheckSchemaVersion while BackgroundRefreshCache is writing).
func SaveSchemasToCache(envelope *SchemaEnvelope) error {
	path := SchemaCachePath()
	if path == "" {
		return errors.New("cannot determine home directory")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, cacheDirPerm); err != nil {
		return err
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".schemas-*.tmp")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("writing temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("closing temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("renaming temp file: %w", err)
	}
	return nil
}

// BackgroundRefreshCache fetches schemas from the API and writes them to the cache.
// Intended to be called as a goroutine — errors are silently ignored.
func BackgroundRefreshCache(scheme, hostname string) {
	apiBase := ResolveScheme(scheme, hostname) + "://" + hostname
	if result, err := FetchRemoteSchemas(apiBase); err == nil {
		_ = SaveSchemasToCache(result)
	}
}

// LoadSchemas returns the schema envelope using a stale-while-revalidate strategy:
//  1. Cache hit with valid envelope → return immediately, refresh in background for next run
//  2. Cache miss or invalid → return nil (caller shows "run jas login" message)
//
// The CLI never blocks on API calls during startup.
// Cache is populated synchronously on first login (via RefreshSchemasOnLogin).
func LoadSchemas(hostname, scheme string) *SchemaEnvelope {
	// Resolve hostname for background refresh
	h := hostname
	if envHost := os.Getenv("JAS_HOSTNAME"); envHost != "" {
		h = envHost
	}

	// Try cache first — return immediately if valid
	if cached, err := LoadCachedSchemas(); err == nil && cached.IsValid() {
		// Skip background refresh during shell completion (detected by __complete in args)
		isCompletion := false
		for _, arg := range os.Args {
			if arg == "__complete" {
				isCompletion = true
				break
			}
		}
		if !isCompletion {
			go BackgroundRefreshCache(scheme, h)
		}
		return cached
	}

	// No valid cache — return nil (no embedded fallback)
	return nil
}
