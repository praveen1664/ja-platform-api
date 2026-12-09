// Package main implements the JAS MCP server: an OpenAPI-to-MCP bridge that turns
// every JAS API operation into a tool at startup.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/mark3labs/mcp-go/server"
)

// Timeouts and buffer sizes for the MCP HTTP transport. Named here rather than inline so
// they are tunable in one place and visible next to each other.
const (
	specFetchTimeout  = 15 * time.Second
	apiClientTimeout  = 30 * time.Second
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 60 * time.Second
	writeTimeout      = 120 * time.Second
	idleTimeout       = 120 * time.Second
	bodyBufferSize    = 64 * 1024
	readChunkSize     = 4096
)

var version = "dev"

const (
	defaultHostname = "ja-hosting-api.aws.prod-justadvancetechnology.xyz"
	specPath        = "/openapi.yaml"
)

// Spec-load retry tuning for HTTP transport mode. The MCP server starts
// alongside the API in docker-compose; on a host/daemon restart it can come
// up before the API is accepting connections. Retry on connection-level
// errors so the server self-heals instead of exiting on the startup race.
const (
	specLoadAttempts   = 12
	specLoadBackoff    = 1 * time.Second
	specLoadMaxBackoff = 5 * time.Second
)

func main() {
	log.SetOutput(os.Stderr)

	hostname := os.Getenv("JAS_HOSTNAME")
	if hostname == "" {
		hostname = defaultHostname
	}

	baseURL := resolveBaseURL(hostname)
	specURL := baseURL + specPath
	transport := os.Getenv("MCP_TRANSPORT") // "http" or "" (default: stdio)

	log.Printf("JAS MCP server %s (API: %q, transport: %s)", version, baseURL, transportName(transport)) //nolint:gosec // G706: request-controlled values are %q-quoted, so a newline cannot forge a log line

	// Load OpenAPI spec — auth method depends on transport mode
	doc, err := loadSpecForTransport(specURL, baseURL, transport)
	if err != nil {
		log.Fatalf("Failed to load OpenAPI spec: %v", err)
		return
	}

	client := &http.Client{Timeout: apiClientTimeout}

	// In HTTP mode, tokens are nil — auth comes from each request's context
	var tokens *tokenConfig
	if transport != "http" {
		tokens, _ = loadTokenConfig()
	}

	// Hide endpoints that should not be exposed as MCP tools.
	// k8s endpoints are raw GitOps file operations intended for frontend/admin use;
	// agents should use the higher-level /api/v1/deploy/apps/* surface instead.
	excludePaths := []string{
		"/api/v1/k8s", // raw GitOps file ops — frontend/admin only
	}
	// In HTTP mode (hosted agents), also exclude sensitive endpoints.
	if transport == "http" {
		excludePaths = append(excludePaths,
			"/api/v1/secrets", // secrets CRUD — CLI/web only
			"/api/v1/agent",   // agent config — internal only
			"/api/v1/rbac",    // RBAC policy — admin only
		)
	}

	tools := generateTools(doc, baseURL, tokens, client, excludePaths)

	mcpServer := server.NewMCPServer(
		"jas",
		version,
	)
	mcpServer.AddTools(tools...)
	log.Printf("Starting JAS MCP server with %d tools", len(tools))

	if transport == "http" {
		serveHTTP(mcpServer)
	} else {
		if err := server.ServeStdio(mcpServer); err != nil {
			log.Fatalf("Server error: %v", err)
			return
		}
	}
}

// serveHTTP starts the MCP server with Streamable HTTP transport.
// Auth headers from each request are injected into context via HTTPContextFunc,
// then forwarded to the JAS API by the tool handlers.
func serveHTTP(mcpServer *server.MCPServer) {
	port := os.Getenv("MCP_PORT")
	if port == "" {
		port = "8081"
	}

	mcpHandler := server.NewStreamableHTTPServer(mcpServer,
		server.WithStateLess(true),
		server.WithHTTPContextFunc(func(ctx context.Context, r *http.Request) context.Context {
			// %q on the request-controlled values: a newline in a path or header would
			// otherwise forge a second log line, which is how an audit trail stops being one.
			log.Printf("[mcp-http] %s %q (auth=%v, on_behalf_of=%q)", //nolint:gosec // G706: request-controlled values are %q-quoted, so a newline cannot forge a log line
				r.Method, r.URL.Path,
				r.Header.Get("Authorization") != "",
				r.Header.Get("X-On-Behalf-Of"))
			headers := make(http.Header)
			for _, name := range forwardedHeaders {
				if v := r.Header.Get(name); v != "" {
					headers.Set(name, v)
				}
			}
			return context.WithValue(ctx, ctxForwardHeaders, headers)
		}),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/mcp", mcpHandler)

	log.Printf("Listening on port %q", port) //nolint:gosec // G706: request-controlled values are %q-quoted, so a newline cannot forge a log line
	// http.ListenAndServe has no timeouts at all, so a single slow client can hold a
	// connection open indefinitely (Slowloris). Every phase is bounded here instead.
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("HTTP server error: %v", err)
		return
	}
}

// loadSpecForTransport loads the OpenAPI spec using the appropriate auth method.
func loadSpecForTransport(specURL, baseURL, transport string) (*openapi3.T, error) {
	if transport == "http" {
		return loadSpecWithServiceKey(specURL)
	}
	return loadSpecWithBrowserLogin(specURL, baseURL)
}

