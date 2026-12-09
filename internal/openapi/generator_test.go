package openapi

import (
	"encoding/json"
	"testing"
)

func TestGenerate_EmptySchemas(t *testing.T) {
	result, err := Generate(map[string][]byte{})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal(result, &spec); err != nil {
		t.Fatalf("Failed to parse generated spec: %v", err)
	}

	if spec["openapi"] != "3.0.3" {
		t.Errorf("Expected openapi version 3.0.3, got %v", spec["openapi"])
	}

	// Should still have /health path
	paths := spec["paths"].(map[string]interface{})
	if _, ok := paths["/health"]; !ok {
		t.Error("Expected /health path in spec")
	}
}

func TestGenerate_ReadSchema(t *testing.T) {
	schemas := map[string][]byte{
		"list-projects": []byte(`{
			"$schema": "http://json-schema.org/draft-07/schema#",
			"$id": "list-projects",
			"title": "List Projects",
			"description": "Lists all projects.",
			"method": "GET",
			"path": "/api/v1/projects",
			"parameters": {
				"query": {
					"type": "object",
					"properties": {
						"group": { "type": "string", "description": "Filter by group" }
					}
				}
			},
			"response": {
				"type": "object",
				"properties": {
					"projects": { "type": "array", "items": { "type": "object" } },
					"total": { "type": "integer" }
				}
			}
		}`),
	}

	result, err := Generate(schemas)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal(result, &spec); err != nil {
		t.Fatalf("Failed to parse generated spec: %v", err)
	}

	paths := spec["paths"].(map[string]interface{})

	// Check the projects path exists
	projectsPath, ok := paths["/api/v1/projects"]
	if !ok {
		t.Fatal("Expected /api/v1/projects path")
	}

	getOp := projectsPath.(map[string]interface{})["get"].(map[string]interface{})
	if getOp["summary"] != "List Projects" {
		t.Errorf("Expected summary 'List Projects', got %v", getOp["summary"])
	}

	// Check query parameters
	params := getOp["parameters"].([]interface{})
	if len(params) != 1 {
		t.Fatalf("Expected 1 parameter, got %d", len(params))
	}

	param := params[0].(map[string]interface{})
	if param["name"] != "group" {
		t.Errorf("Expected param name 'group', got %v", param["name"])
	}
	if param["in"] != "query" {
		t.Errorf("Expected param in 'query', got %v", param["in"])
	}

	// Check responses
	responses := getOp["responses"].(map[string]interface{})
	resp200 := responses["200"].(map[string]interface{})
	content := resp200["content"].(map[string]interface{})
	jsonContent := content["application/json"].(map[string]interface{})
	respSchema := jsonContent["schema"].(map[string]interface{})

	// Response should be wrapped in {"data": ...}
	dataSchema := respSchema["properties"].(map[string]interface{})["data"]
	if dataSchema == nil {
		t.Fatal("Expected response to be wrapped in data field")
	}
}

func TestGenerate_WriteSchema(t *testing.T) {
	schemas := map[string][]byte{
		"create-argocd-project": []byte(`{
			"$schema": "http://json-schema.org/draft-07/schema#",
			"$id": "create-argocd-project",
			"title": "Create ArgoCD Project",
			"description": "Creates an ArgoCD project.",
			"method": "POST",
			"path": "/api/v1/argocd/projects",
			"type": "object",
			"required": ["group", "project"],
			"properties": {
				"group": { "type": "string", "description": "Business group" },
				"project": { "type": "string", "description": "Project name" }
			},
			"response": {
				"type": "object",
				"properties": {
					"pr_number": { "type": "integer" }
				}
			}
		}`),
	}

	result, err := Generate(schemas)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal(result, &spec); err != nil {
		t.Fatalf("Failed to parse generated spec: %v", err)
	}

	paths := spec["paths"].(map[string]interface{})
	argoCDPath, ok := paths["/api/v1/argocd/projects"]
	if !ok {
		t.Fatal("Expected /api/v1/argocd/projects path")
	}

	postOp := argoCDPath.(map[string]interface{})["post"].(map[string]interface{})

	// Check request body
	reqBody := postOp["requestBody"].(map[string]interface{})
	if reqBody["required"] != true {
		t.Error("Expected requestBody to be required")
	}

	content := reqBody["content"].(map[string]interface{})
	jsonContent := content["application/json"].(map[string]interface{})
	bodySchema := jsonContent["schema"].(map[string]interface{})

	// Check that required fields are present
	required := bodySchema["required"].([]interface{})
	if len(required) != 2 {
		t.Errorf("Expected 2 required fields, got %d", len(required))
	}

	// Check tags
	tags := postOp["tags"].([]interface{})
	if len(tags) != 1 || tags[0] != "ArgoCD" {
		t.Errorf("Expected tags ['ArgoCD'], got %v", tags)
	}
}

