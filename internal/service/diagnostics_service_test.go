package service

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// MockSyncClientForDiag mocks SyncClientInterface for diagnostics tests.
type MockSyncClientForDiag struct {
	ListAppsFunc     func(ctx context.Context, project string) ([]ArgoApp, error)
	GetManifestsFunc func(ctx context.Context, appName string) ([]RawManifest, error)
}

func (m *MockSyncClientForDiag) SyncApp(ctx context.Context, appName string, prune, dryRun bool) (*SyncResult, error) {
	return nil, nil
}

func (m *MockSyncClientForDiag) GetAppStatus(ctx context.Context, appName string) (*AppStatus, error) {
	return nil, nil
}

func (m *MockSyncClientForDiag) ListApps(ctx context.Context, project string) ([]ArgoApp, error) {
	return m.ListAppsFunc(ctx, project)
}

func (m *MockSyncClientForDiag) GetManifests(ctx context.Context, appName string) ([]RawManifest, error) {
	return m.GetManifestsFunc(ctx, appName)
}

// MockDiagnosticsProvider mocks DiagnosticsProviderInterface.
type MockDiagnosticsProvider struct {
	ListPodsFunc     func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error)
	ListContextsFunc func() []string
	GetEventsFunc    func(ctx context.Context, contextName, namespace, objectName, objectKind string) ([]EventInfo, error)
	DescribePodFunc  func(ctx context.Context, contextName, namespace, pod string) (*PodDetail, error)
	GetLogsFunc      func(ctx context.Context, contextName, namespace, pod, container string, follow bool, tailLines int64, since string, limitBytes int64) (io.ReadCloser, error)
}

func (m *MockDiagnosticsProvider) ListContexts() []string {
	if m.ListContextsFunc != nil {
		return m.ListContextsFunc()
	}
	return []string{"ovh-apps-dev-1"}
}

func (m *MockDiagnosticsProvider) ListPods(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
	return m.ListPodsFunc(ctx, contextName, namespace, labelSelector)
}

func (m *MockDiagnosticsProvider) GetEvents(ctx context.Context, contextName, namespace, objectName, objectKind string) ([]EventInfo, error) {
	return m.GetEventsFunc(ctx, contextName, namespace, objectName, objectKind)
}

func (m *MockDiagnosticsProvider) DescribePod(ctx context.Context, contextName, namespace, pod string) (*PodDetail, error) {
	return m.DescribePodFunc(ctx, contextName, namespace, pod)
}

func (m *MockDiagnosticsProvider) GetLogs(ctx context.Context, contextName, namespace, pod, container string, follow bool, tailLines int64, since string, limitBytes int64) (io.ReadCloser, error) {
	return m.GetLogsFunc(ctx, contextName, namespace, pod, container, follow, tailLines, since, limitBytes)
}

// newTestSyncClient returns a mock SyncClient that simulates a single Deployment manifest.
func newTestSyncClient() *MockSyncClientForDiag {
	return &MockSyncClientForDiag{
		ListAppsFunc: func(ctx context.Context, project string) ([]ArgoApp, error) {
			// Cluster is the ArgoCD spec.destination.name (translated from "apps-dev-1" via ArgoDestinationName)
			return []ArgoApp{{Name: "apps-dev-1-jatst01-echo", Cluster: "eks-jatproj81-apps-dev-euwe1-1"}}, nil
		},
		GetManifestsFunc: func(ctx context.Context, appName string) ([]RawManifest, error) {
			return []RawManifest{
				{
					Kind:      "Deployment",
					Name:      "echo",
					Namespace: "ja-testing",
					Content: map[string]interface{}{
						"spec": map[string]interface{}{
							"selector": map[string]interface{}{
								"matchLabels": map[string]interface{}{
									"app": "echo",
								},
							},
						},
					},
				},
			}, nil
		},
	}
}

