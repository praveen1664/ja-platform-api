package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// newTestDoc creates a minimal OpenAPI doc for testing.
func newTestDoc() *openapi3.T {
	return &openapi3.T{
		OpenAPI: "3.0.3",
		Info:    &openapi3.Info{Title: "Test API", Version: "1.0.0"},
		Paths: &openapi3.Paths{
			Extensions: map[string]any{},
		},
	}
}

// addOperation adds an operation to a test doc.
func addOperation(doc *openapi3.T, path, method, operationID, summary string, params openapi3.Parameters, reqBody *openapi3.RequestBodyRef) {
	pathItem := doc.Paths.Find(path)
	if pathItem == nil {
		pathItem = &openapi3.PathItem{}
		doc.Paths.Set(path, pathItem)
	}

	op := &openapi3.Operation{
		OperationID: operationID,
		Summary:     summary,
		Parameters:  params,
		RequestBody: reqBody,
	}

	switch method {
	case "GET":
		pathItem.Get = op
	case "POST":
		pathItem.Post = op
	case "PUT":
		pathItem.Put = op
	}
}

func TestGenerateToolsBasic(t *testing.T) {
	doc := newTestDoc()
	addOperation(doc, "/api/v1/projects", "GET", "list-projects", "List Projects", openapi3.Parameters{
		&openapi3.ParameterRef{Value: &openapi3.Parameter{
			Name: "group", In: "query",
			Schema: openapi3.NewSchemaRef("", &openapi3.Schema{Type: &openapi3.Types{"string"}}),
		}},
	}, nil)

	tokens := &tokenConfig{}
	client := &http.Client{}
	tools := generateTools(doc, "https://example.com", tokens, client, nil)

	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}

	tool := tools[0].Tool
	if tool.Name != "list-projects" {
		t.Errorf("expected name list-projects, got %s", tool.Name)
	}
	if tool.Description != "List Projects" {
		t.Errorf("expected description 'List Projects', got %q", tool.Description)
	}
	if _, ok := tool.InputSchema.Properties["group"]; !ok {
		t.Error("missing 'group' property in input schema")
	}
}

func TestGenerateToolsSkipsNoOperationID(t *testing.T) {
	doc := newTestDoc()
	addOperation(doc, "/health", "GET", "", "Health Check", nil, nil)

	tools := generateTools(doc, "https://example.com", &tokenConfig{}, &http.Client{}, nil)

	if len(tools) != 0 {
		t.Errorf("expected 0 tools (no operationId), got %d", len(tools))
	}
}

func TestGenerateToolsWithPathParams(t *testing.T) {
	doc := newTestDoc()
	addOperation(doc, "/api/v1/projects/{id}", "GET", "get-project", "Get Project", openapi3.Parameters{
		&openapi3.ParameterRef{Value: &openapi3.Parameter{
			Name: "id", In: "path", Required: true,
			Schema: openapi3.NewSchemaRef("", &openapi3.Schema{Type: &openapi3.Types{"string"}}),
		}},
	}, nil)

	tools := generateTools(doc, "https://example.com", &tokenConfig{}, &http.Client{}, nil)

	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}

	tool := tools[0].Tool
	if _, ok := tool.InputSchema.Properties["id"]; !ok {
		t.Error("missing 'id' property")
	}
	found := false
	for _, r := range tool.InputSchema.Required {
		if r == "id" {
			found = true
		}
	}
	if !found {
		t.Error("'id' should be in required list")
	}
}

func TestGenerateToolsWithRequestBody(t *testing.T) {
	doc := newTestDoc()
	bodySchema := &openapi3.Schema{
		Type:     &openapi3.Types{"object"},
		Required: []string{"project", "app"},
		Properties: openapi3.Schemas{
			"project": &openapi3.SchemaRef{Value: &openapi3.Schema{
				Type:        &openapi3.Types{"string"},
				Description: "Project name",
			}},
			"app": &openapi3.SchemaRef{Value: &openapi3.Schema{
				Type: &openapi3.Types{"string"},
			}},
		},
	}
	reqBody := &openapi3.RequestBodyRef{Value: &openapi3.RequestBody{
		Required: true,
		Content: openapi3.Content{
			"application/json": &openapi3.MediaType{
				Schema: &openapi3.SchemaRef{Value: bodySchema},
			},
		},
	}}

	addOperation(doc, "/api/v1/argocd/projects", "POST", "create-argocd-project", "Create ArgoCD Project", nil, reqBody)

	tools := generateTools(doc, "https://example.com", &tokenConfig{}, &http.Client{}, nil)

	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}

	tool := tools[0].Tool
	for _, expected := range []string{"project", "app"} {
		if _, ok := tool.InputSchema.Properties[expected]; !ok {
			t.Errorf("missing body property: %s", expected)
		}
	}
	if len(tool.InputSchema.Required) < 2 {
		t.Errorf("expected at least 2 required fields, got %d", len(tool.InputSchema.Required))
	}
}

