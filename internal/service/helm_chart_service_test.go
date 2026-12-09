package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// buildChartTgz creates a .tgz archive containing the given files.
// files is a map of path (e.g. "my-chart/values.schema.json") to content.
func buildChartTgz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzWriter := gzip.NewWriter(&buf)
	tarWriter := tar.NewWriter(gzWriter)

	for name, content := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(len(content)),
		}
		if err := tarWriter.WriteHeader(hdr); err != nil {
			t.Fatalf("failed to write tar header for %s: %v", name, err)
		}
		if _, err := tarWriter.Write([]byte(content)); err != nil {
			t.Fatalf("failed to write tar content for %s: %v", name, err)
		}
	}

	if err := tarWriter.Close(); err != nil {
		t.Fatalf("failed to close tar writer: %v", err)
	}
	if err := gzWriter.Close(); err != nil {
		t.Fatalf("failed to close gzip writer: %v", err)
	}

	return buf.Bytes()
}

// indexYAML returns a Helm repo index.yaml with the given chart entries.
func indexYAML(chartName string, entries []struct{ version, url string }) string {
	var sb strings.Builder
	sb.WriteString("apiVersion: v1\nentries:\n")
	fmt.Fprintf(&sb, "  %s:\n", chartName)
	for _, e := range entries {
		fmt.Fprintf(&sb, "  - version: \"%s\"\n    urls:\n    - %s\n", e.version, e.url)
	}
	return sb.String()
}

