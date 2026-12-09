package service

import (
	"bufio"
	"context"
	"fmt"
)

// Logs retrieves logs for a specific pod in an application.
// For non-follow mode, reads the stream into lines. For follow mode, returns
// the stream directly for the handler to relay via SSE.
func (svc *DiagnosticsService) Logs(ctx context.Context, input LogsInput) (*LogsOutput, error) {
	pods, err := svc.resolvePods(ctx, input.Provider, input.Cluster, input.ProjectID, input.AppName)
	if err != nil {
		return nil, err
	}

	podName, err := selectPod(pods, input.Pod)
	if err != nil {
		return nil, err
	}

	var namespace string
	for _, p := range pods {
		if p.Name == podName {
			namespace = p.Namespace
			break
		}
	}

	tailLines := input.TailLines
	if tailLines == 0 {
		tailLines = 100
	}

	ctxName := contextName(input.Provider, input.Cluster)
	stream, err := svc.kubeClient.GetLogs(ctx, ctxName, namespace, podName, input.Container, input.Follow, tailLines, input.Since, input.LimitBytes)
	if err != nil {
		return nil, err
	}

	if input.Follow {
		return &LogsOutput{Stream: stream}, nil
	}

	// Non-follow: read all lines
	defer func() { _ = stream.Close() }()
	var lines []string
	scanner := bufio.NewScanner(stream)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read log stream: %w", err)
	}
	return &LogsOutput{Lines: lines}, nil
}