func TestGenerateToolsMultipleOperations(t *testing.T) {
	doc := newTestDoc()
	addOperation(doc, "/api/v1/projects", "GET", "list-projects", "List Projects", nil, nil)
	addOperation(doc, "/api/v1/projects/{id}", "GET", "get-project", "Get Project", openapi3.Parameters{
		&openapi3.ParameterRef{Value: &openapi3.Parameter{
			Name: "id", In: "path", Required: true,
			Schema: openapi3.NewSchemaRef("", &openapi3.Schema{Type: &openapi3.Types{"string"}}),
		}},
	}, nil)

	tools := generateTools(doc, "https://example.com", &tokenConfig{}, &http.Client{}, nil)

	if len(tools) != 2 {
		t.Errorf("expected 2 tools, got %d", len(tools))
	}
}

func TestBuildInputSchemaEnumValues(t *testing.T) {
	params := openapi3.Parameters{
		&openapi3.ParameterRef{Value: &openapi3.Parameter{
			Name: "provider", In: "query",
			Schema: openapi3.NewSchemaRef("", &openapi3.Schema{
				Type: &openapi3.Types{"string"},
				Enum: []any{"aws", "ovh"},
			}),
		}},
	}

	schema := buildInputSchema(params, nil)

	prop, ok := schema.Properties["provider"].(map[string]any)
	if !ok {
		t.Fatal("expected provider property")
	}
	enumVals, ok := prop["enum"].([]any)
	if !ok || len(enumVals) != 2 {
		t.Errorf("expected 2 enum values, got %v", prop["enum"])
	}
}

func TestSchemaRefToMap(t *testing.T) {
	ref := &openapi3.SchemaRef{Value: &openapi3.Schema{
		Type:        &openapi3.Types{"string"},
		Description: "A test field",
		Enum:        []any{"a", "b"},
		Default:     "a",
	}}

	result := schemaRefToMap(ref)

	if result["type"] != "string" {
		t.Errorf("expected type string, got %v", result["type"])
	}
	if result["description"] != "A test field" {
		t.Errorf("expected description, got %v", result["description"])
	}
	if len(result["enum"].([]any)) != 2 {
		t.Errorf("expected 2 enum values, got %v", result["enum"])
	}
	if result["default"] != "a" {
		t.Errorf("expected default 'a', got %v", result["default"])
	}
}

func TestSchemaRefToMapArray(t *testing.T) {
	ref := &openapi3.SchemaRef{Value: &openapi3.Schema{
		Type: &openapi3.Types{"array"},
		Items: &openapi3.SchemaRef{Value: &openapi3.Schema{
			Type: &openapi3.Types{"string"},
		}},
	}}

	result := schemaRefToMap(ref)

	if result["type"] != "array" {
		t.Errorf("expected type array, got %v", result["type"])
	}
	items, ok := result["items"].(map[string]any)
	if !ok {
		t.Fatal("expected items map")
	}
	if items["type"] != "string" {
		t.Errorf("expected items type string, got %v", items["type"])
	}
}

func TestSchemaRefToMapNil(t *testing.T) {
	result := schemaRefToMap(nil)
	if len(result) != 0 {
		t.Errorf("expected empty map for nil ref, got %v", result)
	}
}

func TestToolInputSchemaIsValidJSON(t *testing.T) {
	doc := newTestDoc()
	addOperation(doc, "/api/v1/projects", "GET", "list-projects", "List Projects", openapi3.Parameters{
		&openapi3.ParameterRef{Value: &openapi3.Parameter{
			Name: "group", In: "query",
			Schema: openapi3.NewSchemaRef("", &openapi3.Schema{Type: &openapi3.Types{"string"}}),
		}},
	}, nil)

	tools := generateTools(doc, "https://example.com", &tokenConfig{}, &http.Client{}, nil)

	for _, st := range tools {
		data, err := json.Marshal(st.Tool.InputSchema)
		if err != nil {
			t.Errorf("tool %q: failed to marshal: %v", st.Tool.Name, err)
			continue
		}
		var parsed map[string]any
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Errorf("tool %q: invalid JSON: %v", st.Tool.Name, err)
		}
	}
}

