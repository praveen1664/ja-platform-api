package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// newTestMetrics returns a Metrics backed by an isolated registry, safe for parallel tests.
func newTestMetrics(t *testing.T) (*Metrics, *prometheus.Registry) {
	t.Helper()
	reg := prometheus.NewRegistry()
	return NewMetrics(reg), reg
}

func TestClientTypeFromRequest(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{"web", "web", "web"},
		{"cli", "cli", "cli"},
		{"mcp", "mcp", "mcp"},
		{"absent", "", "unknown"},
		{"unrecognised", "curl/7.x", "unknown"},
		{"uppercase_rejected", "CLI", "unknown"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
			if tc.header != "" {
				r.Header.Set("X-Client-Type", tc.header)
			}
			if got := clientTypeFromRequest(r); got != tc.want {
				t.Errorf("clientTypeFromRequest() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNormalizePattern(t *testing.T) {
	tests := []struct {
		pattern string
		want    string
	}{
		{"GET /api/v1/projects/{id}", "/api/v1/projects/{id}"},
		{"POST /api/v1/k8s/apps", "/api/v1/k8s/apps"},
		{"/api/v1/projects", "/api/v1/projects"},
		{"", "unmatched"},
	}
	for _, tc := range tests {
		if got := normalizePattern(tc.pattern); got != tc.want {
			t.Errorf("normalizePattern(%q) = %q, want %q", tc.pattern, got, tc.want)
		}
	}
}

func TestMetrics_Handler_counterAndHistogram(t *testing.T) {
	m, reg := newTestMetrics(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := m.Handler(mux, mux)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody)
	req.Header.Set("X-Client-Type", "cli")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	wantLabels := prometheus.Labels{
		"method": "GET", "path": "/api/v1/projects", "status": "200",
		"client_type": "cli", "cluster": "", "project_id": "", "provider": "",
	}

	counter, err := m.requestsTotal.GetMetricWith(wantLabels)
	if err != nil {
		t.Fatalf("GetMetricWith counter: %v", err)
	}
	if got := testutil.ToFloat64(counter); got != 1.0 {
		t.Errorf("requestsTotal = %v, want 1.0", got)
	}

	// testutil.ToFloat64 does not support histograms; gather and inspect sample count.
	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	var histCount uint64
	for _, f := range families {
		if f.GetName() != "jas_api_request_duration_seconds" {
			continue
		}
		for _, met := range f.GetMetric() {
			if h := met.GetHistogram(); h != nil {
				histCount += h.GetSampleCount()
			}
		}
	}
	if histCount != 1 {
		t.Errorf("requestDuration sample count = %d, want 1", histCount)
	}
}

func TestMetrics_Handler_pathNormalization(t *testing.T) {
	m, reg := newTestMetrics(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := m.Handler(mux, mux)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/my-project", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	// Template path must be recorded
	counter, err := m.requestsTotal.GetMetricWith(prometheus.Labels{
		"method": "GET", "path": "/api/v1/projects/{id}", "status": "200",
		"client_type": "unknown", "cluster": "", "project_id": "", "provider": "",
	})
	if err != nil {
		t.Fatalf("GetMetricWith: %v", err)
	}
	if got := testutil.ToFloat64(counter); got != 1.0 {
		t.Errorf("counter for template path = %v, want 1.0", got)
	}

	// Raw path must NOT appear as any label value
	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	for _, f := range families {
		if f.GetName() != "jas_api_requests_total" {
			continue
		}
		for _, metric := range f.GetMetric() {
			for _, lp := range metric.GetLabel() {
				if lp.GetName() == "path" && lp.GetValue() == "/api/v1/projects/my-project" {
					t.Errorf("raw path must not appear as label, got: %s", lp.GetValue())
				}
			}
		}
	}
}

func TestMetrics_Handler_authRejectionNotCounted(t *testing.T) {
	m, reg := newTestMetrics(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	metricsHandler := m.Handler(mux, mux)

	// Simulated Auth middleware: rejects when Authorization header is absent.
	authHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		metricsHandler.ServeHTTP(w, r)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", http.NoBody) // no auth
	authHandler.ServeHTTP(httptest.NewRecorder(), req)

	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	for _, f := range families {
		if f.GetName() == "jas_api_requests_total" && len(f.GetMetric()) > 0 {
			t.Errorf("expected no counter increments for auth-rejected request, got %d metric(s)", len(f.GetMetric()))
		}
	}
}

func TestMetrics_Handler_statusCapture(t *testing.T) {
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		wantStatus string
	}{
		{
			"explicit 404",
			func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) },
			"404",
		},
		{
			"implicit 200",
			func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) },
			"200",
		},
		{
			"explicit 500",
			func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
			"500",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := newTestMetrics(t)
			mux := http.NewServeMux()
			mux.HandleFunc("GET /test", tc.handler)

			handler := m.Handler(mux, mux)
			req := httptest.NewRequest(http.MethodGet, "/test", http.NoBody)
			handler.ServeHTTP(httptest.NewRecorder(), req)

			counter, err := m.requestsTotal.GetMetricWith(prometheus.Labels{
				"method": "GET", "path": "/test", "status": tc.wantStatus,
				"client_type": "unknown", "cluster": "", "project_id": "", "provider": "",
			})
			if err != nil {
				t.Fatalf("GetMetricWith: %v", err)
			}
			if got := testutil.ToFloat64(counter); got != 1.0 {
				t.Errorf("counter for status %s = %v, want 1.0", tc.wantStatus, got)
			}
		})
	}
}

func TestMetrics_Handler_unmatchedPath(t *testing.T) {
	m, _ := newTestMetrics(t)
	mux := http.NewServeMux()
	// No routes registered — every request is unmatched.
	handler := m.Handler(mux, mux)
	req := httptest.NewRequest(http.MethodGet, "/does-not-exist", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	counter, err := m.requestsTotal.GetMetricWith(prometheus.Labels{
		"method": "GET", "path": "unmatched", "status": "404",
		"client_type": "unknown", "cluster": "", "project_id": "", "provider": "",
	})
	if err != nil {
		t.Fatalf("GetMetricWith: %v", err)
	}
	if got := testutil.ToFloat64(counter); got != 1.0 {
		t.Errorf("counter for unmatched path = %v, want 1.0", got)
	}
}

func TestMetrics_Handler_dimensionLabels(t *testing.T) {
	m, _ := newTestMetrics(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/k8s/apps", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := m.Handler(mux, mux)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/k8s/apps?cluster=ovh-1&project_id=my-proj&provider=aws", http.NoBody)
	req.Header.Set("X-Client-Type", "mcp")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	counter, err := m.requestsTotal.GetMetricWith(prometheus.Labels{
		"method": "GET", "path": "/api/v1/k8s/apps", "status": "200",
		"client_type": "mcp", "cluster": "ovh-1", "project_id": "my-proj", "provider": "aws",
	})
	if err != nil {
		t.Fatalf("GetMetricWith: %v", err)
	}
	if got := testutil.ToFloat64(counter); got != 1.0 {
		t.Errorf("counter = %v, want 1.0", got)
	}
}
