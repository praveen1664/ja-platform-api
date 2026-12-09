// Package openapi generates the served OpenAPI specification from the registered
// handlers.
package openapi

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Generate builds an OpenAPI 3.0.3 specification from the provided schema files.
// Each schema must contain "method" and "path" fields, along with standard JSON Schema fields.
func Generate(schemas map[string][]byte) ([]byte, error) {
	spec := map[string]interface{}{
		"openapi": "3.0.3",
		"info": map[string]interface{}{
			"title":       "Ja Platform API",
			"description": "Platform API for managing Kubernetes applications, ArgoCD projects, and infrastructure configurations.",
			"version":     "1.0.0",
		},
		"servers": []map[string]interface{}{
			{"url": "/", "description": "Current server"},
		},
		"components": map[string]interface{}{
			"securitySchemes": map[string]interface{}{
				"bearerAuth": map[string]interface{}{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "JWT",
					"description":  "Okta JWT Bearer token",
				},
			},
		},
		"security": []map[string]interface{}{
			{"bearerAuth": []interface{}{}},
		},
	}

	paths := map[string]interface{}{}

	// Add static endpoints
	paths["/health"] = map[string]interface{}{
		"get": map[string]interface{}{
			"summary":     "Health Check",
			"description": "Returns service health status.",
			"tags":        []string{"System"},
			"security":    []interface{}{},
			"responses": map[string]interface{}{
				"200": map[string]interface{}{
					"description": "Service is healthy",
				},
			},
		},
	}

	// Sort schema names for deterministic output
	names := make([]string, 0, len(schemas))
	for name := range schemas {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		raw := schemas[name]

		var schema map[string]interface{}
		if err := json.Unmarshal(raw, &schema); err != nil {
			return nil, fmt.Errorf("failed to parse schema %s: %w", name, err)
		}

		method, _ := schema["method"].(string)
		path, _ := schema["path"].(string)
		if method == "" || path == "" {
			continue
		}

		title, _ := schema["title"].(string)
		description, _ := schema["description"].(string)

		operation := map[string]interface{}{
			"summary":     title,
			"description": description,
			"operationId": name,
			"tags":        tagsFromPath(path),
		}

		// Build parameters from "parameters" field (for GET and path params)
		var params []interface{}
		if parameters, ok := schema["parameters"].(map[string]interface{}); ok {
			params = append(params, buildParameters(parameters, "path")...)
			params = append(params, buildParameters(parameters, "query")...)
		}
		if len(params) > 0 {
			operation["parameters"] = params
		}

		// Build request body for write operations (POST, PUT, PATCH, DELETE)
		if method == "POST" || method == "PUT" || method == "PATCH" || method == "DELETE" {
			requestBodySchema := buildRequestBodySchema(schema)
			if requestBodySchema != nil {
				operation["requestBody"] = map[string]interface{}{
					"required": true,
					"content": map[string]interface{}{
						"application/json": map[string]interface{}{
							"schema": requestBodySchema,
						},
					},
				}
			}
		}

		// Build responses
		operation["responses"] = buildResponses(schema)

		// Convert path params from {name} format (already correct for OpenAPI)
		methodLower := strings.ToLower(method)

		pathEntry, exists := paths[path]
		if !exists {
			pathEntry = map[string]interface{}{}
			paths[path] = pathEntry
		}
		entry, ok := pathEntry.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("openapi path %q holds %T, want an object", path, pathEntry)
		}
		entry[methodLower] = operation
	}

	spec["paths"] = paths

	return json.MarshalIndent(spec, "", "  ")
}

// tagsFromPath derives OpenAPI tags from the URL path.
func tagsFromPath(path string) []string {
	// /api/v1/k8s/apps -> "K8s Apps"
	// /api/v1/projects -> "Projects"
	// /api/v1/argocd/projects -> "ArgoCD"
	// /api/v1/pull-requests -> "Pull Requests"
	// /api/v1/k8s/configurations -> "K8s Configurations"
	path = strings.TrimPrefix(path, "/api/v1/")

	// Remove path parameters
	parts := strings.Split(path, "/")
	var tagParts []string
	for _, p := range parts {
		if strings.HasPrefix(p, "{") {
			break
		}
		tagParts = append(tagParts, p)
	}

	tag := strings.Join(tagParts, "/")

	switch {
	case strings.HasPrefix(tag, "k8s/apps"):
		return []string{"K8s Apps"}
	case strings.HasPrefix(tag, "k8s/configurations"):
		return []string{"K8s Configurations"}
	case strings.HasPrefix(tag, "argocd"):
		return []string{"ArgoCD"}
	case strings.HasPrefix(tag, "projects"):
		return []string{"Projects"}
	case strings.HasPrefix(tag, "pull-requests"):
		return []string{"Pull Requests"}
	case strings.HasPrefix(tag, "secrets"):
		return []string{"Secrets"}
	default:
		return []string{"Other"}
	}
}

