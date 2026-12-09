package schemas_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestAllAPIRoutesHaveSchemas ensures every API endpoint registered in handler
// files has a corresponding JSON Schema file. This test acts as a CI guardrail
// so new endpoints cannot be added without documenting them via a schema.
func TestAllAPIRoutesHaveSchemas(t *testing.T) {
	// 1. Collect all routes from handler files
	handlerRoutes := parseHandlerRoutes(t)

	// 2. Collect all routes from schema files
	schemaRoutes := parseSchemaRoutes(t)

	// 3. Routes that don't need schemas (infrastructure/meta endpoints)
	skipRoutes := map[string]bool{
		"GET /api/v1/infra/schemas":        true,
		"GET /api/v1/infra/schemas/{name}": true,
		"GET /api/v1/infra/schemas/all":    true,
		"GET /api/v1/auth/config":          true,
		"GET /api/v1/auth/login":           true,
		"GET /api/v1/auth/callback":        true,
		"POST /api/v1/auth/refresh":        true,
	}

	// 4. Check that every handler route has a schema
	var missing []string
	for _, route := range handlerRoutes {
		if skipRoutes[route] {
			continue
		}
		if !schemaRoutes[route] {
			missing = append(missing, route)
		}
	}

	if len(missing) > 0 {
		t.Errorf("API routes missing schemas (%d):\n", len(missing))
		for _, route := range missing {
			t.Errorf("  - %s", route)
		}
		t.Error("\nAdd a schema file in schemas/ with matching \"method\" and \"path\" fields.")
	}

	t.Logf("Schema coverage: %d/%d API routes have schemas",
		len(handlerRoutes)-len(skipRoutes)-len(missing),
		len(handlerRoutes)-len(skipRoutes))
}

// parseHandlerRoutes scans handler Go files for mux.HandleFunc route registrations
// and returns all /api/v1/* routes as "METHOD /path" strings.
func parseHandlerRoutes(t *testing.T) []string {
	t.Helper()

	handlerDir := "../internal/http/handler"
	files, err := filepath.Glob(filepath.Join(handlerDir, "*.go"))
	if err != nil {
		t.Fatalf("failed to glob handler files: %v", err)
	}

	// Match: mux.HandleFunc("GET /api/v1/...", ...)
	re := regexp.MustCompile(`\.HandleFunc\("(GET|POST|PUT|DELETE|PATCH)\s+(/api/v1/[^"]+)"`)

	var routes []string
	seen := make(map[string]bool)

	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}

		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("failed to read %s: %v", file, err)
		}

		matches := re.FindAllStringSubmatch(string(data), -1)
		for _, m := range matches {
			route := m[1] + " " + m[2]
			if !seen[route] {
				seen[route] = true
				routes = append(routes, route)
			}
		}
	}

	if len(routes) == 0 {
		t.Fatal("no API routes found in handler files — regex may need updating")
	}

	return routes
}

// parseSchemaRoutes reads all schema JSON files and extracts "method" + "path"
// to build a set of "METHOD /path" strings.
func parseSchemaRoutes(t *testing.T) map[string]bool {
	t.Helper()

	schemaDir := "."
	files, err := filepath.Glob(filepath.Join(schemaDir, "*.schema.json"))
	if err != nil {
		t.Fatalf("failed to glob schema files: %v", err)
	}

	routes := make(map[string]bool)

	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("failed to read %s: %v", file, err)
		}

		var schema struct {
			Method string `json:"method"`
			Path   string `json:"path"`
		}
		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatalf("failed to parse %s: %v", file, err)
		}

		if schema.Method != "" && schema.Path != "" {
			route := strings.ToUpper(schema.Method) + " " + schema.Path
			routes[route] = true
		}
	}

	if len(routes) == 0 {
		t.Fatal("no routes found in schema files — check that schemas have \"method\" and \"path\" fields")
	}

	return routes
}
