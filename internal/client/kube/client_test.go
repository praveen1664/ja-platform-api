package kube

import (
	"context"
	"os"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
)

func TestListPods(t *testing.T) {
	fakeClient := fake.NewSimpleClientset(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "echo-abc123",
				Namespace: "ja-testing",
				Labels:    map[string]string{"app": "echo"},
				OwnerReferences: []metav1.OwnerReference{
					{Kind: "ReplicaSet", Name: "echo-abc"},
				},
			},
			Spec: corev1.PodSpec{
				NodeName: "ip-10-0-1-42",
			},
			Status: corev1.PodStatus{
				Phase: corev1.PodRunning,
				PodIP: "10.0.1.100",
				ContainerStatuses: []corev1.ContainerStatus{
					{
						Name:         "echo",
						Ready:        true,
						RestartCount: 0,
						State:        corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
					},
				},
			},
		},
	)

	client := &Client{
		clients: map[string]kubernetes.Interface{"aws-apps-dev-1": fakeClient},
	}

	pods, err := client.ListPods(context.Background(), "aws-apps-dev-1", "ja-testing", "app=echo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pods) != 1 {
		t.Fatalf("expected 1 pod, got %d", len(pods))
	}
	if pods[0].Name != "echo-abc123" {
		t.Errorf("pod name = %q, want %q", pods[0].Name, "echo-abc123")
	}
	if pods[0].Status != "Running" {
		t.Errorf("pod status = %q, want %q", pods[0].Status, "Running")
	}
	if pods[0].Ready != "1/1" {
		t.Errorf("pod ready = %q, want %q", pods[0].Ready, "1/1")
	}
	if pods[0].Node != "ip-10-0-1-42" {
		t.Errorf("pod node = %q, want %q", pods[0].Node, "ip-10-0-1-42")
	}
}

func TestListPods_UnknownContext(t *testing.T) {
	client := &Client{
		clients: map[string]kubernetes.Interface{},
	}

	_, err := client.ListPods(context.Background(), "nonexistent", "ns", "app=echo")
	if err == nil {
		t.Fatal("expected error for unknown context, got nil")
	}
}

func TestGetEvents(t *testing.T) {
	fakeClient := fake.NewSimpleClientset(
		&corev1.Event{
			ObjectMeta:     metav1.ObjectMeta{Name: "evt1", Namespace: "ja-testing"},
			InvolvedObject: corev1.ObjectReference{Name: "echo-abc123", Kind: "Pod", Namespace: "ja-testing"},
			Type:           "Warning",
			Reason:         "BackOff",
			Message:        "Back-off restarting failed container",
			Count:          3,
			FirstTimestamp: metav1.Now(),
			LastTimestamp:  metav1.Now(),
		},
	)

	client := &Client{
		clients: map[string]kubernetes.Interface{"aws-apps-dev-1": fakeClient},
	}

	events, err := client.GetEvents(context.Background(), "aws-apps-dev-1", "ja-testing", "echo-abc123", "Pod")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Reason != "BackOff" {
		t.Errorf("event reason = %q, want %q", events[0].Reason, "BackOff")
	}
	if events[0].Type != "Warning" {
		t.Errorf("event type = %q, want %q", events[0].Type, "Warning")
	}
}

func TestDescribePod(t *testing.T) {
	fakeClient := fake.NewSimpleClientset(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "echo-abc123",
				Namespace: "ja-testing",
				Labels:    map[string]string{"app": "echo"},
			},
			Spec: corev1.PodSpec{
				NodeName: "ip-10-0-1-42",
				Containers: []corev1.Container{
					{
						Name:  "echo",
						Image: "echo:latest",
						Ports: []corev1.ContainerPort{{ContainerPort: 8080, Protocol: "TCP"}},
					},
				},
			},
			Status: corev1.PodStatus{
				Phase: corev1.PodRunning,
				PodIP: "10.0.1.100",
				Conditions: []corev1.PodCondition{
					{Type: corev1.PodReady, Status: corev1.ConditionTrue},
				},
				ContainerStatuses: []corev1.ContainerStatus{
					{
						Name:  "echo",
						Ready: true,
						State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
					},
				},
			},
		},
	)

	client := &Client{
		clients: map[string]kubernetes.Interface{"aws-apps-dev-1": fakeClient},
	}

	detail, err := client.DescribePod(context.Background(), "aws-apps-dev-1", "ja-testing", "echo-abc123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if detail.Name != "echo-abc123" {
		t.Errorf("name = %q, want %q", detail.Name, "echo-abc123")
	}
	if len(detail.Containers) != 1 {
		t.Fatalf("expected 1 container, got %d", len(detail.Containers))
	}
	if detail.Containers[0].Name != "echo" {
		t.Errorf("container name = %q, want %q", detail.Containers[0].Name, "echo")
	}
	if detail.Containers[0].State != "running" {
		t.Errorf("container state = %q, want %q", detail.Containers[0].State, "running")
	}
	if len(detail.Containers[0].Ports) != 1 || detail.Containers[0].Ports[0] != "8080/TCP" {
		t.Errorf("container ports = %v, want [\"8080/TCP\"]", detail.Containers[0].Ports)
	}
	if len(detail.Conditions) != 1 {
		t.Fatalf("expected 1 condition, got %d", len(detail.Conditions))
	}
	if detail.Conditions[0].Type != "Ready" {
		t.Errorf("condition type = %q, want %q", detail.Conditions[0].Type, "Ready")
	}
}

func TestGetLogs(t *testing.T) {
	// Note: fake clientset doesn't fully support GetLogs streaming.
	// Test that the method exists and handles unknown context correctly.
	client := &Client{
		clients: map[string]kubernetes.Interface{},
	}

	_, err := client.GetLogs(context.Background(), "nonexistent", "ns", "pod", "container", false, 100, "", 0)
	if err == nil {
		t.Fatal("expected error for unknown context, got nil")
	}
}

func TestFileModTime(t *testing.T) {
	// Existing file returns non-zero time
	f, err := os.CreateTemp("", "kubeconfig-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_ = f.Close()

	mt := fileModTime(f.Name())
	if mt.IsZero() {
		t.Error("expected non-zero modtime for existing file")
	}

	// Non-existent file returns zero time
	mt = fileModTime("/nonexistent/path")
	if !mt.IsZero() {
		t.Error("expected zero modtime for non-existent file")
	}
}

func TestClientStop(t *testing.T) {
	client := &Client{
		clients: map[string]kubernetes.Interface{},
		stopCh:  make(chan struct{}),
	}

	done := make(chan struct{})
	go func() {
		client.reloadLoop()
		close(done)
	}()

	client.Stop()
	select {
	case <-done:
		// success — goroutine stopped
	case <-time.After(2 * time.Second):
		t.Fatal("reloadLoop did not stop within 2 seconds")
	}
}