// loadSpecWithServiceKey fetches the spec using a service API key (for HTTP transport mode).
func loadSpecWithServiceKey(specURL string) (*openapi3.T, error) {
	serviceKey := os.Getenv("JAS_SERVICE_API_KEY")
	if serviceKey == "" {
		return nil, errors.New("JAS_SERVICE_API_KEY is required in HTTP transport mode")
	}

	tokens := &tokenConfig{
		AccessToken: serviceKey,
	}
	// Service-only auth (no impersonation) — spec is not user-scoped.
	// Retry on connection-level failures: on a host restart the API may not
	// be accepting connections yet when this server boots.
	return loadSpecWithRetry(
		func() (*openapi3.T, error) { return loadSpecWithHeaders(specURL, tokens, "") },
		specLoadAttempts, specLoadBackoff, specLoadMaxBackoff, time.Sleep,
	)
}

// loadSpecWithRetry calls load until it succeeds, the error is non-retryable,
// or attempts are exhausted. Only connection-level errors are retried; HTTP
// status and parse errors fail fast since retrying won't help. The sleep func
// is injected so tests can run without real backoff delays.
func loadSpecWithRetry(
	load func() (*openapi3.T, error),
	attempts int,
	backoff, maxBackoff time.Duration,
	sleep func(time.Duration),
) (*openapi3.T, error) {
	var lastErr error
	for i := range attempts {
		doc, err := load()
		if err == nil {
			return doc, nil
		}
		lastErr = err
		if !isRetryableConnError(err) {
			return nil, err
		}
		if i < attempts-1 {
			log.Printf("spec load attempt %d/%d failed (%v); retrying in %s", i+1, attempts, err, backoff)
			sleep(backoff)
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}
	return nil, fmt.Errorf("spec load failed after %d attempts: %w", attempts, lastErr)
}

// isRetryableConnError reports whether err is a transient connection-level
// failure worth retrying (the API not being ready yet), as opposed to an HTTP
// status or parse error that won't change on retry.
func isRetryableConnError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	msg := err.Error()
	for _, s := range []string{
		"connection refused",
		"connection reset",
		"no such host",
		"i/o timeout",
		"dial tcp",
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// loadSpecWithBrowserLogin fetches the spec using browser-based OIDC login (for stdio transport mode).
func loadSpecWithBrowserLogin(specURL, baseURL string) (*openapi3.T, error) {
	tokens, err := loadTokenConfig()
	if err != nil {
		log.Printf("No auth tokens found (%v). Starting browser login...", err)
		tokens, err = loginFunc(baseURL)
		if err != nil {
			return nil, fmt.Errorf("login failed: %w", err)
		}
	}

	doc, err := loadSpec(specURL, tokens)
	if err != nil {
		log.Printf("Failed to load spec (%v).", err)
		tokens, err = reauthenticateTokens(baseURL)
		if err != nil {
			return nil, fmt.Errorf("login failed: %w", err)
		}
		doc, err = loadSpec(specURL, tokens)
		if err != nil {
			return nil, fmt.Errorf("failed after re-login: %w", err)
		}
	}
	return doc, nil
}

// loadSpec fetches and parses an OpenAPI 3.0 spec from the given URL.
func loadSpec(specURL string, tokens *tokenConfig) (*openapi3.T, error) {
	return loadSpecWithHeaders(specURL, tokens, "")
}

// loadSpecWithHeaders fetches the spec with optional on-behalf-of header.
func loadSpecWithHeaders(specURL string, tokens *tokenConfig, onBehalfOf string) (*openapi3.T, error) {
	u, err := url.Parse(specURL)
	if err != nil {
		return nil, fmt.Errorf("invalid spec URL %q: %w", specURL, err)
	}

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true

	httpClient := &http.Client{Timeout: specFetchTimeout}
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, uri *url.URL) ([]byte, error) {
		// The resolver interface carries no context, so this call gets its own deadline
		// rather than none at all: an unbounded call to the OpenAPI spec fetch would hang a request.
		reqCtx, cancel := context.WithTimeout(context.Background(), specFetchTimeout)
		defer cancel()
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, uri.String(), http.NoBody)
		if reqErr != nil {
			return nil, reqErr
		}
		if tokens.AccessToken != "" {
			req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
		}
		if tokens.IDToken != "" {
			req.Header.Set("X-Id-Token", tokens.IDToken)
		}
		if onBehalfOf != "" {
			req.Header.Set("X-On-Behalf-Of", onBehalfOf)
		}
		resp, reqErr := httpClient.Do(req)
		if reqErr != nil {
			return nil, reqErr
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, uri.String())
		}
		body := make([]byte, 0, bodyBufferSize)
		buf := make([]byte, readChunkSize)
		for {
			n, reqErr := resp.Body.Read(buf)
			body = append(body, buf[:n]...)
			if reqErr != nil {
				break
			}
		}
		return body, nil
	}

	doc, err := loader.LoadFromURI(u)
	if err != nil {
		return nil, fmt.Errorf("failed to load OpenAPI spec: %w", err)
	}
	return doc, nil
}

func resolveBaseURL(hostname string) string {
	scheme := os.Getenv("JAS_SCHEME")
	if scheme == "" {
		host := strings.Split(hostname, ":")[0]
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			scheme = "http"
		} else {
			scheme = "https"
		}
	}
	return scheme + "://" + hostname
}

func transportName(t string) string {
	if t == "http" {
		return "http"
	}
	return "stdio"
}