func TestHelmChartService_GetValuesSchema(t *testing.T) {
	testSchema := `{"type":"object","properties":{"replicas":{"type":"integer"}}}`

	chartTgz := buildChartTgz(t, map[string]string{
		"my-chart/values.schema.json": testSchema,
		"my-chart/Chart.yaml":         "name: my-chart\nversion: 1.0.0",
		"my-chart/values.yaml":        "replicas: 1",
	})

	// Set up a test HTTP server that serves index.yaml and chart packages
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.yaml":
			idx := indexYAML("my-chart", []struct{ version, url string }{
				{"2.0.0", "charts/my-chart-2.0.0.tgz"},
				{"1.0.0", "charts/my-chart-1.0.0.tgz"},
			})
			w.Header().Set("Content-Type", "text/yaml")
			_, _ = w.Write([]byte(idx))
		case "/charts/my-chart-1.0.0.tgz", "/charts/my-chart-2.0.0.tgz":
			w.Header().Set("Content-Type", "application/gzip")
			_, _ = w.Write(chartTgz)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	// Create a service that uses the test server's HTTP client
	svc := &HelmChartService{
		httpClient:  server.Client(),
		indexCache:  make(map[string]*cachedIndex),
		schemaCache: make(map[string]*cachedSchema),
		indexTTL:    5 * time.Minute,
		schemaTTL:   1 * time.Hour,
	}

	ctx := context.Background()

	t.Run("fetch schema with specific version", func(t *testing.T) {
		schema, err := svc.GetValuesSchema(ctx, server.URL, "my-chart", "1.0.0")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(schema) != testSchema {
			t.Errorf("schema = %q, want %q", string(schema), testSchema)
		}
	})

	t.Run("fetch schema with latest version (empty version)", func(t *testing.T) {
		// Clear cache to force re-fetch
		svc.schemaCache = make(map[string]*cachedSchema)

		schema, err := svc.GetValuesSchema(ctx, server.URL, "my-chart", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(schema) != testSchema {
			t.Errorf("schema = %q, want %q", string(schema), testSchema)
		}
	})

	t.Run("schema cache hit", func(t *testing.T) {
		// First call populates cache
		_, err := svc.GetValuesSchema(ctx, server.URL, "my-chart", "1.0.0")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Close server to prove second call doesn't make network requests
		// (but we can't close the test server and reuse it, so we verify via cache state)
		cacheKey := fmt.Sprintf("%s/%s@%s", server.URL, "my-chart", "1.0.0")
		svc.schemaMu.RLock()
		_, cached := svc.schemaCache[cacheKey]
		svc.schemaMu.RUnlock()
		if !cached {
			t.Error("expected schema to be cached")
		}

		// Second call should use cache
		schema, err := svc.GetValuesSchema(ctx, server.URL, "my-chart", "1.0.0")
		if err != nil {
			t.Fatalf("unexpected error on cached call: %v", err)
		}
		if string(schema) != testSchema {
			t.Errorf("cached schema = %q, want %q", string(schema), testSchema)
		}
	})

	t.Run("chart not found in index", func(t *testing.T) {
		_, err := svc.GetValuesSchema(ctx, server.URL, "nonexistent-chart", "1.0.0")
		if err == nil {
			t.Fatal("expected error for nonexistent chart")
		}
		helmErr := &HelmChartError{}
		ok := errors.As(err, &helmErr)
		if !ok {
			t.Fatalf("expected HelmChartError, got %T: %v", err, err)
		}
		if helmErr.Code != http.StatusNotFound {
			t.Errorf("error code = %d, want %d", helmErr.Code, http.StatusNotFound)
		}
		if !strings.Contains(helmErr.Message, "nonexistent-chart") {
			t.Errorf("error message = %q, want to contain %q", helmErr.Message, "nonexistent-chart")
		}
	})

	t.Run("version not found", func(t *testing.T) {
		_, err := svc.GetValuesSchema(ctx, server.URL, "my-chart", "99.99.99")
		if err == nil {
			t.Fatal("expected error for nonexistent version")
		}
		helmErr := &HelmChartError{}
		ok := errors.As(err, &helmErr)
		if !ok {
			t.Fatalf("expected HelmChartError, got %T: %v", err, err)
		}
		if helmErr.Code != http.StatusNotFound {
			t.Errorf("error code = %d, want %d", helmErr.Code, http.StatusNotFound)
		}
		if !strings.Contains(helmErr.Message, "99.99.99") {
			t.Errorf("error message = %q, want to contain version", helmErr.Message)
		}
	})
}

func TestHelmChartService_ValidateRepoURL(t *testing.T) {
	t.Run("HTTPS URL allowed when no restrictions", func(t *testing.T) {
		svc := &HelmChartService{}
		err := svc.validateRepoURL("https://example.com/charts")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("HTTP URL rejected", func(t *testing.T) {
		svc := &HelmChartService{}
		err := svc.validateRepoURL("http://example.com/charts")
		if err == nil {
			t.Fatal("expected error for HTTP URL")
		}
		helmErr := &HelmChartError{}
		ok := errors.As(err, &helmErr)
		if !ok {
			t.Fatalf("expected HelmChartError, got %T", err)
		}
		if helmErr.Code != http.StatusBadRequest {
			t.Errorf("error code = %d, want %d", helmErr.Code, http.StatusBadRequest)
		}
	})

	t.Run("allowed repo passes", func(t *testing.T) {
		svc := &HelmChartService{
			allowedRepos: []string{"https://example.com"},
		}
		err := svc.validateRepoURL("https://example.com/charts")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("disallowed repo rejected", func(t *testing.T) {
		svc := &HelmChartService{
			allowedRepos: []string{"https://example.com"},
		}
		err := svc.validateRepoURL("https://evil.com/charts")
		if err == nil {
			t.Fatal("expected error for disallowed repo")
		}
		helmErr := &HelmChartError{}
		ok := errors.As(err, &helmErr)
		if !ok {
			t.Fatalf("expected HelmChartError, got %T", err)
		}
		if helmErr.Code != http.StatusForbidden {
			t.Errorf("error code = %d, want %d", helmErr.Code, http.StatusForbidden)
		}
	})

	t.Run("SSRF via query param rejected", func(t *testing.T) {
		svc := &HelmChartService{
			allowedRepos: []string{"https://example.com"},
		}
		err := svc.validateRepoURL("https://evil.com/?example.com")
		if err == nil {
			t.Fatal("expected error for SSRF attempt via query param matching")
		}
	})
}

func TestHelmChartService_ChartWithoutSchema(t *testing.T) {
	// Build a chart package without values.schema.json
	chartTgz := buildChartTgz(t, map[string]string{
		"no-schema-chart/Chart.yaml":  "name: no-schema-chart\nversion: 1.0.0",
		"no-schema-chart/values.yaml": "key: value",
	})

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.yaml":
			idx := indexYAML("no-schema-chart", []struct{ version, url string }{
				{"1.0.0", "charts/no-schema-chart-1.0.0.tgz"},
			})
			w.Header().Set("Content-Type", "text/yaml")
			_, _ = w.Write([]byte(idx))
		case "/charts/no-schema-chart-1.0.0.tgz":
			w.Header().Set("Content-Type", "application/gzip")
			_, _ = w.Write(chartTgz)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := &HelmChartService{
		httpClient:  server.Client(),
		indexCache:  make(map[string]*cachedIndex),
		schemaCache: make(map[string]*cachedSchema),
		indexTTL:    5 * time.Minute,
		schemaTTL:   1 * time.Hour,
	}

	_, err := svc.GetValuesSchema(context.Background(), server.URL, "no-schema-chart", "1.0.0")
	if err == nil {
		t.Fatal("expected error for chart without schema")
	}
	helmErr := &HelmChartError{}
	ok := errors.As(err, &helmErr)
	if !ok {
		t.Fatalf("expected HelmChartError, got %T: %v", err, err)
	}
	if helmErr.Code != http.StatusNotFound {
		t.Errorf("error code = %d, want %d", helmErr.Code, http.StatusNotFound)
	}
	if !strings.Contains(helmErr.Message, "values.schema.json") {
		t.Errorf("error message = %q, want to contain 'values.schema.json'", helmErr.Message)
	}
}

func TestHelmChartService_FindEntry(t *testing.T) {
	svc := &HelmChartService{}

	entries := []helmChartEntry{
		{Version: "2.0.0", URLs: []string{"chart-2.0.0.tgz"}},
		{Version: "1.5.0", URLs: []string{"chart-1.5.0.tgz"}},
		{Version: "1.0.0", URLs: []string{"chart-1.0.0.tgz"}},
	}

	t.Run("find specific version", func(t *testing.T) {
		entry, version, err := svc.findEntry(entries, "1.5.0", "test-chart", "https://example.com")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if version != "1.5.0" {
			t.Errorf("version = %q, want %q", version, "1.5.0")
		}
		if entry.URLs[0] != "chart-1.5.0.tgz" {
			t.Errorf("URL = %q, want %q", entry.URLs[0], "chart-1.5.0.tgz")
		}
	})

	t.Run("empty version returns first entry (latest)", func(t *testing.T) {
		entry, version, err := svc.findEntry(entries, "", "test-chart", "https://example.com")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if version != "2.0.0" {
			t.Errorf("version = %q, want %q", version, "2.0.0")
		}
		if entry.URLs[0] != "chart-2.0.0.tgz" {
			t.Errorf("URL = %q, want %q", entry.URLs[0], "chart-2.0.0.tgz")
		}
	})

	t.Run("nonexistent version returns error", func(t *testing.T) {
		_, _, err := svc.findEntry(entries, "99.0.0", "test-chart", "https://example.com")
		if err == nil {
			t.Fatal("expected error for nonexistent version")
		}
		helmErr := &HelmChartError{}
		ok := errors.As(err, &helmErr)
		if !ok {
			t.Fatalf("expected HelmChartError, got %T", err)
		}
		if helmErr.Code != http.StatusNotFound {
			t.Errorf("error code = %d, want %d", helmErr.Code, http.StatusNotFound)
		}
	})
}

func TestHelmChartService_RelativeURL(t *testing.T) {
	testSchema := `{"type":"object"}`
	chartTgz := buildChartTgz(t, map[string]string{
		"rel-chart/values.schema.json": testSchema,
	})

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.yaml":
			// Use a relative URL (no leading http/https)
			idx := indexYAML("rel-chart", []struct{ version, url string }{
				{"1.0.0", "rel-chart-1.0.0.tgz"},
			})
			w.Header().Set("Content-Type", "text/yaml")
			_, _ = w.Write([]byte(idx))
		case "/rel-chart-1.0.0.tgz":
			w.Header().Set("Content-Type", "application/gzip")
			_, _ = w.Write(chartTgz)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := &HelmChartService{
		httpClient:  server.Client(),
		indexCache:  make(map[string]*cachedIndex),
		schemaCache: make(map[string]*cachedSchema),
		indexTTL:    5 * time.Minute,
		schemaTTL:   1 * time.Hour,
	}

	schema, err := svc.GetValuesSchema(context.Background(), server.URL, "rel-chart", "1.0.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(schema) != testSchema {
		t.Errorf("schema = %q, want %q", string(schema), testSchema)
	}
}

func TestHelmChartService_IndexCacheTTL(t *testing.T) {
	callCount := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.yaml" {
			callCount++
			idx := indexYAML("cache-chart", []struct{ version, url string }{
				{"1.0.0", "charts/cache-chart-1.0.0.tgz"},
			})
			_, _ = w.Write([]byte(idx))
		} else {
			// Return a tgz that will 404 on schema extraction — we only care about index caching
			chartTgz := buildChartTgz(t, map[string]string{
				"cache-chart/Chart.yaml": "name: cache-chart",
			})
			_, _ = w.Write(chartTgz)
		}
	}))
	defer server.Close()

	svc := &HelmChartService{
		httpClient:  server.Client(),
		indexCache:  make(map[string]*cachedIndex),
		schemaCache: make(map[string]*cachedSchema),
		indexTTL:    1 * time.Hour, // long TTL so cache doesn't expire during test
		schemaTTL:   1 * time.Hour,
	}

	ctx := context.Background()

	// First call fetches the index
	svc.GetValuesSchema(ctx, server.URL, "cache-chart", "1.0.0") //nolint:errcheck // asserting on callCount, not on the result
	firstCount := callCount

	// Second call should use cached index
	svc.GetValuesSchema(ctx, server.URL, "cache-chart", "1.0.0") //nolint:errcheck // asserting on callCount, not on the result

	if callCount != firstCount {
		t.Errorf("index.yaml fetched %d times, expected %d (should use cache)", callCount, firstCount)
	}
}

func TestHelmChartError(t *testing.T) {
	err := &HelmChartError{
		Code:    http.StatusNotFound,
		Message: "chart not found",
	}

	if err.Error() != "chart not found" {
		t.Errorf("Error() = %q, want %q", err.Error(), "chart not found")
	}
	if err.Code != http.StatusNotFound {
		t.Errorf("Code = %d, want %d", err.Code, http.StatusNotFound)
	}
}
