// Package kube reads pod and event state from the Kubernetes API, bounded by the
// kubeconfig the process was given.
package kube

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/justadvancetechnology/ja-platform-api/internal/service"
)

const hoursPerDay = 24

// Verify interface compliance at compile time.
var _ service.DiagnosticsProviderInterface = (*Client)(nil)

// reloadInterval is how often the client reloads the kubeconfig to pick up rotated tokens.
const reloadInterval = 5 * time.Minute

// Client implements DiagnosticsProviderInterface using client-go.
type Client struct {
	kubeconfigPath string
	lastModTime    time.Time // track file mtime to skip unnecessary reloads
	mu             sync.RWMutex
	clients        map[string]kubernetes.Interface // keyed by context name: "aws-apps-dev-1"
	stopCh         chan struct{}
	logger         zerolog.Logger
}

// NewClient creates a new kube diagnostics client from a kubeconfig file.
// It builds a kubernetes.Interface for each context and starts a background
// goroutine that reloads the kubeconfig when the file changes (checked every 5 minutes).
// Call Stop() to terminate the background goroutine on shutdown.
func NewClient(kubeconfigPath string) (*Client, error) {
	clients, err := loadClients(kubeconfigPath)
	if err != nil {
		return nil, err
	}

	logger := log.With().Str("client", "kube-diagnostics").Logger()
	logger.Info().Int("contexts", len(clients)).Msg("Kube diagnostics client initialized")

	modTime := fileModTime(kubeconfigPath)

	c := &Client{
		kubeconfigPath: kubeconfigPath,
		lastModTime:    modTime,
		clients:        clients,
		stopCh:         make(chan struct{}),
		logger:         logger,
	}

	go c.reloadLoop()

	return c, nil
}

// Stop terminates the background kubeconfig reload goroutine.
func (c *Client) Stop() {
	close(c.stopCh)
}

// loadClients parses the kubeconfig and creates a clientset per context.
func loadClients(kubeconfigPath string) (map[string]kubernetes.Interface, error) {
	loadingRules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: kubeconfigPath}
	configOverrides := &clientcmd.ConfigOverrides{}
	kubeConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, configOverrides)

	rawConfig, err := kubeConfig.RawConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig from %s: %w", kubeconfigPath, err)
	}

	clients := make(map[string]kubernetes.Interface, len(rawConfig.Contexts))
	for ctxName := range rawConfig.Contexts {
		override := &clientcmd.ConfigOverrides{CurrentContext: ctxName}
		cfg := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, override)
		restConfig, err := cfg.ClientConfig()
		if err != nil {
			return nil, fmt.Errorf("failed to build config for context %q: %w", ctxName, err)
		}

		clientset, err := kubernetes.NewForConfig(restConfig)
		if err != nil {
			return nil, fmt.Errorf("failed to create clientset for context %q: %w", ctxName, err)
		}

		clients[ctxName] = clientset
	}

	return clients, nil
}

// reloadLoop periodically checks the kubeconfig file for changes and reloads if modified.
func (c *Client) reloadLoop() {
	ticker := time.NewTicker(reloadInterval)
	defer ticker.Stop()

	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			modTime := fileModTime(c.kubeconfigPath)

			c.mu.RLock()
			lastMod := c.lastModTime
			c.mu.RUnlock()

			if !modTime.After(lastMod) {
				continue // file unchanged
			}

			clients, err := loadClients(c.kubeconfigPath)
			if err != nil {
				c.logger.Warn().Err(err).Msg("Failed to reload kubeconfig, keeping existing clients")
				continue
			}

			c.mu.Lock()
			c.clients = clients
			c.lastModTime = modTime
			c.mu.Unlock()

			c.logger.Info().Int("contexts", len(clients)).Msg("Kubeconfig reloaded (file changed)")
		}
	}
}

// fileModTime returns the modification time of a file, or zero time on error.
func fileModTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func (c *Client) clientFor(contextName string) (kubernetes.Interface, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	clientset, ok := c.clients[contextName]
	if !ok {
		return nil, fmt.Errorf("diagnostics not available for cluster context %q", contextName)
	}
	return clientset, nil
}

// ListContexts returns all available kubeconfig context names.
func (c *Client) ListContexts() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	contexts := make([]string, 0, len(c.clients))
	for name := range c.clients {
		contexts = append(contexts, name)
	}
	return contexts
}