// buildParameters extracts OpenAPI parameters from the schema's parameters field.
func buildParameters(parameters map[string]interface{}, location string) []interface{} {
	var params []interface{}

	paramGroup, ok := parameters[location].(map[string]interface{})
	if !ok {
		return params
	}

	properties, ok := paramGroup["properties"].(map[string]interface{})
	if !ok {
		return params
	}

	// Get required list
	requiredList := map[string]bool{}
	if required, ok := paramGroup["required"].([]interface{}); ok {
		for _, r := range required {
			if s, ok := r.(string); ok {
				requiredList[s] = true
			}
		}
	}

	// Sort properties for deterministic output
	propNames := make([]string, 0, len(properties))
	for name := range properties {
		propNames = append(propNames, name)
	}
	sort.Strings(propNames)

	for _, propName := range propNames {
		propDef := properties[propName]
		propMap, ok := propDef.(map[string]interface{})
		if !ok {
			continue
		}

		param := map[string]interface{}{
			"name":     propName,
			"in":       location,
			"required": requiredList[propName],
			"schema":   sanitizeSchemaForOpenAPI(propMap),
		}

		if desc, ok := propMap["description"].(string); ok {
			param["description"] = desc
		}

		params = append(params, param)
	}

	return params
}

// buildRequestBodySchema extracts the request body schema from a write schema.
func buildRequestBodySchema(schema map[string]interface{}) map[string]interface{} {
	result := map[string]interface{}{
		"type": "object",
	}

	if props, ok := schema["properties"].(map[string]interface{}); ok {
		cleanProps := map[string]interface{}{}
		for k, v := range props {
			if propMap, ok := v.(map[string]interface{}); ok {
				cleanProps[k] = sanitizeSchemaForOpenAPI(propMap)
			} else {
				cleanProps[k] = v
			}
		}
		result["properties"] = cleanProps
	}

	if required, ok := schema["required"].([]interface{}); ok {
		result["required"] = required
	}

	return result
}

// buildResponses creates the OpenAPI responses section.
func buildResponses(schema map[string]interface{}) map[string]interface{} {
	responses := map[string]interface{}{}

	successCode := "200"

	// Build success response
	successResp := map[string]interface{}{
		"description": "Successful response",
	}

	if respSchema, ok := schema["response"].(map[string]interface{}); ok {
		// The API wraps responses in {"data": ...}
		wrappedSchema := map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data": sanitizeSchemaForOpenAPI(respSchema),
			},
		}
		successResp["content"] = map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": wrappedSchema,
			},
		}
	}

	responses[successCode] = successResp

	// Add common error responses
	errorSchema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"error":   map[string]interface{}{"type": "string"},
			"message": map[string]interface{}{"type": "string"},
		},
	}
	errorContent := map[string]interface{}{
		"application/json": map[string]interface{}{
			"schema": errorSchema,
		},
	}

	responses["400"] = map[string]interface{}{
		"description": "Bad request",
		"content":     errorContent,
	}
	responses["401"] = map[string]interface{}{
		"description": "Unauthorized",
		"content":     errorContent,
	}

	return responses
}

// sanitizeSchemaForOpenAPI removes JSON Schema fields that are not valid in OpenAPI 3.0.
func sanitizeSchemaForOpenAPI(schema map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(schema))
	for k, v := range schema {
		// Skip fields that are not part of OpenAPI Schema Object
		switch k {
		case "description", "type", "format", "enum", "default",
			"minimum", "maximum", "minLength", "maxLength",
			"pattern", "minItems", "maxItems", "uniqueItems",
			"required", "additionalProperties":
			result[k] = v
		case "properties":
			if props, ok := v.(map[string]interface{}); ok {
				cleanProps := map[string]interface{}{}
				for pk, pv := range props {
					if pm, ok := pv.(map[string]interface{}); ok {
						cleanProps[pk] = sanitizeSchemaForOpenAPI(pm)
					} else {
						cleanProps[pk] = pv
					}
				}
				result[k] = cleanProps
			} else {
				result[k] = v
			}
		case "items":
			if items, ok := v.(map[string]interface{}); ok {
				result[k] = sanitizeSchemaForOpenAPI(items)
			} else {
				result[k] = v
			}
		}
	}
	return result
}
