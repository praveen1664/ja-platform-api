package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func generateTools(doc *openapi3.T, baseURL string, tokens *tokenConfig, client *http.Client, excludePaths []string) []server.ServerTool {
	var tools []server.ServerTool

	excluded := make(map[string]bool, len(excludePaths))
	for _, p := range excludePaths {
		excluded[p] = true
	}

	for pathStr, pathItem := range doc.Paths.Map() {
		if pathItem == nil {
			continue
		}

		// Skip excluded path prefixes
		skip := false
		for prefix := range excluded {
			if len(pathStr) >= len(prefix) && pathStr[:len(prefix)] == prefix {
				skip = true
				break
			}
		}
		if skip {
			continue
		}

		for method, op := range pathItem.Operations() {
			if op == nil || op.OperationID == "" {
				continue
			}

			// Classify parameters
			var pathParams, queryParams []string
			for _, pRef := range op.Parameters {
				if pRef == nil || pRef.Value == nil {
					continue
				}
				p := pRef.Value
				switch p.In {
				case "path":
					pathParams = append(pathParams, p.Name)
				case "query":
					queryParams = append(queryParams, p.Name)
				}
			}

			// Determine if the operation has a JSON request body
			hasBody := false
			if op.RequestBody != nil && op.RequestBody.Value != nil {
				if op.RequestBody.Value.Content.Get("application/json") != nil {
					hasBody = true
				}
			}

			// Build tool description
			desc := op.Summary
			if desc == "" {
				desc = op.Description
			}
			if desc == "" {
				desc = fmt.Sprintf("%s %s", method, pathStr)
			}
			if op.Summary != "" && op.Description != "" {
				desc = op.Summary + ": " + op.Description
			}

			// Build MCP tool input schema
			inputSchema := buildInputSchema(op.Parameters, op.RequestBody)

			tool := mcp.Tool{
				Name:        op.OperationID,
				Description: desc,
				InputSchema: inputSchema,
			}

			info := operationInfo{
				Method:      method,
				PathPattern: pathStr,
				PathParams:  pathParams,
				QueryParams: queryParams,
				HasBody:     hasBody,
			}

			handler := makeHandler(info, baseURL, tokens, client)

			tools = append(tools, server.ServerTool{
				Tool:    tool,
				Handler: handler,
			})

			log.Printf("  Tool: %s (%s %s)", op.OperationID, method, pathStr)
		}
	}

	return tools
}

// buildInputSchema constructs an MCP tool input schema from OpenAPI parameters and request body.
func buildInputSchema(params openapi3.Parameters, reqBody *openapi3.RequestBodyRef) mcp.ToolInputSchema {
	properties := map[string]any{}
	var required []string

	for _, pRef := range params {
		if pRef == nil || pRef.Value == nil {
			continue
		}
		p := pRef.Value

		propSchema := schemaRefToMap(p.Schema)
		if p.Description != "" {
			propSchema["description"] = p.Description
		}
		properties[p.Name] = propSchema

		if p.Required {
			required = append(required, p.Name)
		}
	}

	// Add request body properties as top-level tool parameters
	if reqBody != nil && reqBody.Value != nil {
		jsonMedia := reqBody.Value.Content.Get("application/json")
		if jsonMedia != nil && jsonMedia.Schema != nil && jsonMedia.Schema.Value != nil {
			bodySchema := jsonMedia.Schema.Value
			for name, propRef := range bodySchema.Properties {
				if propRef == nil || propRef.Value == nil {
					continue
				}
				properties[name] = schemaRefToMap(propRef)
			}
			required = append(required, bodySchema.Required...)
		}
	}

	schema := mcp.ToolInputSchema{
		Type:       "object",
		Properties: properties,
	}
	if len(required) > 0 {
		schema.Required = required
	}
	return schema
}

// schemaRefToMap converts an OpenAPI schema ref into a JSON-compatible map for MCP.
func schemaRefToMap(ref *openapi3.SchemaRef) map[string]any {
	if ref == nil || ref.Value == nil {
		return map[string]any{}
	}

	s := ref.Value
	result := map[string]any{}

	if s.Type != nil {
		types := s.Type.Slice()
		if len(types) == 1 {
			result["type"] = types[0]
		}
	}
	if s.Description != "" {
		result["description"] = s.Description
	}
	if len(s.Enum) > 0 {
		result["enum"] = s.Enum
	}
	if s.Default != nil {
		result["default"] = s.Default
	}
	if s.Items != nil {
		result["items"] = schemaRefToMap(s.Items)
	}
	if len(s.Properties) > 0 {
		props := map[string]any{}
		for name, propRef := range s.Properties {
			props[name] = schemaRefToMap(propRef)
		}
		result["properties"] = props
	}
	if len(s.Required) > 0 {
		result["required"] = s.Required
	}

	return result
}