func TestDiagnosticsService_Pods(t *testing.T) {
	syncClient := newTestSyncClient()

	kubeProvider := &MockDiagnosticsProvider{
		ListPodsFunc: func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
			if contextName != "aws-apps-dev-1" {
				t.Errorf("expected context aws-apps-dev-1, got %s", contextName)
			}
			if labelSelector != "app=echo" {
				t.Errorf("expected label selector app=echo, got %s", labelSelector)
			}
			return []PodInfo{
				{Name: "echo-abc123", Status: "Running", Ready: "1/1"},
			}, nil
		},
	}

	svc := NewDiagnosticsService(
		map[string]SyncClientInterface{"aws": syncClient},
		kubeProvider,
	)

	output, err := svc.Pods(context.Background(), PodListInput{
		Provider:  "aws",
		Cluster:   "apps-dev-1",
		ProjectID: "ja-testing",
		AppName:   "echo",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.Total != 1 {
		t.Errorf("total = %d, want 1", output.Total)
	}
	if output.Pods[0].Name != "echo-abc123" {
		t.Errorf("pod name = %q, want %q", output.Pods[0].Name, "echo-abc123")
	}
}

func TestDiagnosticsService_Events(t *testing.T) {
	syncClient := newTestSyncClient()

	// Events fans out one goroutine per workload and per pod, so the mock records its
	// calls under a mutex. Without it the recording itself is the data race, not the
	// code under test.
	var callsMu sync.Mutex
	var eventCalls []string
	kubeProvider := &MockDiagnosticsProvider{
		ListPodsFunc: func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
			return []PodInfo{
				{Name: "echo-abc123", Namespace: "ja-testing", Status: "Running"},
			}, nil
		},
		GetEventsFunc: func(ctx context.Context, contextName, namespace, objectName, objectKind string) ([]EventInfo, error) {
			callsMu.Lock()
			eventCalls = append(eventCalls, objectKind+"/"+objectName)
			callsMu.Unlock()
			if objectKind == "Pod" {
				return []EventInfo{
					{Type: "Warning", Reason: "BackOff", Object: "Pod/" + objectName, Message: "Back-off restarting", LastSeen: "2026-03-20T10:00:00Z"},
				}, nil
			}
			return []EventInfo{
				{Type: "Normal", Reason: "ScalingUp", Object: objectKind + "/" + objectName, Message: "Scaled up", LastSeen: "2026-03-20T11:00:00Z"},
			}, nil
		},
	}

	svc := NewDiagnosticsService(
		map[string]SyncClientInterface{"aws": syncClient},
		kubeProvider,
	)

	output, err := svc.Events(context.Background(), EventsInput{
		Provider:  "aws",
		Cluster:   "apps-dev-1",
		ProjectID: "ja-testing",
		AppName:   "echo",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify GetEvents was called for both the Deployment and the Pod
	foundDeployment := false
	foundPod := false
	callsMu.Lock()
	defer callsMu.Unlock()
	for _, call := range eventCalls {
		if call == "Deployment/echo" {
			foundDeployment = true
		}
		if call == "Pod/echo-abc123" {
			foundPod = true
		}
	}
	if !foundDeployment {
		t.Error("expected GetEvents call for Deployment/echo")
	}
	if !foundPod {
		t.Error("expected GetEvents call for Pod/echo-abc123")
	}

	// Verify events are merged (2 events total)
	if output.Total != 2 {
		t.Errorf("total = %d, want 2", output.Total)
	}

	// Verify sorted by LastSeen descending (ScalingUp at 11:00 before BackOff at 10:00)
	if len(output.Events) >= 2 {
		if output.Events[0].Reason != "ScalingUp" {
			t.Errorf("first event reason = %q, want ScalingUp (most recent)", output.Events[0].Reason)
		}
		if output.Events[1].Reason != "BackOff" {
			t.Errorf("second event reason = %q, want BackOff (older)", output.Events[1].Reason)
		}
	}
}

func TestDiagnosticsService_Describe(t *testing.T) {
	syncClient := newTestSyncClient()

	t.Run("single pod auto-selects", func(t *testing.T) {
		kubeProvider := &MockDiagnosticsProvider{
			ListPodsFunc: func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
				return []PodInfo{{Name: "echo-abc123", Namespace: "ja-testing"}}, nil
			},
			DescribePodFunc: func(ctx context.Context, contextName, namespace, pod string) (*PodDetail, error) {
				if pod != "echo-abc123" {
					t.Errorf("expected pod echo-abc123, got %s", pod)
				}
				return &PodDetail{Name: pod, Namespace: namespace, Status: "Running"}, nil
			},
		}

		svc := NewDiagnosticsService(
			map[string]SyncClientInterface{"aws": syncClient},
			kubeProvider,
		)

		output, err := svc.Describe(context.Background(), DescribeInput{
			Provider:  "aws",
			Cluster:   "apps-dev-1",
			ProjectID: "ja-testing",
			AppName:   "echo",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if output.Name != "echo-abc123" {
			t.Errorf("name = %q, want %q", output.Name, "echo-abc123")
		}
		if output.Status != "Running" {
			t.Errorf("status = %q, want %q", output.Status, "Running")
		}
	})

	t.Run("multiple pods requires selection", func(t *testing.T) {
		kubeProvider := &MockDiagnosticsProvider{
			ListPodsFunc: func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
				return []PodInfo{
					{Name: "echo-abc", Namespace: "ja-testing"},
					{Name: "echo-def", Namespace: "ja-testing"},
				}, nil
			},
		}

		svc := NewDiagnosticsService(
			map[string]SyncClientInterface{"aws": syncClient},
			kubeProvider,
		)

		_, err := svc.Describe(context.Background(), DescribeInput{
			Provider:  "aws",
			Cluster:   "apps-dev-1",
			ProjectID: "ja-testing",
			AppName:   "echo",
		})
		if err == nil {
			t.Fatal("expected error for multiple pods without selection")
		}
		if !strings.Contains(err.Error(), "echo-abc") || !strings.Contains(err.Error(), "echo-def") {
			t.Errorf("error should contain pod names, got: %v", err)
		}
	})

	t.Run("specific pod selection", func(t *testing.T) {
		kubeProvider := &MockDiagnosticsProvider{
			ListPodsFunc: func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
				return []PodInfo{
					{Name: "echo-abc", Namespace: "ja-testing"},
					{Name: "echo-def", Namespace: "ja-testing"},
				}, nil
			},
			DescribePodFunc: func(ctx context.Context, contextName, namespace, pod string) (*PodDetail, error) {
				if pod != "echo-def" {
					t.Errorf("expected pod echo-def, got %s", pod)
				}
				return &PodDetail{Name: pod, Namespace: namespace, Status: "Running"}, nil
			},
		}

		svc := NewDiagnosticsService(
			map[string]SyncClientInterface{"aws": syncClient},
			kubeProvider,
		)

		output, err := svc.Describe(context.Background(), DescribeInput{
			Provider:  "aws",
			Cluster:   "apps-dev-1",
			ProjectID: "ja-testing",
			AppName:   "echo",
			Pod:       "echo-def",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if output.Name != "echo-def" {
			t.Errorf("name = %q, want %q", output.Name, "echo-def")
		}
	})
}

func TestDiagnosticsService_Logs(t *testing.T) {
	syncClient := newTestSyncClient()

	t.Run("non-follow reads lines", func(t *testing.T) {
		kubeProvider := &MockDiagnosticsProvider{
			ListPodsFunc: func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
				return []PodInfo{{Name: "echo-abc123", Namespace: "ja-testing"}}, nil
			},
			GetLogsFunc: func(ctx context.Context, contextName, namespace, pod, container string, follow bool, tailLines int64, since string, limitBytes int64) (io.ReadCloser, error) {
				if pod != "echo-abc123" {
					t.Errorf("expected pod echo-abc123, got %s", pod)
				}
				if follow {
					t.Error("expected follow=false")
				}
				if tailLines != 100 {
					t.Errorf("expected default tailLines=100, got %d", tailLines)
				}
				return io.NopCloser(strings.NewReader("line1\nline2\nline3\n")), nil
			},
		}

		svc := NewDiagnosticsService(
			map[string]SyncClientInterface{"aws": syncClient},
			kubeProvider,
		)

		output, err := svc.Logs(context.Background(), LogsInput{
			Provider:  "aws",
			Cluster:   "apps-dev-1",
			ProjectID: "ja-testing",
			AppName:   "echo",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if output.Stream != nil {
			t.Error("expected nil stream for non-follow")
		}
		if len(output.Lines) != 3 {
			t.Fatalf("expected 3 lines, got %d", len(output.Lines))
		}
		if output.Lines[0] != "line1" {
			t.Errorf("line[0] = %q, want %q", output.Lines[0], "line1")
		}
		if output.Lines[2] != "line3" {
			t.Errorf("line[2] = %q, want %q", output.Lines[2], "line3")
		}
	})

	t.Run("follow returns stream", func(t *testing.T) {
		mockStream := io.NopCloser(strings.NewReader("streaming data"))
		kubeProvider := &MockDiagnosticsProvider{
			ListPodsFunc: func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
				return []PodInfo{{Name: "echo-abc123", Namespace: "ja-testing"}}, nil
			},
			GetLogsFunc: func(ctx context.Context, contextName, namespace, pod, container string, follow bool, tailLines int64, since string, limitBytes int64) (io.ReadCloser, error) {
				if !follow {
					t.Error("expected follow=true")
				}
				return mockStream, nil
			},
		}

		svc := NewDiagnosticsService(
			map[string]SyncClientInterface{"aws": syncClient},
			kubeProvider,
		)

		output, err := svc.Logs(context.Background(), LogsInput{
			Provider:  "aws",
			Cluster:   "apps-dev-1",
			ProjectID: "ja-testing",
			AppName:   "echo",
			Follow:    true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if output.Stream == nil {
			t.Fatal("expected non-nil stream for follow mode")
		}
		if len(output.Lines) != 0 {
			t.Errorf("expected no lines for follow mode, got %d", len(output.Lines))
		}
	})

	t.Run("multiple pods requires selection", func(t *testing.T) {
		kubeProvider := &MockDiagnosticsProvider{
			ListPodsFunc: func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
				return []PodInfo{
					{Name: "echo-abc", Namespace: "ja-testing"},
					{Name: "echo-def", Namespace: "ja-testing"},
				}, nil
			},
		}

		svc := NewDiagnosticsService(
			map[string]SyncClientInterface{"aws": syncClient},
			kubeProvider,
		)

		_, err := svc.Logs(context.Background(), LogsInput{
			Provider:  "aws",
			Cluster:   "apps-dev-1",
			ProjectID: "ja-testing",
			AppName:   "echo",
		})
		if err == nil {
			t.Fatal("expected error for multiple pods without selection")
		}
		if !strings.Contains(err.Error(), "echo-abc") || !strings.Contains(err.Error(), "echo-def") {
			t.Errorf("error should contain pod names, got: %v", err)
		}
	})

	t.Run("custom tail lines", func(t *testing.T) {
		kubeProvider := &MockDiagnosticsProvider{
			ListPodsFunc: func(ctx context.Context, contextName, namespace, labelSelector string) ([]PodInfo, error) {
				return []PodInfo{{Name: "echo-abc123", Namespace: "ja-testing"}}, nil
			},
			GetLogsFunc: func(ctx context.Context, contextName, namespace, pod, container string, follow bool, tailLines int64, since string, limitBytes int64) (io.ReadCloser, error) {
				if tailLines != 50 {
					t.Errorf("expected tailLines=50, got %d", tailLines)
				}
				return io.NopCloser(strings.NewReader("line1\n")), nil
			},
		}

		svc := NewDiagnosticsService(
			map[string]SyncClientInterface{"aws": syncClient},
			kubeProvider,
		)

		_, err := svc.Logs(context.Background(), LogsInput{
			Provider:  "aws",
			Cluster:   "apps-dev-1",
			ProjectID: "ja-testing",
			AppName:   "echo",
			TailLines: 50,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestDiscoverArgoAppName_ClusterFilter(t *testing.T) {
	svc := NewDiagnosticsService(nil, nil)

	// ArgoApp.Cluster = spec.destination.name (the full ArgoCD internal cluster name).
	// The user-facing cluster names ("apps-dev-1", "apps-staging-1") are translated
	// by ArgoDestinationName before matching.
	allApps := []ArgoApp{
		{Name: "apps-dev-1-nmipmd01-backend", Cluster: "eks-jatproj81-apps-dev-euwe1-1"},
		{Name: "apps-prd-1-nmipmd01-backend", Cluster: "eks-jatproj81-apps-prod-euwe1-1"},
		{Name: "apps-stg-1-nmipmd01-backend", Cluster: "eks-jatproj81-apps-staging-euwe1-1"},
	}

	client := &MockSyncClientForDiag{
		ListAppsFunc: func(ctx context.Context, project string) ([]ArgoApp, error) {
			return allApps, nil
		},
	}

	t.Run("resolves dev by public cluster name", func(t *testing.T) {
		got, err := svc.discoverArgoAppName(context.Background(), client, "aws", "apps-dev-1", "advancetechie1-pm-dash", "backend")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "apps-dev-1-nmipmd01-backend" {
			t.Errorf("got %q, want apps-dev-1-nmipmd01-backend", got)
		}
	})

	t.Run("resolves staging by public cluster name (apps-staging-1 → internal ArgoCD name)", func(t *testing.T) {
		got, err := svc.discoverArgoAppName(context.Background(), client, "aws", "apps-staging-1", "advancetechie1-pm-dash", "backend")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "apps-stg-1-nmipmd01-backend" {
			t.Errorf("got %q, want apps-stg-1-nmipmd01-backend", got)
		}
	})

	t.Run("not found anywhere", func(t *testing.T) {
		_, err := svc.discoverArgoAppName(context.Background(), client, "aws", "apps-dev-1", "advancetechie1-pm-dash", "nonexistent")
		if err == nil {
			t.Fatal("expected error for nonexistent app")
		}
		if !strings.Contains(err.Error(), "no application found matching") {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

// TestSearchPods_PartialResultsOnClusterError verifies that when one cluster's
// pod listing fails, the search still returns matches from the healthy cluster
// and records the failed cluster instead of failing the whole search.
func TestSearchPods_PartialResultsOnClusterError(t *testing.T) {
	provider := &MockDiagnosticsProvider{
		ListContextsFunc: func() []string {
			return []string{"ovh-apps-dev-1", "ovh-apps-dev-2"}
		},
		ListPodsFunc: func(_ context.Context, contextName, _, _ string) ([]PodInfo, error) {
			if contextName == "ovh-apps-dev-2" {
				return nil, errors.New("connection refused")
			}
			return []PodInfo{{Name: "mike-abc123", Namespace: "alpha"}}, nil
		},
	}
	svc := NewDiagnosticsService(nil, provider)

	results, searchErrs, err := svc.SearchPods(context.Background(), "mike", "", "")
	if err != nil {
		t.Fatalf("unexpected fatal error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1 (match from healthy cluster)", len(results))
	}
	if results[0].Context != "ovh-apps-dev-1" {
		t.Errorf("result context = %q, want ovh-apps-dev-1", results[0].Context)
	}
	if len(searchErrs) != 1 {
		t.Fatalf("searchErrs = %d, want 1 (failed cluster recorded)", len(searchErrs))
	}
	if searchErrs[0].Context != "ovh-apps-dev-2" {
		t.Errorf("error context = %q, want ovh-apps-dev-2", searchErrs[0].Context)
	}
}

// TestSearchPods_PerClusterTimeout verifies that a slow cluster is bounded by
// the per-cluster timeout and recorded as an error, while other clusters still
// return results.
func TestSearchPods_PerClusterTimeout(t *testing.T) {
	provider := &MockDiagnosticsProvider{
		ListContextsFunc: func() []string {
			return []string{"ovh-apps-dev-1", "ovh-apps-slow-1"}
		},
		ListPodsFunc: func(ctx context.Context, contextName, _, _ string) ([]PodInfo, error) {
			if contextName == "ovh-apps-slow-1" {
				// Block until the per-cluster timeout cancels the context.
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return []PodInfo{{Name: "mike-abc123", Namespace: "alpha"}}, nil
		},
	}
	svc := NewDiagnosticsService(nil, provider)
	svc.podSearchTimeout = 20 * time.Millisecond

	start := time.Now()
	results, searchErrs, err := svc.SearchPods(context.Background(), "mike", "", "")
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected fatal error: %v", err)
	}
	if elapsed > 2*time.Second {
		t.Errorf("SearchPods took %v, expected to be bounded by the per-cluster timeout", elapsed)
	}
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1 (fast cluster still returns)", len(results))
	}
	if len(searchErrs) != 1 || searchErrs[0].Context != "ovh-apps-slow-1" {
		t.Fatalf("searchErrs = %+v, want one error for ovh-apps-slow-1", searchErrs)
	}
}
