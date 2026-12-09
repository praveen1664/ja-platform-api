package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds the Prometheus metrics for API request tracking.
type Metrics struct {
	requestsTotal   *prometheus.CounterVec
	requestDuration *prometheus.HistogramVec
}

// NewMetrics creates and registers jas_api_requests_total and
// jas_api_request_duration_seconds with the given registry.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		requestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "jas_api_requests_total",
			Help: "Total number of completed authenticated API requests.",
		}, []string{"method", "path", "status", "client_type", "cluster", "project_id", "provider"}),
		requestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "jas_api_request_duration_seconds",
			Help:    "Duration of authenticated API requests in seconds.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		}, []string{"method", "path", "status", "client_type", "cluster", "project_id", "provider"}),
	}
	reg.MustRegister(m.requestsTotal, m.requestDuration)
	return m
}

// Handler returns HTTP middleware that records Prometheus metrics for each request.
//
// mux must be the protectedMux that next dispatches to. It is queried via
// mux.Handler(r) for normalized path-pattern lookup before dispatch.
// http.ServeMux.Handler is a read-only operation after route registration and
// is safe to call concurrently.
func (m *Metrics) Handler(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Resolve the registered route pattern (e.g. "GET /api/v1/projects/{id}")
		// before dispatch. Stored in a local variable so both metrics share it.
		_, pattern := mux.Handler(r)
		path := normalizePattern(pattern)

		rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)

		labels := prometheus.Labels{
			"method":      r.Method,
			"path":        path,
			"status":      strconv.Itoa(rw.status),
			"client_type": clientTypeFromRequest(r),
			"cluster":     r.URL.Query().Get("cluster"),
			"project_id":  r.URL.Query().Get("project_id"),
			"provider":    r.URL.Query().Get("provider"),
		}
		m.requestsTotal.With(labels).Inc()
		m.requestDuration.With(labels).Observe(time.Since(start).Seconds())
	})
}

// MetricsHandler returns an http.Handler for the /metrics scrape endpoint.
// Pass prometheus.DefaultGatherer in production, or a *prometheus.Registry
// in tests for isolation.
func MetricsHandler(g prometheus.Gatherer) http.Handler {
	return promhttp.HandlerFor(g, promhttp.HandlerOpts{})
}

// normalizePattern strips the HTTP method prefix from a Go 1.22 ServeMux pattern.
//
//	"GET /api/v1/projects/{id}" → "/api/v1/projects/{id}"
//	"" (unmatched)              → "unmatched"
func normalizePattern(pattern string) string {
	if pattern == "" {
		return "unmatched"
	}
	if idx := strings.Index(pattern, " "); idx != -1 {
		return pattern[idx+1:]
	}
	return pattern
}

// clientTypeFromRequest extracts the X-Client-Type header value.
// Returns "unknown" for absent or unrecognised values.
// Valid values: "web", "cli", "mcp", "internal", "frontend", "slack",
// "linear", "agent".
func clientTypeFromRequest(r *http.Request) string {
	v := r.Header.Get("X-Client-Type")
	switch v {
	case "web", "cli", "mcp", "internal", "frontend", "slack", "linear", "agent":
		return v
	default:
		return "unknown"
	}
}
