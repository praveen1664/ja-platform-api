package util

import "testing"

func TestGithubArgocdUtils_ExtractGroup(t *testing.T) {
	tests := []struct {
		name      string
		namespace string
		want      string
	}{
		{
			name:      "namespace with single dash",
			namespace: "ja-testing",
			want:      "ja",
		},
		{
			name:      "namespace with multiple dashes",
			namespace: "platform-prod-v2",
			want:      "platform",
		},
		{
			name:      "namespace without dash",
			namespace: "standalone",
			want:      "standalone",
		},
		{
			name:      "simple group-project",
			namespace: "alpha-lima",
			want:      "alpha",
		},
		{
			name:      "empty string",
			namespace: "",
			want:      "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GithubArgocdUtils{}.ExtractGroup(tt.namespace)
			if got != tt.want {
				t.Errorf("GithubArgocdUtils.ExtractGroup() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGithubArgocdUtils_ExtractProject(t *testing.T) {
	tests := []struct {
		name      string
		namespace string
		want      string
	}{
		{
			name:      "namespace with dash",
			namespace: "ja-testing",
			want:      "testing",
		},
		{
			name:      "namespace with multiple dashes",
			namespace: "platform-prod-v2",
			want:      "prod-v2",
		},
		{
			name:      "namespace without dash",
			namespace: "standalone",
			want:      "",
		},
		{
			name:      "simple group-project",
			namespace: "alpha-lima",
			want:      "lima",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GithubArgocdUtils{}.ExtractProject(tt.namespace)
			if got != tt.want {
				t.Errorf("GithubArgocdUtils.ExtractProject() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGithubArgocdUtils_ExtractProvider(t *testing.T) {
	tests := []struct {
		name    string
		dirPath string
		want    string
	}{
		{
			name:    "aws provider",
			dirPath: "aws/clusters/apps-dev-1/ja-testing/echo",
			want:    "aws",
		},
		{
			name:    "gcp provider",
			dirPath: "gcp/clusters/prod-1/platform-api/service",
			want:    "gcp",
		},
		{
			name:    "azure provider",
			dirPath: "azure/clusters/test-1/test/app",
			want:    "azure",
		},
		{
			name:    "empty path defaults to aws",
			dirPath: "",
			want:    "aws",
		},
		{
			name:    "single segment path",
			dirPath: "aws",
			want:    "aws",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GithubArgocdUtils{}.ExtractProvider(tt.dirPath)
			if got != tt.want {
				t.Errorf("GithubArgocdUtils.ExtractProvider() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGithubArgocdUtils_ExtractEnvironment(t *testing.T) {
	tests := []struct {
		name    string
		cluster string
		want    string
	}{
		{
			name:    "apps dev cluster",
			cluster: "apps-dev-1",
			want:    "dev",
		},
		{
			name:    "apps staging cluster",
			cluster: "apps-staging-1",
			want:    "staging",
		},
		{
			name:    "apps prod cluster",
			cluster: "apps-prod-1",
			want:    "prod",
		},
		{
			name:    "tools prod cluster",
			cluster: "tools-prod-1",
			want:    "prod",
		},
		{
			name:    "invalid - no dashes",
			cluster: "invalid",
			want:    "",
		},
		{
			name:    "invalid - single dash",
			cluster: "apps-dev",
			want:    "",
		},
		{
			name:    "empty string",
			cluster: "",
			want:    "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GithubArgocdUtils{}.ExtractEnvironment(tt.cluster)
			if got != tt.want {
				t.Errorf("GithubArgocdUtils.ExtractEnvironment() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGithubArgocdUtils_TrimGroupPrefix(t *testing.T) {
	tests := []struct {
		name       string
		projectDir string
		group      string
		want       string
	}{
		{
			name:       "standard group-project",
			projectDir: "ja-testing",
			group:      "ja",
			want:       "testing",
		},
		{
			name:       "multi-dash project",
			projectDir: "platform-prod-v2",
			group:      "platform",
			want:       "prod-v2",
		},
		{
			name:       "group equals project dir",
			projectDir: "standalone",
			group:      "standalone",
			want:       "standalone",
		},
		{
			name:       "simple group-project",
			projectDir: "alpha-lima",
			group:      "alpha",
			want:       "lima",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GithubArgocdUtils{}.TrimGroupPrefix(tt.projectDir, tt.group)
			if got != tt.want {
				t.Errorf("GithubArgocdUtils.TrimGroupPrefix() = %v, want %v", got, tt.want)
			}
		})
	}
}
