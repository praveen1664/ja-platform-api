package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/justadvancetechnology/ja-platform-api/internal/auth"
)

// Shell completion runs while the user waits at a prompt, so both bounds are tight.
const (
	completionClientTimeout  = 8 * time.Second
	completionRequestTimeout = 5 * time.Second
)

// completionClient is a timeout-bounded HTTP client for tab-completion requests.
// Some endpoints (e.g., file listing) require multiple sequential GitHub API calls,
// so the timeout must be generous enough to accommodate that.
var completionClient = &http.Client{Timeout: completionClientTimeout}

// ExecuteCompletion fetches completion values from the API using a schema directive.
// currentFlag is the flag being completed; toComplete is the partial value typed so far.
// These are needed because Cobra doesn't set the flag's value during completion —
// cmd.Flags().GetString() returns empty for the flag being completed.
func ExecuteCompletion(directive *CompletionDirective, cmd *cobra.Command, hostname, scheme, currentFlag, toComplete string) ([]string, error) {
	// Build URL with query params forwarded from flags
	endpoint := directive.Endpoint
	params := url.Values{}
	for queryParam, flagName := range directive.Params {
		var val string
		if flagName == currentFlag && toComplete != "" {
			// Use the parent directory of toComplete for path-like completions.
			// E.g., "/ap" → "/", "/apps/ar" → "/apps/" — the API lists folders
			// at the parent, and Cobra filters by prefix.
			if idx := strings.LastIndex(toComplete, "/"); idx >= 0 {
				val = toComplete[:idx+1]
			} else {
				val = toComplete
			}
		} else {
			val, _ = cmd.Flags().GetString(flagName)
		}
		if val != "" {
			params.Set(queryParam, val)
		}
	}
	path := endpoint
	if len(params) > 0 {
		path += "?" + params.Encode()
	}

	// Fetch from API
	body, err := completionGet(hostname, scheme, path)
	if err != nil {
		return nil, err
	}

	// Parse JSON response
	var raw interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}

	// Navigate to the target node
	node := navigateJSON(raw, directive.Path)
	if node == nil {
		cobra.CompDebugln(fmt.Sprintf("completion: path %q not found in response", directive.Path), true)
		return nil, fmt.Errorf("path %q not found in response", directive.Path)
	}

	// Extract values based on mode
	if directive.Field != "" {
		return extractArrayField(node, directive.Field)
	}
	if directive.MapKey != "" {
		return extractMapValues(node, directive.MapKey, cmd)
	}

	// Fallback: try as string array
	if arr, ok := node.([]interface{}); ok {
		var values []string
		for _, item := range arr {
			if s, ok := item.(string); ok {
				values = append(values, s)
			}
		}
		return values, nil
	}

	return nil, fmt.Errorf("unsupported response shape at path %q", directive.Path)
}

// navigateJSON traverses a dot-separated path in parsed JSON data.
func navigateJSON(data interface{}, path string) interface{} {
	if path == "" {
		return data
	}
	parts := strings.Split(path, ".")
	current := data
	for _, part := range parts {
		m, ok := current.(map[string]interface{})
		if !ok {
			return nil
		}
		current = m[part]
	}
	return current
}

// extractArrayField iterates an array of objects and plucks a string field, deduplicating.
func extractArrayField(node interface{}, field string) ([]string, error) {
	arr, ok := node.([]interface{})
	if !ok {
		return nil, fmt.Errorf("expected array, got %T", node)
	}
	seen := map[string]bool{}
	var values []string
	for _, item := range arr {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if v, ok := m[field]; ok {
			s := fmt.Sprintf("%v", v)
			if !seen[s] {
				seen[s] = true
				values = append(values, s)
			}
		}
	}
	return values, nil
}

// extractMapValues handles map-mode completion. If the MapKey flag is set,
// selects only that key's values; otherwise merges all values, deduplicating.
func extractMapValues(node interface{}, mapKeyFlag string, cmd *cobra.Command) ([]string, error) {
	m, ok := node.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("expected map, got %T", node)
	}

	selectedKey, _ := cmd.Flags().GetString(mapKeyFlag)

	seen := map[string]bool{}
	var values []string

	addValues := func(raw interface{}) {
		arr, ok := raw.([]interface{})
		if !ok {
			return
		}
		for _, item := range arr {
			s := fmt.Sprintf("%v", item)
			if !seen[s] {
				seen[s] = true
				values = append(values, s)
			}
		}
	}

	if selectedKey != "" {
		if v, ok := m[selectedKey]; ok {
			addValues(v)
		}
	} else {
		for _, v := range m {
			addValues(v)
		}
	}

	return values, nil
}

// completionGet makes an authenticated GET request for completion data.
// On 401 it triggers browser login and retries once, matching the regular CLI behavior.
func completionGet(hostname, scheme, path string) ([]byte, error) {
	apiBase := ResolveScheme(scheme, hostname) + "://" + hostname
	reqURL := apiBase + path

	body, status, err := doCompletionRequest(reqURL)
	if err != nil {
		return nil, err
	}
	if status == http.StatusOK {
		return body, nil
	}

	// Auto-login on 401, then retry once with fresh tokens
	if status == http.StatusUnauthorized {
		if loginErr := DoAPILogin(apiBase); loginErr != nil {
			return nil, fmt.Errorf("HTTP %d", status)
		}
		body, status, err = doCompletionRequest(reqURL)
		if err != nil {
			return nil, err
		}
		if status == http.StatusOK {
			return body, nil
		}
	}

	return nil, fmt.Errorf("HTTP %d", status)
}

// doCompletionRequest builds and executes a single authenticated GET request.
func doCompletionRequest(reqURL string) (body []byte, status int, err error) {
	// Shell completion runs while the user waits at a prompt: bounded tightly, because a
	// hung API here freezes their terminal rather than failing a command.
	ctx, cancel := context.WithTimeout(context.Background(), completionRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, http.NoBody)
	if err != nil {
		return nil, 0, err
	}

	tokens, err := auth.LoadTokenConfig()
	if err == nil {
		if tokens.AccessToken != "" {
			req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
		}
		if tokens.IDToken != "" {
			req.Header.Set("X-Id-Token", tokens.IDToken)
		}
	}
	req.Header.Set("X-Client-Type", "cli")

	resp, err := completionClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}
