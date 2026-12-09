package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// MockSyncClient mocks SyncClientInterface for tests.
type MockSyncClient struct {
	SyncAppFunc      func(ctx context.Context, appName string, prune, dryRun bool) (*SyncResult, error)
	GetAppStatusFunc func(ctx context.Context, appName string) (*AppStatus, error)
	ListAppsFunc     func(ctx context.Context, project string) ([]ArgoApp, error)
}

func (m *MockSyncClient) SyncApp(ctx context.Context, appName string, prune, dryRun bool) (*SyncResult, error) {
	if m.SyncAppFunc != nil {
		return m.SyncAppFunc(ctx, appName, prune, dryRun)
	}
	return &SyncResult{Status: "Synced", Revision: "abc123"}, nil
}

func (m *MockSyncClient) GetAppStatus(ctx context.Context, appName string) (*AppStatus, error) {
	if m.GetAppStatusFunc != nil {
		return m.GetAppStatusFunc(ctx, appName)
	}
	return &AppStatus{SyncStatus: "Synced", HealthStatus: "Healthy"}, nil
}

func (m *MockSyncClient) ListApps(ctx context.Context, project string) ([]ArgoApp, error) {
	if m.ListAppsFunc != nil {
		return m.ListAppsFunc(ctx, project)
	}
	return []ArgoApp{}, nil
}

func (m *MockSyncClient) GetManifests(_ context.Context, _ string) ([]RawManifest, error) {
	return nil, nil
}

// MockK8sConfigService mocks K8sConfigurationServiceInterface for deployment tests.
type MockK8sConfigService struct {
	ListAllFunc      func(ctx context.Context) ([]domain.K8sConfiguration, error)
	ListAllStaleFunc func(ctx context.Context) ([]domain.K8sConfiguration, error)
	ListByGroupFunc  func(ctx context.Context, group string) ([]domain.K8sConfiguration, error)
	GetByIDFunc      func(ctx context.Context, id string) (*domain.K8sConfiguration, error)
}

func (m *MockK8sConfigService) ListAll(ctx context.Context) ([]domain.K8sConfiguration, error) {
	if m.ListAllFunc != nil {
		return m.ListAllFunc(ctx)
	}
	return nil, nil
}

func (m *MockK8sConfigService) ListAllStale(ctx context.Context) ([]domain.K8sConfiguration, error) {
	if m.ListAllStaleFunc != nil {
		return m.ListAllStaleFunc(ctx)
	}
	// Default: delegate to ListAll (blocking behavior)
	return m.ListAll(ctx)
}

func (m *MockK8sConfigService) ListByGroup(ctx context.Context, group string) ([]domain.K8sConfiguration, error) {
	if m.ListByGroupFunc != nil {
		return m.ListByGroupFunc(ctx, group)
	}
	return nil, nil
}

func (m *MockK8sConfigService) GetByID(ctx context.Context, id string) (*domain.K8sConfiguration, error) {
	if m.GetByIDFunc != nil {
		return m.GetByIDFunc(ctx, id)
	}
	return nil, nil
}

func (m *MockK8sConfigService) GetByName(_ context.Context, _ string) (*domain.K8sConfiguration, error) {
	return nil, nil
}

func (m *MockK8sConfigService) GetApp(_ context.Context, _, _ string) (*domain.K8sApp, error) {
	return nil, nil
}

func loadDeployTestSchema(t *testing.T, name string) []byte {
	t.Helper()
	schema, err := os.ReadFile("../../schemas/" + name)
	if err != nil {
		t.Fatalf("Failed to read test schema %s: %v", name, err)
	}
	return schema
}

