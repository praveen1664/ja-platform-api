package service

import "io"

// --- Inputs ---

// PodListInput identifies the application whose pods to list.
type PodListInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
}

// LogsInput identifies the application and pod to retrieve logs from.
type LogsInput struct {
	Provider   string
	Cluster    string
	ProjectID  string
	AppName    string
	Pod        string // required
	Container  string // optional — defaults to first container
	Follow     bool
	TailLines  int64  // default 100
	Since      string // duration (e.g., "5m", "1h") or RFC3339 timestamp
	LimitBytes int64  // max bytes of logs to return
}

// EventsInput identifies the application whose events to list.
type EventsInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
}

// DescribeInput identifies the application and pod to describe.
type DescribeInput struct {
	Provider  string
	Cluster   string
	ProjectID string
	AppName   string
	Pod       string // required — error if app has multiple pods and not specified
}

// --- Outputs ---

// PodInfo represents a single pod's summary information.
type PodInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Status    string `json:"status"`   // Running, Pending, CrashLoopBackOff, etc.
	Ready     string `json:"ready"`    // "2/2"
	Restarts  int32  `json:"restarts"` // total across all containers
	Age       string `json:"age"`      // human-readable
	Node      string `json:"node"`
	IP        string `json:"ip"`
	// JAS-specific context
	OwnerKind string `json:"owner_kind"`         // Deployment, StatefulSet, Job, etc.
	OwnerName string `json:"owner_name"`         // name of the owning workload
	Release   string `json:"release,omitempty"`  // Helm release if discoverable
	ArgoApp   string `json:"argo_app,omitempty"` // ArgoCD app instance label if present
}

// PodListOutput is the response for listing pods.
type PodListOutput struct {
	Pods  []PodInfo `json:"pods"`
	Total int       `json:"total"`
}

// PodSearchResult is a pod match from a cross-cluster search.
// Includes cluster context so the caller can map it back to provider/cluster.
type PodSearchResult struct {
	PodInfo
	Context string `json:"context"` // kubeconfig context name, e.g. "ovh-apps-dev-1"
}

// PodSearchError records a per-cluster failure during a cross-cluster pod
// search. Surfacing these lets callers return partial results instead of
// failing the whole search when a single cluster is slow or unreachable.
type PodSearchError struct {
	Context string `json:"context"` // kubeconfig context name, e.g. "ovh-apps-dev-1"
	Message string `json:"message"`
}

// LogsOutput is the response for retrieving logs.
type LogsOutput struct {
	// For non-follow: lines contains the log output
	Lines []string `json:"lines,omitempty"`
	// For follow: Stream is set (handler reads and sends via SSE)
	Stream io.ReadCloser `json:"-"`
}

// EventInfo represents a single K8s event.
type EventInfo struct {
	Type      string `json:"type"` // Normal, Warning
	Reason    string `json:"reason"`
	Object    string `json:"object"` // "Pod/my-pod-xyz"
	Message   string `json:"message"`
	Count     int32  `json:"count"`
	FirstSeen string `json:"first_seen"`
	LastSeen  string `json:"last_seen"`
}

// EventsOutput is the response for listing events.
type EventsOutput struct {
	Events []EventInfo `json:"events"`
	Total  int         `json:"total"`
}

// PodDetail contains detailed information about a single pod.
type PodDetail struct {
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	Node        string            `json:"node"`
	Status      string            `json:"status"`
	IP          string            `json:"ip"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	Conditions  []PodCondition    `json:"conditions"`
	Containers  []ContainerDetail `json:"containers"`
	Volumes     []VolumeInfo      `json:"volumes"`
	// JAS context
	OwnerKind string `json:"owner_kind"`
	OwnerName string `json:"owner_name"`
	Release   string `json:"release,omitempty"`
}

// PodCondition represents a single pod condition.
type PodCondition struct {
	Type               string `json:"type"`   // Ready, Initialized, ContainersReady, PodScheduled
	Status             string `json:"status"` // True, False, Unknown
	Reason             string `json:"reason,omitempty"`
	Message            string `json:"message,omitempty"`
	LastTransitionTime string `json:"last_transition_time"`
}

// ContainerDetail represents detailed information about a container in a pod.
type ContainerDetail struct {
	Name         string                `json:"name"`
	Image        string                `json:"image"`
	State        string                `json:"state"`                  // running, waiting, terminated
	StateReason  string                `json:"state_reason,omitempty"` // e.g., CrashLoopBackOff
	Ready        bool                  `json:"ready"`
	RestartCount int32                 `json:"restart_count"`
	Ports        []string              `json:"ports,omitempty"`  // "8080/TCP"
	Mounts       []string              `json:"mounts,omitempty"` // "volume-name -> /path"
	Resources    *ResourceRequirements `json:"resources,omitempty"`
}

// ResourceRequirements represents the resource requests and limits for a container.
type ResourceRequirements struct {
	RequestsCPU    string `json:"requests_cpu,omitempty"`
	RequestsMemory string `json:"requests_memory,omitempty"`
	LimitsCPU      string `json:"limits_cpu,omitempty"`
	LimitsMemory   string `json:"limits_memory,omitempty"`
}

// VolumeInfo represents a volume attached to a pod.
type VolumeInfo struct {
	Name   string `json:"name"`
	Type   string `json:"type"`   // ConfigMap, Secret, PVC, EmptyDir, etc.
	Source string `json:"source"` // name of the ConfigMap/Secret/PVC
}

// DescribeOutput wraps PodDetail for the Describe() response.
type DescribeOutput struct {
	*PodDetail
}
