package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/justadvancetechnology/ja-platform-api/internal/auth"
)

// loginFunc is the function used to perform browser-based login on 401.
// Overridden in tests.
var loginFunc = func(baseURL string) (*tokenConfig, error) {
	return auth.DoLogin(baseURL, auth.WithLogger(log.Printf))
}

// refreshFunc is the function used to silently renew tokens via a cached refresh
// token on 401, before falling back to a full interactive browser login.
// Overridden in tests.
var refreshFunc = auth.RefreshTokens

type contextKey string

// ctxForwardHeaders stores HTTP headers to forward to the JAS API (set by HTTPContextFunc in HTTP transport mode).
const ctxForwardHeaders contextKey = "forward_headers"

// forwardedHeaders are the HTTP headers extracted from incoming MCP requests and forwarded to the JAS API.
var forwardedHeaders = []string{"Authorization", "X-Id-Token", "X-On-Behalf-Of", "X-Admin-Mode", "X-Assume-Role"}

type operationInfo struct {
	Method      string
	PathPattern string   // e.g. "/api/v1/projects/{id}"
	PathParams  []string // path param names
	QueryParams []string // query param names
	HasBody     bool     // whether the operation accepts a JSON body
}

func formatValue(v any) string {
	if f, ok := v.(float64); ok && f == math.Trunc(f) {
		return strconv.FormatInt(int64(f), 10)
	}
	return fmt.Sprintf("%v", v)
}

func makeHandler(info operationInfo, baseURL string, tokens *tokenConfig, client *http.Client) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		log.Printf("[tool-call] %s %s args=%v", info.Method, info.PathPattern, args)

		// Build URL path, substituting path parameters
		path := info.PathPattern
		for _, name := range info.PathParams {
			if val, ok := args[name]; ok {
				path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(formatValue(val)))
			}
		}

		// Build query string
		q := url.Values{}
		for _, name := range info.QueryParams {
			v, ok := args[name]
			if !ok {
				continue
			}
			switch val := v.(type) {
			case []any:
				for _, item := range val {
					q.Add(name, formatValue(item))
				}
			default:
				q.Set(name, formatValue(val))
			}
		}

		fullURL := baseURL + path
		if encoded := q.Encode(); encoded != "" {
			fullURL += "?" + encoded
		}

		// Build request body for write operations.
		// All args that aren't path/query params go into the body.
		var bodyReader io.Reader
		if info.HasBody {
			paramSet := map[string]bool{}
			for _, n := range info.PathParams {
				paramSet[n] = true
			}
			for _, n := range info.QueryParams {
				paramSet[n] = true
			}

			body := map[string]any{}
			for k, v := range args {
				if !paramSet[k] {
					body[k] = v
				}
			}
			if len(body) > 0 {
				bodyBytes, err := json.Marshal(body)
				if err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("failed to marshal request body: %v", err)), nil
				}
				bodyReader = bytes.NewReader(bodyBytes)
			}
		}

		httpReq, err := http.NewRequestWithContext(ctx, info.Method, fullURL, bodyReader) //nolint:gosec // G704: baseURL is JAS_HOSTNAME, set by the operator running this process, not by the caller
		if err != nil {
			return nil, fmt.Errorf("failed to create HTTP request: %w", err)
		}

		// HTTP transport mode: forward auth headers from the incoming MCP request
		if headers, ok := ctx.Value(ctxForwardHeaders).(http.Header); ok {
			for _, name := range forwardedHeaders {
				if v := headers.Get(name); v != "" {
					httpReq.Header.Set(name, v)
				}
			}
		} else {
			// Stdio transport mode: use stored tokens from disk
			currentTokens := tokens
			if freshTokens, tokenErr := loadTokenConfig(); tokenErr == nil {
				currentTokens = freshTokens
			}
			if currentTokens.AccessToken != "" {
				httpReq.Header.Set("Authorization", "Bearer "+currentTokens.AccessToken)
			}
			if currentTokens.IDToken != "" {
				httpReq.Header.Set("X-Id-Token", currentTokens.IDToken)
			}
			if os.Getenv("JAS_ADMIN") == "true" {
				httpReq.Header.Set("X-Admin-Mode", "true")
			}
			if role := os.Getenv("JAS_ASSUME_ROLE"); role != "" {
				httpReq.Header.Set("X-Assume-Role", role)
			}
		}

		if info.HasBody && bodyReader != nil {
			httpReq.Header.Set("Content-Type", "application/json")
		}
		httpReq.Header.Set("X-Client-Type", "mcp")

		_, isHTTPMode := ctx.Value(ctxForwardHeaders).(http.Header)
		// fullURL embeds tool arguments, which come from the caller: quote it so a newline
		// cannot forge a log line.
		log.Printf("[tool-call] %s %q (http_mode=%v)", info.Method, fullURL, isHTTPMode) //nolint:gosec // G706: request-controlled values are %q-quoted above, so a newline cannot forge a log line
		statusCode, respBody, err := doRequest(client, httpReq, baseURL, isHTTPMode)
		if err != nil {
			log.Printf("[tool-call] ERROR: %v", err)
			return mcp.NewToolResultError(fmt.Sprintf("API request failed: %v", err)), nil
		}
		log.Printf("[tool-call] Response: %d (%d bytes)", statusCode, len(respBody)) //nolint:gosec // G706: request-controlled values are %q-quoted above, so a newline cannot forge a log line

		if statusCode == http.StatusNoContent {
			return mcp.NewToolResultText("Success (204 No Content)"), nil
		}

		if statusCode >= http.StatusBadRequest {
			return mcp.NewToolResultError(fmt.Sprintf("API error %d: %s", statusCode, string(respBody))), nil
		}

		// Pretty-print JSON responses
		var jsonData any
		if err := json.Unmarshal(respBody, &jsonData); err == nil {
			pretty, err := json.MarshalIndent(jsonData, "", "  ")
			if err == nil {
				return mcp.NewToolResultText(string(pretty)), nil
			}
		}

		return mcp.NewToolResultText(string(respBody)), nil
	}
}

