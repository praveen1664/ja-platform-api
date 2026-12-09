package service

import (
	"context"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// The sync client interface permits (nil, nil): a mock or a future implementation can
// return no result and no error. Before these guards the service dereferenced it and
// panicked, taking the request down instead of returning a 500 with a reason.

func newNilResultDeploymentService(t *testing.T, sync SyncClientInterface) DeploymentServiceInterface {
	t.Helper()
	schema := loadDeployTestSchema(t, "create-app.request.schema.json")
	dummy := []byte(`{"type":"object"}`)
	svc, err := NewDeploymentService(
		nil, nil, types.RepoRef{Owner: "test", Repo: "test"},
		map[string]SyncClientInterface{"aws": sync},
		nil, schema, dummy, dummy,
	)
	if err != nil {
		t.Fatalf("NewDeploymentService() error = %v", err)
	}
	return svc
}

func TestDeploymentService_Status_NilStatusIsAnError(t *testing.T) {
	sync := &MockSyncClient{
		GetAppStatusFunc: func(_ context.Context, _ string) (*AppStatus, error) {
			return nil, nil //nolint:nilnil // exercising exactly the (nil, nil) contract the guard defends
		},
		ListAppsFunc: func(_ context.Context, _ string) ([]ArgoApp, error) {
			// Cluster must be the ArgoCD destination name, which is what discovery matches on.
			return []ArgoApp{{
				Name:    "ja-testing-echo",
				Cluster: ArgoDestinationName("aws", "apps-dev-1"),
			}}, nil
		},
	}
	svc := newNilResultDeploymentService(t, sync)

	_, err := svc.Status(context.Background(), StatusInput{
		Provider: "aws", Cluster: "apps-dev-1", ProjectID: "ja-testing", AppName: "echo",
	})
	if err == nil {
		t.Fatal("Status() with a nil status and nil error returned no error, want one")
	}
	if !strings.Contains(err.Error(), "status") {
		t.Errorf("Status() error = %v, want it to mention the missing status", err)
	}
}

func TestDeploymentService_SyncApp_NilResultIsAnError(t *testing.T) {
	sync := &MockSyncClient{
		SyncAppFunc: func(_ context.Context, _ string, _, _ bool) (*SyncResult, error) {
			return nil, nil //nolint:nilnil // exercising exactly the (nil, nil) contract the guard defends
		},
	}
	svc := newNilResultDeploymentService(t, sync)

	_, err := svc.SyncApp(context.Background(), SyncAppInput{
		Provider: "aws", Cluster: "apps-dev-1", ProjectID: "ja-testing",
		AppName: "echo", ArgoAppName: "ja-testing-echo",
	})
	if err == nil {
		t.Fatal("SyncApp() with a nil result and nil error returned no error, want one")
	}
	if !strings.Contains(err.Error(), "sync result") {
		t.Errorf("SyncApp() error = %v, want it to mention the missing sync result", err)
	}
}