func TestGenerate_DeleteSchema(t *testing.T) {
	schemas := map[string][]byte{
		"file-delete": []byte(`{
			"$schema": "http://json-schema.org/draft-07/schema#",
			"$id": "file-delete",
			"title": "Delete Files",
			"description": "Deletes file(s).",
			"method": "DELETE",
			"path": "/api/v1/deploy/apps/files",
			"type": "object",
			"required": ["provider", "cluster", "project_id", "app_name", "files"],
			"properties": {
				"provider": { "type": "string", "enum": ["aws", "ovh"] },
				"cluster": { "type": "string", "minLength": 1 },
				"project_id": { "type": "string", "minLength": 1 },
				"app_name": { "type": "string", "minLength": 1 },
				"files": { "type": "array", "items": { "type": "string" }, "minItems": 1 }
			}
		}`),
	}

	result, err := Generate(schemas)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal(result, &spec); err != nil {
		t.Fatalf("Failed to parse generated spec: %v", err)
	}

	paths := spec["paths"].(map[string]interface{})
	filesPath, ok := paths["/api/v1/deploy/apps/files"]
	if !ok {
		t.Fatal("Expected /api/v1/deploy/apps/files path")
	}

	deleteOp, ok := filesPath.(map[string]interface{})["delete"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected delete operation")
	}

	// Check request body exists (DELETE with body)
	reqBody, ok := deleteOp["requestBody"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected requestBody for DELETE operation")
	}
	if reqBody["required"] != true {
		t.Error("Expected requestBody to be required")
	}

	content := reqBody["content"].(map[string]interface{})
	jsonContent := content["application/json"].(map[string]interface{})
	bodySchema := jsonContent["schema"].(map[string]interface{})

	// Check required fields
	required := bodySchema["required"].([]interface{})
	if len(required) != 5 {
		t.Errorf("Expected 5 required fields, got %d", len(required))
	}

	// Check properties exist
	props := bodySchema["properties"].(map[string]interface{})
	for _, field := range []string{"provider", "cluster", "project_id", "app_name", "files"} {
		if _, ok := props[field]; !ok {
			t.Errorf("Expected property %q in request body schema", field)
		}
	}
}

func TestGenerate_SkipsSchemaWithoutMethodOrPath(t *testing.T) {
	schemas := map[string][]byte{
		"no-method": []byte(`{"title": "No Method", "path": "/api/v1/test"}`),
		"no-path":   []byte(`{"title": "No Path", "method": "GET"}`),
	}

	result, err := Generate(schemas)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal(result, &spec); err != nil {
		t.Fatalf("Failed to parse generated spec: %v", err)
	}

	paths := spec["paths"].(map[string]interface{})
	// Should only have /health (static), not the broken schemas
	if len(paths) != 1 {
		t.Errorf("Expected 1 path (just /health), got %d", len(paths))
	}
}

func TestGenerate_PathParameters(t *testing.T) {
	schemas := map[string][]byte{
		"get-project": []byte(`{
			"$schema": "http://json-schema.org/draft-07/schema#",
			"$id": "get-project",
			"title": "Get Project",
			"description": "Gets a project.",
			"method": "GET",
			"path": "/api/v1/projects/{id}",
			"parameters": {
				"path": {
					"type": "object",
					"required": ["id"],
					"properties": {
						"id": { "type": "string", "description": "Project ID" }
					}
				}
			},
			"response": {
				"type": "object",
				"properties": {
					"id": { "type": "string" }
				}
			}
		}`),
	}

	result, err := Generate(schemas)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal(result, &spec); err != nil {
		t.Fatalf("Failed to parse generated spec: %v", err)
	}

	paths := spec["paths"].(map[string]interface{})
	projectPath := paths["/api/v1/projects/{id}"].(map[string]interface{})
	getOp := projectPath["get"].(map[string]interface{})

	params := getOp["parameters"].([]interface{})
	if len(params) != 1 {
		t.Fatalf("Expected 1 parameter, got %d", len(params))
	}

	param := params[0].(map[string]interface{})
	if param["in"] != "path" {
		t.Errorf("Expected 'path' parameter, got %v", param["in"])
	}
	if param["required"] != true {
		t.Error("Path parameter should be required")
	}
}

func TestGenerate_ValidJSON(t *testing.T) {
	// Test with all schemas to make sure none break generation
	schemas := map[string][]byte{
		"test-get": []byte(`{
			"method": "GET",
			"path": "/api/v1/test",
			"title": "Test",
			"description": "Test endpoint",
			"parameters": {},
			"response": {"type": "object"}
		}`),
	}

	result, err := Generate(schemas)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	// Verify it's valid JSON
	if !json.Valid(result) {
		t.Fatal("Generated spec is not valid JSON")
	}
}