func TestDeploymentService_CreateApp_Validation(t *testing.T) {
	tests := []struct {
		name        string
		input       CreateAppInput
		wantErr     bool
		errContains string
	}{
		{
			name: "valid input",
			input: CreateAppInput{
				Cluster: "apps-dev-1", ProjectID: "ja-testing", AppName: "echo",
				ChartRepo: "https://charts.example.com", ChartName: "echo", ChartVersion: "1.0.0",
				Values: "replicaCount: 1",
			},
			wantErr: false,
		},
		{
			name: "missing cluster",
			input: CreateAppInput{
				ProjectID: "ja-testing", AppName: "echo",
				ChartRepo: "https://charts.example.com", ChartName: "echo", ChartVersion: "1.0.0",
			},
			wantErr: true, errContains: "cluster",
		},
		{
			name: "missing app_name",
			input: CreateAppInput{
				Cluster: "apps-dev-1", ProjectID: "ja-testing",
				ChartRepo: "https://charts.example.com", ChartName: "echo", ChartVersion: "1.0.0",
			},
			wantErr: true, errContains: "app_name",
		},
	}

	createSchema := loadDeployTestSchema(t, "create-app.request.schema.json")
	dummySchema := []byte(`{"type":"object"}`)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, err := NewDeploymentService(nil, nil, types.RepoRef{}, nil, nil, createSchema, dummySchema, dummySchema)
			if err != nil {
				t.Fatalf("NewDeploymentService() error = %v", err)
			}
			// Access the concrete type to call private validation method
			concrete := svc.(*DeploymentService)
			err = concrete.validateCreateInput(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateCreateInput() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && tt.errContains != "" && err != nil {
				if !strings.Contains(err.Error(), tt.errContains) {
					t.Errorf("error = %v, want containing %q", err, tt.errContains)
				}
			}
		})
	}
}

func TestDeploymentService_ListApps(t *testing.T) {
	mockConfigs := []domain.K8sConfiguration{
		{
			ID:    "ja-testing",
			Name:  "testing",
			Group: "ja",
			Apps: []domain.K8sApp{
				{Name: "echo", Cluster: "apps-dev-1", Provider: "aws"},
				{Name: "api", Cluster: "apps-dev-1", Provider: "aws"},
			},
		},
		{
			ID:    "alpha-platform",
			Name:  "platform",
			Group: "alpha",
			Apps: []domain.K8sApp{
				{Name: "web", Cluster: "apps-prod-1", Provider: "aws"},
			},
		},
	}

	tests := []struct {
		name      string
		input     ListAppsInput
		wantTotal int
	}{
		{name: "list all apps", input: ListAppsInput{}, wantTotal: 3},
		{name: "filter by group", input: ListAppsInput{Group: "ja"}, wantTotal: 2},
		{name: "filter by cluster", input: ListAppsInput{Cluster: "apps-prod-1"}, wantTotal: 1},
		{name: "filter by project_id", input: ListAppsInput{ProjectID: "ja-testing"}, wantTotal: 2},
		{name: "filter by provider", input: ListAppsInput{Provider: "ovh"}, wantTotal: 0},
		{name: "combined filters", input: ListAppsInput{Group: "ja", Cluster: "apps-dev-1"}, wantTotal: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockK8sConfigService{
				ListAllStaleFunc: func(ctx context.Context) ([]domain.K8sConfiguration, error) {
					return mockConfigs, nil
				},
			}

			svc := &DeploymentService{
				k8sConfigSvc: mock,
				logger:       log.With().Str("service", "deployment_test").Logger(),
			}

			output, err := svc.ListApps(context.Background(), tt.input)
			if err != nil {
				t.Fatalf("ListApps() error = %v", err)
			}
			if output.Total != tt.wantTotal {
				t.Errorf("ListApps() total = %d, want %d", output.Total, tt.wantTotal)
			}
			if len(output.Apps) != tt.wantTotal {
				t.Errorf("ListApps() len(apps) = %d, want %d", len(output.Apps), tt.wantTotal)
			}
		})
	}
}

func TestDeploymentService_CreateApp_ProjectNotFound(t *testing.T) {
	createSchema := loadDeployTestSchema(t, "create-app.request.schema.json")
	dummySchema := []byte(`{"type":"object"}`)

	mock := &MockK8sConfigService{
		GetByIDFunc: func(ctx context.Context, id string) (*domain.K8sConfiguration, error) {
			return nil, fmt.Errorf("not found: %s", id)
		},
	}

	svc, err := NewDeploymentService(nil, mock, types.RepoRef{Owner: "test", Repo: "test"}, nil, nil, createSchema, dummySchema, dummySchema)
	if err != nil {
		t.Fatalf("NewDeploymentService() error = %v", err)
	}

	_, err = svc.CreateApp(context.Background(), CreateAppInput{
		Cluster: "apps-dev-1", ProjectID: "nonexistent-project", AppName: "echo",
		ChartRepo: "https://charts.example.com", ChartName: "echo", ChartVersion: "1.0.0",
	})
	if err == nil {
		t.Fatal("expected error for nonexistent project, got nil")
	}
	if !strings.Contains(err.Error(), "project") {
		t.Errorf("error = %v, want containing 'project'", err)
	}
}

