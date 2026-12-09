package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

// MockHelmChartService implements service.HelmChartServiceInterface for testing.
type MockHelmChartService struct {
	GetValuesSchemaFunc func(ctx context.Context, repoURL, chartName, version string) ([]byte, error)
}

func (m *MockHelmChartService) GetValuesSchema(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
	if m.GetValuesSchemaFunc != nil {
		return m.GetValuesSchemaFunc(ctx, repoURL, chartName, version)
	}
	return nil, errors.New("not implemented")
}

func (m *MockHelmChartService) GetDefaultValues(_ context.Context, _, _, _ string) ([]byte, error) {
	return nil, nil
}

func TestGetChartSchema(t *testing.T) {
	tests := []struct {
		name             string
		queryParams      string
		mockSetup        func(*MockHelmChartService)
		wantStatus       int
		wantBodyContains string
		wantContentType  string
	}{
		{
			name:        "successful schema fetch",
			queryParams: "repo=https://example.com/charts&chart=my-chart&version=1.0.0",
			mockSetup: func(m *MockHelmChartService) {
				m.GetValuesSchemaFunc = func(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
					if repoURL != "https://example.com/charts" {
						t.Errorf("unexpected repoURL: %s", repoURL)
					}
					if chartName != "my-chart" {
						t.Errorf("unexpected chartName: %s", chartName)
					}
					if version != "1.0.0" {
						t.Errorf("unexpected version: %s", version)
					}
					return []byte(`{"type":"object","properties":{"key":{"type":"string"}}}`), nil
				}
			},
			wantStatus:       http.StatusOK,
			wantBodyContains: `"type":"object"`,
			wantContentType:  "application/schema+json",
		},
		{
			name:        "successful schema fetch without version",
			queryParams: "repo=https://example.com/charts&chart=my-chart",
			mockSetup: func(m *MockHelmChartService) {
				m.GetValuesSchemaFunc = func(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
					if version != "" {
						t.Errorf("expected empty version, got: %s", version)
					}
					return []byte(`{"type":"object"}`), nil
				}
			},
			wantStatus:       http.StatusOK,
			wantBodyContains: `"type":"object"`,
			wantContentType:  "application/schema+json",
		},
		{
			name:             "missing repo parameter",
			queryParams:      "chart=my-chart&version=1.0.0",
			mockSetup:        func(m *MockHelmChartService) {},
			wantStatus:       http.StatusBadRequest,
			wantBodyContains: "repo query parameter is required",
		},
		{
			name:             "missing chart parameter",
			queryParams:      "repo=https://example.com/charts&version=1.0.0",
			mockSetup:        func(m *MockHelmChartService) {},
			wantStatus:       http.StatusBadRequest,
			wantBodyContains: "chart query parameter is required",
		},
		{
			name:             "missing both parameters",
			queryParams:      "",
			mockSetup:        func(m *MockHelmChartService) {},
			wantStatus:       http.StatusBadRequest,
			wantBodyContains: "repo query parameter is required",
		},
		{
			name:        "chart not found",
			queryParams: "repo=https://example.com/charts&chart=nonexistent",
			mockSetup: func(m *MockHelmChartService) {
				m.GetValuesSchemaFunc = func(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
					return nil, &service.HelmChartError{
						Code:    http.StatusNotFound,
						Message: `chart "nonexistent" not found in repository https://example.com/charts`,
					}
				}
			},
			wantStatus:       http.StatusNotFound,
			wantBodyContains: "not found",
		},
		{
			name:        "forbidden repo",
			queryParams: "repo=https://evil.com/charts&chart=my-chart",
			mockSetup: func(m *MockHelmChartService) {
				m.GetValuesSchemaFunc = func(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
					return nil, &service.HelmChartError{
						Code:    http.StatusForbidden,
						Message: "repository https://evil.com/charts is not in the allowed list",
					}
				}
			},
			wantStatus:       http.StatusForbidden,
			wantBodyContains: "not in the allowed list",
		},
		{
			name:        "non-HTTPS repo",
			queryParams: "repo=http://example.com/charts&chart=my-chart",
			mockSetup: func(m *MockHelmChartService) {
				m.GetValuesSchemaFunc = func(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
					return nil, &service.HelmChartError{
						Code:    http.StatusBadRequest,
						Message: "repository URL must use HTTPS",
					}
				}
			},
			wantStatus:       http.StatusBadRequest,
			wantBodyContains: "HTTPS",
		},
		{
			name:        "upstream fetch error",
			queryParams: "repo=https://example.com/charts&chart=my-chart",
			mockSetup: func(m *MockHelmChartService) {
				m.GetValuesSchemaFunc = func(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
					return nil, &service.HelmChartError{
						Code:    http.StatusBadGateway,
						Message: "failed to fetch index from https://example.com/charts/index.yaml",
					}
				}
			},
			wantStatus:       http.StatusBadGateway,
			wantBodyContains: "failed to fetch",
		},
		{
			name:        "internal service error",
			queryParams: "repo=https://example.com/charts&chart=my-chart",
			mockSetup: func(m *MockHelmChartService) {
				m.GetValuesSchemaFunc = func(ctx context.Context, repoURL, chartName, version string) ([]byte, error) {
					return nil, errors.New("unexpected internal error")
				}
			},
			wantStatus:       http.StatusInternalServerError,
			wantBodyContains: "failed to get chart schema",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockSvc := &MockHelmChartService{}
			tt.mockSetup(mockSvc)

			handler := NewHelmChartHandler(mockSvc)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/helm/chart-schema?"+tt.queryParams, http.NoBody)
			w := httptest.NewRecorder()

			handler.GetChartSchema(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("GetChartSchema() status = %d, want %d", w.Code, tt.wantStatus)
			}

			body := w.Body.String()
			if tt.wantBodyContains != "" && !strings.Contains(body, tt.wantBodyContains) {
				t.Errorf("GetChartSchema() body = %q, want to contain %q", body, tt.wantBodyContains)
			}

			if tt.wantContentType != "" && w.Header().Get("Content-Type") != tt.wantContentType {
				t.Errorf("GetChartSchema() Content-Type = %q, want %q", w.Header().Get("Content-Type"), tt.wantContentType)
			}
		})
	}
}