// ListPods returns pods matching the given label selector.
func (c *Client) ListPods(ctx context.Context, contextName, namespace, labelSelector string) ([]service.PodInfo, error) {
	clientset, err := c.clientFor(contextName)
	if err != nil {
		return nil, err
	}

	podList, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labelSelector,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list pods in %s/%s: %w", contextName, namespace, err)
	}

	pods := make([]service.PodInfo, 0, len(podList.Items))
	for _, pod := range podList.Items {
		pods = append(pods, mapPodToInfo(pod))
	}
	return pods, nil
}

func mapPodToInfo(pod corev1.Pod) service.PodInfo {
	ready := 0
	total := len(pod.Status.ContainerStatuses)
	var restarts int32
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.Ready {
			ready++
		}
		restarts += cs.RestartCount
	}

	// Determine status: use container state reasons for more detail
	status := string(pod.Status.Phase)
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			status = cs.State.Waiting.Reason
			break
		}
		if cs.State.Terminated != nil && cs.State.Terminated.Reason != "" {
			status = cs.State.Terminated.Reason
			break
		}
	}

	ownerKind := ""
	ownerName := ""
	if len(pod.OwnerReferences) > 0 {
		ownerKind = pod.OwnerReferences[0].Kind
		ownerName = pod.OwnerReferences[0].Name
	}

	// Extract ArgoCD app instance label for pod-to-app mapping
	argoApp := pod.Labels["app.kubernetes.io/instance"]

	return service.PodInfo{
		Name:      pod.Name,
		Namespace: pod.Namespace,
		Status:    status,
		Ready:     fmt.Sprintf("%d/%d", ready, total),
		Restarts:  restarts,
		Age:       humanAge(pod.CreationTimestamp.Time),
		Node:      pod.Spec.NodeName,
		IP:        pod.Status.PodIP,
		OwnerKind: ownerKind,
		OwnerName: ownerName,
		ArgoApp:   argoApp,
	}
}

func humanAge(created time.Time) string {
	d := time.Since(created)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/hoursPerDay))
	}
}

// GetEvents returns events for a specific involved object.
func (c *Client) GetEvents(ctx context.Context, contextName, namespace, objectName, objectKind string) ([]service.EventInfo, error) {
	clientset, err := c.clientFor(contextName)
	if err != nil {
		return nil, err
	}

	fieldSelector := fmt.Sprintf("involvedObject.name=%s,involvedObject.kind=%s", objectName, objectKind)
	eventList, err := clientset.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fieldSelector,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list events in %s/%s: %w", contextName, namespace, err)
	}

	events := make([]service.EventInfo, 0, len(eventList.Items))
	for _, evt := range eventList.Items {
		events = append(events, service.EventInfo{
			Type:      evt.Type,
			Reason:    evt.Reason,
			Object:    fmt.Sprintf("%s/%s", evt.InvolvedObject.Kind, evt.InvolvedObject.Name),
			Message:   evt.Message,
			Count:     evt.Count,
			FirstSeen: evt.FirstTimestamp.Format(time.RFC3339),
			LastSeen:  evt.LastTimestamp.Format(time.RFC3339),
		})
	}
	return events, nil
}

// DescribePod returns detailed information about a specific pod.
func (c *Client) DescribePod(ctx context.Context, contextName, namespace, pod string) (*service.PodDetail, error) {
	clientset, err := c.clientFor(contextName)
	if err != nil {
		return nil, err
	}

	p, err := clientset.CoreV1().Pods(namespace).Get(ctx, pod, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get pod %s in %s/%s: %w", pod, contextName, namespace, err)
	}

	return mapPodToDetail(*p), nil
}