func TestDeploymentService_SyncApp(t *testing.T) {
	tests := []struct {
		name            string
		input           SyncAppInput
		syncResult      *SyncResult
		syncErr         error
		listApps        []ArgoApp
		wantErr         bool
		wantStatus      string
		wantArgoAppName string // non-empty: assert the name passed to SyncApp
	}{
		{
			name: "successful sync with explicit argo_app_name",
			input: SyncAppInput{
				Provider: "aws", Cluster: "apps-dev-1", ProjectID: "ja-testing",
				AppName: "echo", ArgoAppName: "apps-dev-1-jatproj81-echo",
			},
			syncResult: &SyncResult{Status: "Synced", Revision: "abc123"},
			wantStatus: "synced",
		},
		{
			name: "successful sync with app name discovery",
			input: SyncAppInput{
				Provider: "aws", Cluster: "apps-dev-1", ProjectID: "ja-testing",
				AppName: "echo",
			},
			listApps: []ArgoApp{
				{Name: "apps-dev-1-jatproj81-echo", Cluster: "eks-jatproj81-apps-dev-euwe1-1"},
				{Name: "apps-dev-1-jatproj81-api", Cluster: "eks-jatproj81-apps-dev-euwe1-1"},
			},
			syncResult:      &SyncResult{Status: "Synced", Revision: "def456"},
			wantStatus:      "synced",
			wantArgoAppName: "apps-dev-1-jatproj81-echo",
		},
		{
			name: "sync with prune",
			input: SyncAppInput{
				Provider: "aws", Cluster: "apps-dev-1", ProjectID: "ja-testing",
				AppName: "echo", ArgoAppName: "explicit-name", Prune: true,
			},
			syncResult: &SyncResult{Status: "Synced", Revision: "ghi789"},
			wantStatus: "synced",
		},
		{
			name: "sync failure",
			input: SyncAppInput{
				Provider: "aws", Cluster: "apps-dev-1", ProjectID: "ja-testing",
				AppName: "echo", ArgoAppName: "explicit-name",
			},
			syncErr: errors.New("sync failed (status 404): application not found"),
			wantErr: true,
		},
	}

	syncSchema := loadDeployTestSchema(t, "sync-app.request.schema.json")
	dummySchema := []byte(`{"type":"object"}`)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calledArgoAppName string
			mockSync := &MockSyncClient{
				SyncAppFunc: func(ctx context.Context, appName string, prune, dryRun bool) (*SyncResult, error) {
					calledArgoAppName = appName
					if tt.syncErr != nil {
						return nil, tt.syncErr
					}
					return tt.syncResult, nil
				},
				ListAppsFunc: func(ctx context.Context, project string) ([]ArgoApp, error) {
					return tt.listApps, nil
				},
			}

			// Default provider is "aws" when input.Provider is empty
			syncClients := map[string]SyncClientInterface{"aws": mockSync}
			svc, err := NewDeploymentService(nil, nil, types.RepoRef{}, syncClients, nil, dummySchema, dummySchema, syncSchema)
			if err != nil {
				t.Fatalf("NewDeploymentService() error = %v", err)
			}

			output, err := svc.SyncApp(context.Background(), tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("SyncApp() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && output.Status != tt.wantStatus {
				t.Errorf("SyncApp() status = %q, want %q", output.Status, tt.wantStatus)
			}
			if tt.wantArgoAppName != "" && calledArgoAppName != tt.wantArgoAppName {
				t.Errorf("SyncApp() called with argo app name %q, want %q", calledArgoAppName, tt.wantArgoAppName)
			}
		})
	}
}

func TestArgoDestinationName(t *testing.T) {
	tests := []struct {
		provider string
		cluster  string
		want     string
	}{
		// AWS clusters
		{"aws", "apps-dev-1", "eks-jatproj81-apps-dev-euwe1-1"},
		{"aws", "apps-staging-1", "eks-jatproj81-apps-staging-euwe1-1"},
		{"aws", "apps-prod-1", "eks-jatproj81-apps-prod-euwe1-1"},
		{"aws", "tools-prod-1", "in-cluster"},
		// OVH clusters
		{"ovh", "apps-dev-1", "ovh-jatproj81-apps-dev-fr-1"},
		{"ovh", "apps-staging-1", "ovh-jatproj81-apps-staging-fr-1"},
		{"ovh", "apps-prod-1", "ovh-jatproj81-apps-prod-fr-1"},
		// Unknown cluster falls through unchanged
		{"aws", "unknown-cluster-x", "unknown-cluster-x"},
	}

	for _, tt := range tests {
		t.Run(tt.provider+"/"+tt.cluster, func(t *testing.T) {
			got := ArgoDestinationName(tt.provider, tt.cluster)
			if got != tt.want {
				t.Errorf("ArgoDestinationName(%q, %q) = %q, want %q", tt.provider, tt.cluster, got, tt.want)
			}
		})
	}
}