func TestFormatValue(t *testing.T) {
	tests := []struct {
		input    any
		expected string
	}{
		{float64(42), "42"},
		{float64(3.14), "3.14"},
		{"hello", "hello"},
		{true, "true"},
	}

	for _, tt := range tests {
		got := formatValue(tt.input)
		if got != tt.expected {
			t.Errorf("formatValue(%v) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

func TestResolveBaseURL(t *testing.T) {
	tests := []struct {
		hostname string
		expected string
	}{
		{"example.com", "https://example.com"},
		{"localhost:8080", "http://localhost:8080"},
		{"127.0.0.1:8080", "http://127.0.0.1:8080"},
	}

	for _, tt := range tests {
		t.Setenv("JAS_SCHEME", "")
		got := resolveBaseURL(tt.hostname)
		if got != tt.expected {
			t.Errorf("resolveBaseURL(%q) = %q, want %q", tt.hostname, got, tt.expected)
		}
	}
}

func TestResolveBaseURLWithSchemeOverride(t *testing.T) {
	t.Setenv("JAS_SCHEME", "http")
	got := resolveBaseURL("example.com")
	if got != "http://example.com" {
		t.Errorf("expected http://example.com, got %s", got)
	}
}

func TestLoadSpecFromTestServer(t *testing.T) {
	specJSON := `{
		"openapi": "3.0.3",
		"info": {"title": "Test", "version": "1.0.0"},
		"paths": {
			"/api/v1/projects": {
				"get": {
					"operationId": "list-projects",
					"summary": "List Projects",
					"responses": {"200": {"description": "OK"}}
				}
			}
		}
	}`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(specJSON))
	}))
	defer ts.Close()

	tokens := &tokenConfig{AccessToken: "test", IDToken: "test"}
	doc, err := loadSpec(ts.URL+"/openapi.yaml", tokens)
	if err != nil {
		t.Fatalf("loadSpec() error: %v", err)
	}

	if doc.Info.Title != "Test" {
		t.Errorf("expected title 'Test', got %q", doc.Info.Title)
	}

	pathItem := doc.Paths.Find("/api/v1/projects")
	if pathItem == nil || pathItem.Get == nil {
		t.Fatal("expected /api/v1/projects GET operation")
	}
	if pathItem.Get.OperationID != "list-projects" {
		t.Errorf("expected operationId 'list-projects', got %q", pathItem.Get.OperationID)
	}
}

func TestGenerateToolsExcludesPathPrefixes(t *testing.T) {
	doc := newTestDoc()
	// Included paths
	addOperation(doc, "/api/v1/projects", "GET", "list-projects", "List Projects", nil, nil)
	addOperation(doc, "/api/v1/deploy/apps", "GET", "list-apps", "List Apps", nil, nil)
	// k8s paths — should be excluded by "/api/v1/k8s" prefix
	addOperation(doc, "/api/v1/k8s/apps", "GET", "get-k8s-app", "Get K8s App", nil, nil)
	addOperation(doc, "/api/v1/k8s/apps", "PUT", "update-k8s-app", "Update K8s App", nil, nil)
	addOperation(doc, "/api/v1/k8s/apps/pull-requests", "GET", "list-k8s-app-pull-requests", "List K8s App PRs", nil, nil)
	addOperation(doc, "/api/v1/k8s/configurations", "GET", "list-k8s-configurations", "List K8s Configurations", nil, nil)
	// Sensitive paths — excluded by other prefixes (HTTP-mode case)
	addOperation(doc, "/api/v1/secrets", "GET", "secrets-list", "List Secrets", nil, nil)
	addOperation(doc, "/api/v1/rbac/policy", "GET", "rbac-policy", "RBAC Policy", nil, nil)

	excludePaths := []string{"/api/v1/k8s", "/api/v1/secrets", "/api/v1/rbac"}
	tools := generateTools(doc, "https://example.com", &tokenConfig{}, &http.Client{}, excludePaths)

	names := make(map[string]bool, len(tools))
	for _, st := range tools {
		names[st.Tool.Name] = true
	}

	for _, shouldKeep := range []string{"list-projects", "list-apps"} {
		if !names[shouldKeep] {
			t.Errorf("expected tool %q to be included", shouldKeep)
		}
	}

	for _, shouldExclude := range []string{
		"get-k8s-app",
		"update-k8s-app",
		"list-k8s-app-pull-requests",
		"list-k8s-configurations",
		"secrets-list",
		"rbac-policy",
	} {
		if names[shouldExclude] {
			t.Errorf("expected tool %q to be excluded by path prefix", shouldExclude)
		}
	}

	if len(tools) != 2 {
		t.Errorf("expected 2 tools after exclusion, got %d: %v", len(tools), names)
	}
}

func TestLoadSpecSendsAuthHeaders(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer my-access" {
			t.Errorf("expected Authorization header, got %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("X-Id-Token") != "my-id" {
			t.Errorf("expected X-ID-Token header, got %q", r.Header.Get("X-Id-Token"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"openapi":"3.0.3","info":{"title":"T","version":"1"},"paths":{}}`))
	}))
	defer ts.Close()

	tokens := &tokenConfig{AccessToken: "my-access", IDToken: "my-id"}
	_, err := loadSpec(ts.URL+"/openapi.yaml", tokens)
	if err != nil {
		t.Fatalf("loadSpec() error: %v", err)
	}
}