func mapPodToDetail(pod corev1.Pod) *service.PodDetail {
	// Map conditions
	conditions := make([]service.PodCondition, 0, len(pod.Status.Conditions))
	for _, c := range pod.Status.Conditions {
		conditions = append(conditions, service.PodCondition{
			Type:               string(c.Type),
			Status:             string(c.Status),
			Reason:             c.Reason,
			Message:            c.Message,
			LastTransitionTime: c.LastTransitionTime.Format(time.RFC3339),
		})
	}

	// Build a map of container statuses for lookup
	statusMap := make(map[string]corev1.ContainerStatus)
	for _, cs := range pod.Status.ContainerStatuses {
		statusMap[cs.Name] = cs
	}

	// Map containers
	containers := make([]service.ContainerDetail, 0, len(pod.Spec.Containers))
	for _, c := range pod.Spec.Containers {
		cd := service.ContainerDetail{
			Name:  c.Name,
			Image: c.Image,
		}

		// Ports
		ports := make([]string, 0, len(c.Ports))
		for _, p := range c.Ports {
			ports = append(ports, fmt.Sprintf("%d/%s", p.ContainerPort, p.Protocol))
		}
		cd.Ports = ports

		// Mounts
		mounts := make([]string, 0, len(c.VolumeMounts))
		for _, m := range c.VolumeMounts {
			mounts = append(mounts, fmt.Sprintf("%s -> %s", m.Name, m.MountPath))
		}
		cd.Mounts = mounts

		// Resources
		if c.Resources.Requests != nil || c.Resources.Limits != nil {
			res := &service.ResourceRequirements{}
			if c.Resources.Requests != nil {
				if cpu, ok := c.Resources.Requests[corev1.ResourceCPU]; ok {
					res.RequestsCPU = cpu.String()
				}
				if mem, ok := c.Resources.Requests[corev1.ResourceMemory]; ok {
					res.RequestsMemory = mem.String()
				}
			}
			if c.Resources.Limits != nil {
				if cpu, ok := c.Resources.Limits[corev1.ResourceCPU]; ok {
					res.LimitsCPU = cpu.String()
				}
				if mem, ok := c.Resources.Limits[corev1.ResourceMemory]; ok {
					res.LimitsMemory = mem.String()
				}
			}
			cd.Resources = res
		}

		// State from status
		if cs, ok := statusMap[c.Name]; ok {
			cd.Ready = cs.Ready
			cd.RestartCount = cs.RestartCount
			switch {
			case cs.State.Running != nil:
				cd.State = "running"
			case cs.State.Waiting != nil:
				cd.State = "waiting"
				cd.StateReason = cs.State.Waiting.Reason
			case cs.State.Terminated != nil:
				cd.State = "terminated"
				cd.StateReason = cs.State.Terminated.Reason
			}
		}

		containers = append(containers, cd)
	}

	// Map volumes
	volumes := make([]service.VolumeInfo, 0, len(pod.Spec.Volumes))
	for _, v := range pod.Spec.Volumes {
		vi := service.VolumeInfo{Name: v.Name}
		switch {
		case v.ConfigMap != nil:
			vi.Type = "ConfigMap"
			vi.Source = v.ConfigMap.Name
		case v.Secret != nil:
			vi.Type = "Secret"
			vi.Source = v.Secret.SecretName
		case v.PersistentVolumeClaim != nil:
			vi.Type = "PVC"
			vi.Source = v.PersistentVolumeClaim.ClaimName
		case v.EmptyDir != nil:
			vi.Type = "EmptyDir"
			vi.Source = ""
		case v.HostPath != nil:
			vi.Type = "HostPath"
			vi.Source = v.HostPath.Path
		case v.Projected != nil:
			vi.Type = "Projected"
			vi.Source = ""
		case v.DownwardAPI != nil:
			vi.Type = "DownwardAPI"
			vi.Source = ""
		default:
			vi.Type = "Unknown"
			vi.Source = ""
		}
		volumes = append(volumes, vi)
	}

	// Owner references
	ownerKind := ""
	ownerName := ""
	if len(pod.OwnerReferences) > 0 {
		ownerKind = pod.OwnerReferences[0].Kind
		ownerName = pod.OwnerReferences[0].Name
	}

	return &service.PodDetail{
		Name:        pod.Name,
		Namespace:   pod.Namespace,
		Node:        pod.Spec.NodeName,
		Status:      string(pod.Status.Phase),
		IP:          pod.Status.PodIP,
		Labels:      pod.Labels,
		Annotations: pod.Annotations,
		Conditions:  conditions,
		Containers:  containers,
		Volumes:     volumes,
		OwnerKind:   ownerKind,
		OwnerName:   ownerName,
	}
}

// GetLogs returns logs for a specific pod/container.
// If follow is true, returns a streaming reader that stays open.
// since can be a duration ("5m", "1h") or RFC3339 timestamp.
func (c *Client) GetLogs(ctx context.Context, contextName, namespace, pod, container string, follow bool, tailLines int64, since string, limitBytes int64) (io.ReadCloser, error) {
	clientset, err := c.clientFor(contextName)
	if err != nil {
		return nil, err
	}

	opts := &corev1.PodLogOptions{
		Follow: follow,
	}
	if tailLines > 0 {
		opts.TailLines = &tailLines
	}
	if container != "" {
		opts.Container = container
	}
	if limitBytes > 0 {
		opts.LimitBytes = &limitBytes
	}
	if since != "" {
		if d, err := time.ParseDuration(since); err == nil {
			sinceSeconds := int64(d.Seconds())
			opts.SinceSeconds = &sinceSeconds
		} else if t, err := time.Parse(time.RFC3339, since); err == nil {
			metaTime := metav1.NewTime(t)
			opts.SinceTime = &metaTime
		}
	}

	return clientset.CoreV1().Pods(namespace).GetLogs(pod, opts).Stream(ctx)
}