func TestFindArgoApp(t *testing.T) {
	apps := []ArgoApp{
		{Name: "apps-dev-1-jatproj81-echo", Cluster: "eks-jatproj81-apps-dev-euwe1-1"},
		{Name: "apps-dev-1-jatproj81-api", Cluster: "eks-jatproj81-apps-dev-euwe1-1"},
		{Name: "apps-stg-1-jatproj81-echo", Cluster: "eks-jatproj81-apps-staging-euwe1-1"},
	}

	t.Run("exact match on correct cluster", func(t *testing.T) {
		got, err := findArgoApp(apps, "eks-jatproj81-apps-dev-euwe1-1", "echo")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "apps-dev-1-jatproj81-echo" {
			t.Errorf("got %q, want apps-dev-1-jatproj81-echo", got)
		}
	})

	t.Run("not found on this cluster but exists on another — hint includes other cluster", func(t *testing.T) {
		_, err := findArgoApp(apps, "eks-jatproj81-apps-prod-euwe1-1", "echo")
		if err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(err.Error(), "check --cluster") {
			t.Errorf("expected hint about --cluster, got: %v", err)
		}
		if !strings.Contains(err.Error(), "eks-jatproj81-apps-dev-euwe1-1") {
			t.Errorf("expected hint to name the cluster where echo was found, got: %v", err)
		}
	})

	t.Run("ambiguous — multiple matches on same cluster", func(t *testing.T) {
		dupeApps := []ArgoApp{
			{Name: "apps-dev-1-proj01-echo", Cluster: "eks-jatproj81-apps-dev-euwe1-1"},
			{Name: "apps-dev-1-proj02-echo", Cluster: "eks-jatproj81-apps-dev-euwe1-1"},
		}
		_, err := findArgoApp(dupeApps, "eks-jatproj81-apps-dev-euwe1-1", "echo")
		if err == nil {
			t.Fatal("expected error for ambiguous match")
		}
		if !strings.Contains(err.Error(), "ambiguous:") {
			t.Errorf("expected 'ambiguous:' in error, got: %v", err)
		}
	})

	t.Run("not found anywhere", func(t *testing.T) {
		_, err := findArgoApp(apps, "eks-jatproj81-apps-dev-euwe1-1", "nonexistent")
		if err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(err.Error(), "no application found matching") {
			t.Errorf("unexpected error message: %v", err)
		}
	})

	t.Run("not found anywhere returns ArgoAppNotFoundError (maps to 404)", func(t *testing.T) {
		_, err := findArgoApp(apps, "eks-jatproj81-apps-dev-euwe1-1", "nonexistent")
		var notFound *types.ArgoAppNotFoundError
		if !errors.As(err, &notFound) {
			t.Errorf("expected ArgoAppNotFoundError, got %T: %v", err, err)
		}
	})

	t.Run("wrong-cluster and ambiguous are NOT ArgoAppNotFoundError (stay 400)", func(t *testing.T) {
		_, wrongCluster := findArgoApp(apps, "eks-jatproj81-apps-prod-euwe1-1", "echo")
		var nf1 *types.ArgoAppNotFoundError
		if errors.As(wrongCluster, &nf1) {
			t.Errorf("wrong-cluster error must not be ArgoAppNotFoundError, got: %v", wrongCluster)
		}

		dupeApps := []ArgoApp{
			{Name: "apps-dev-1-proj01-echo", Cluster: "eks-jatproj81-apps-dev-euwe1-1"},
			{Name: "apps-dev-1-proj02-echo", Cluster: "eks-jatproj81-apps-dev-euwe1-1"},
		}
		_, ambiguous := findArgoApp(dupeApps, "eks-jatproj81-apps-dev-euwe1-1", "echo")
		var nf2 *types.ArgoAppNotFoundError
		if errors.As(ambiguous, &nf2) {
			t.Errorf("ambiguous error must not be ArgoAppNotFoundError, got: %v", ambiguous)
		}
	})
}