// doRequest executes the HTTP request. In stdio mode, on a 401 response it triggers the
// browser login flow, refreshes tokens, and retries the request once.
// In HTTP mode, 401 is returned as-is (the client handles auth).
func doRequest(client *http.Client, req *http.Request, baseURL string, httpMode bool) (status int, body []byte, err error) {
	resp, err := client.Do(req) //nolint:gosec // G704: baseURL is JAS_HOSTNAME, set by the operator running this process, not by the caller
	if err != nil {
		return 0, nil, err
	}
	respBody, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return 0, nil, fmt.Errorf("reading response: %w", err)
	}

	// In HTTP mode, don't attempt browser re-login — return the status as-is
	if httpMode || resp.StatusCode != http.StatusUnauthorized {
		return resp.StatusCode, respBody, nil
	}

	// 401 in stdio mode — try a silent refresh first, only falling back to a full
	// interactive browser login if there's no refresh token cached or the provider
	// rejects it (expired/revoked).
	freshTokens, reauthErr := reauthenticateTokens(baseURL)
	if reauthErr != nil {
		log.Printf("Re-authentication failed: %v", reauthErr)
		return resp.StatusCode, respBody, nil
	}

	// Clone the original request for retry
	retryReq := req.Clone(req.Context())
	retryReq.Header.Set("Authorization", "Bearer "+freshTokens.AccessToken)
	retryReq.Header.Set("X-Id-Token", freshTokens.IDToken)

	// Re-create the body if the original had one
	if req.GetBody != nil {
		retryReq.Body, _ = req.GetBody()
	}

	retryResp, err := client.Do(retryReq) //nolint:gosec // G704: baseURL is JAS_HOSTNAME, set by the operator running this process, not by the caller
	if err != nil {
		return 0, nil, err
	}
	retryBody, err := io.ReadAll(retryResp.Body)
	_ = retryResp.Body.Close()
	if err != nil {
		return 0, nil, fmt.Errorf("reading retry response: %w", err)
	}

	return retryResp.StatusCode, retryBody, nil
}

// reauthenticateTokens tries a silent refresh first — using whatever refresh token
// is cached on disk — and only falls back to a full interactive browser login if
// there's no refresh token cached or the provider rejects it (expired/revoked).
func reauthenticateTokens(baseURL string) (*tokenConfig, error) {
	if cached, err := loadTokenConfig(); err == nil && cached.RefreshToken != "" {
		if fresh, refreshErr := refreshFunc(baseURL, cached.RefreshToken); refreshErr == nil {
			return fresh, nil
		}
	}

	log.Printf("Got 401 Unauthorized. Starting browser login...")
	return loginFunc(baseURL)
}
