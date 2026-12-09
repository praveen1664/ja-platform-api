package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	gogithub "github.com/google/go-github/v79/github"
	"gopkg.in/yaml.v3"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// loadTestSchema loads the ArgoCD project request schema for tests.
func loadTestSchema(t *testing.T) []byte {
	t.Helper()
	_, filename, _, _ := runtime.Caller(0)
	schemaPath := filepath.Join(filepath.Dir(filename), "..", "..", "schemas", "create-argocd-project.request.schema.json")
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("failed to load test schema: %v", err)
	}
	return data
}

// mockGitHubServiceForArgoCDProject is a mock for testing ArgoCD project service.
type mockGitHubServiceForArgoCDProject struct {
	isRepoAllowed   bool
	defaultBranch   string
	createBranchErr error
	createFileErr   error
	createPRErr     error
	addLabelsErr    error
	createdFiles    []createdFileRecord
	createdPRTitle  string
	createdPRBranch string
	addedLabels     []string
	deletedBranches []string
}

type createdFileRecord struct {
	Path    string
	Content string
	Message string
	Branch  string
}

func (m *mockGitHubServiceForArgoCDProject) IsRepoAllowed(owner, repo string) bool {
	return m.isRepoAllowed
}

func (m *mockGitHubServiceForArgoCDProject) GetRepository(ctx context.Context, owner, repo string) (*gogithub.Repository, error) {
	branch := m.defaultBranch
	if branch == "" {
		branch = "main"
	}
	return &gogithub.Repository{DefaultBranch: &branch}, nil
}

func (m *mockGitHubServiceForArgoCDProject) GetBranch(ctx context.Context, owner, repo, branch string) (*gogithub.Branch, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) CreateBranch(ctx context.Context, owner, repo, baseBranch, newBranch string) error {
	return m.createBranchErr
}

func (m *mockGitHubServiceForArgoCDProject) DeleteBranch(ctx context.Context, owner, repo, branch string) error {
	m.deletedBranches = append(m.deletedBranches, branch)
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) GetFile(ctx context.Context, owner, repo, path, branch string) (content, sha string, err error) {
	return "", "", nil
}

func (m *mockGitHubServiceForArgoCDProject) CreateFile(ctx context.Context, owner, repo, path, content, commitMsg, branch string) error {
	if m.createFileErr != nil {
		return m.createFileErr
	}
	m.createdFiles = append(m.createdFiles, createdFileRecord{
		Path:    path,
		Content: content,
		Message: commitMsg,
		Branch:  branch,
	})
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) CreateFilesAsCommit(ctx context.Context, owner, repo, branch, message string, files []github.NewFileEntry) error {
	if m.createFileErr != nil {
		return m.createFileErr
	}
	for _, f := range files {
		m.createdFiles = append(m.createdFiles, createdFileRecord{
			Path:    f.Path,
			Content: f.Content,
			Message: message,
			Branch:  branch,
		})
	}
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) UpdateFile(ctx context.Context, owner, repo, path, content, sha, commitMsg, branch string) error {
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) ListDirectories(ctx context.Context, owner, repo, path, branch string) ([]string, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) ListDirectoryFiles(ctx context.Context, owner, repo, path, branch string) ([]github.FileInfo, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) GetTree(ctx context.Context, owner, repo, ref string, recursive bool) ([]github.TreeEntry, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) GetPullRequest(ctx context.Context, owner, repo string, number int) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) ListOpenPullRequests(ctx context.Context, owner, repo string) ([]*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) ListPullRequestsByLabels(ctx context.Context, owner, repo, state string, labels []string) ([]*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) GetPullRequestStatus(ctx context.Context, owner, repo string, number int) (*PullRequestStatus, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) ListPullRequests(ctx context.Context, owner, repo, state string, labels []string) ([]PullRequestStatus, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) CreatePullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	if m.createPRErr != nil {
		return nil, m.createPRErr
	}
	m.createdPRTitle = title
	m.createdPRBranch = head
	prNumber := 42
	prURL := "https://github.com/test/argocd/pull/42"
	return &gogithub.PullRequest{
		Number:  &prNumber,
		HTMLURL: &prURL,
	}, nil
}

func (m *mockGitHubServiceForArgoCDProject) ClosePullRequest(ctx context.Context, owner, repo string, number int) error {
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) MergePullRequest(ctx context.Context, owner, repo string, number int, commitMessage, mergeMethod string) error {
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) AddLabelsToPullRequest(ctx context.Context, owner, repo string, number int, labels []string) error {
	if m.addLabelsErr != nil {
		return m.addLabelsErr
	}
	m.addedLabels = labels
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) ListPullRequestReviews(ctx context.Context, owner, repo string, number int) ([]*gogithub.PullRequestReview, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) GetCombinedCheckStatus(ctx context.Context, owner, repo, ref string) (string, []*github.CheckStatus, error) {
	return "", nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) EnableAutoMerge(ctx context.Context, owner, repo string, number int, mergeMethod string) error {
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) DisableAutoMerge(ctx context.Context, owner, repo string, number int) error {
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) CreateDraftPullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*gogithub.PullRequest, error) {
	return nil, nil
}

func (m *mockGitHubServiceForArgoCDProject) UpdatePullRequestBody(ctx context.Context, owner, repo string, number int, body string) error {
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) MarkPullRequestReady(ctx context.Context, owner, repo string, number int) error {
	return nil
}

func (m *mockGitHubServiceForArgoCDProject) GetPullRequestBranch(ctx context.Context, owner, repo string, number int) (headBranch, baseBranch string, err error) {
	return "", "", nil
}

func (m *mockGitHubServiceForArgoCDProject) DeleteFile(_ context.Context, _, _, _, _, _, _ string) error {
	return nil
}

// --- Unit Tests ---

func TestNormalizeProjectCode(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"JATPROJ111", "jatproj111"},
		{"JAT-PROJ-111", "jatproj111"},
		{"jatproj81", "jatproj81"},
		{"JAT-proj-81", "jatproj81"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := normalizeProjectCode(tt.input)
			if result != tt.expected {
				t.Errorf("normalizeProjectCode(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestFormatProjectCodeLabel(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"jatproj81", "JAT-PRO-J81"},
		{"jatproj111", "JAT-PRO-J111"},
		{"abc", "ABC"},
		{"abcdef", "ABC-DEF"},
		{"ab", "AB"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := formatProjectCodeLabel(tt.input)
			if result != tt.expected {
				t.Errorf("formatProjectCodeLabel(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestDeriveGroupFromProject(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"ja_platform", "ja"},
		{"ja", "ja"},
		{"alpha_core", "alpha"},
		{"bravo_infra_tools", "bravo"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := deriveGroupFromProject(tt.input)
			if result != tt.expected {
				t.Errorf("deriveGroupFromProject(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestProjectToNamespacePrefix(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"ja_platform", "ja-platform"},
		{"ja", "ja"},
		{"alpha_core", "alpha-core"},
		{"bravo_infra_tools", "bravo-infra-tools"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := projectToNamespacePrefix(tt.input)
			if result != tt.expected {
				t.Errorf("projectToNamespacePrefix(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestValidateInput(t *testing.T) {
	svc, err := NewArgoCDProjectService(nil, types.RepoRef{}, loadTestSchema(t))
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}
	concreteSvc := svc.(*ArgoCDProjectService)

	tests := []struct {
		name        string
		input       CreateArgoCDProjectInput
		expectError bool
		errorMsg    string
	}{
		{
			name: "valid input",
			input: CreateArgoCDProjectInput{
				ProviderClusters: []string{"aws_apps-dev-1"},
				Project:          "ja_platform",
				App:              "gasolina",
				ProjectCode:      "JATPROJ111",
			},
			expectError: false,
		},
		{
			name: "valid input multiple providers",
			input: CreateArgoCDProjectInput{
				ProviderClusters: []string{"aws_apps-dev-1", "ovh_apps-dev-1", "ovh_apps-staging-1"},
				Project:          "ja_platform",
				App:              "gasolina",
				ProjectCode:      "JATPROJ111",
			},
			expectError: false,
		},
		{
			name: "missing provider_clusters",
			input: CreateArgoCDProjectInput{
				Project:     "ja_platform",
				App:         "gasolina",
				ProjectCode: "JATPROJ111",
			},
			expectError: true,
			errorMsg:    "provider_clusters",
		},
		{
			name: "invalid provider_cluster value",
			input: CreateArgoCDProjectInput{
				ProviderClusters: []string{"gcp_apps-dev-1"},
				Project:          "ja_platform",
				App:              "gasolina",
				ProjectCode:      "JATPROJ111",
			},
			expectError: true,
			errorMsg:    "must be one of the following",
		},
		{
			name: "empty provider_clusters array",
			input: CreateArgoCDProjectInput{
				ProviderClusters: []string{},
				Project:          "ja_platform",
				App:              "gasolina",
				ProjectCode:      "JATPROJ111",
			},
			expectError: true,
			errorMsg:    "at least 1 items",
		},
		{
			name: "invalid cluster for provider",
			input: CreateArgoCDProjectInput{
				ProviderClusters: []string{"aws_gpu-dev-1"},
				Project:          "ja_platform",
				App:              "gasolina",
				ProjectCode:      "JATPROJ111",
			},
			expectError: true,
			errorMsg:    "must be one of the following",
		},
		{
			// gpu-dev-1 is decommissioned — the schema enum must reject it for OVH too.
			name: "decommissioned ovh gpu-dev-1 rejected by schema",
			input: CreateArgoCDProjectInput{
				ProviderClusters: []string{"ovh_gpu-dev-1"},
				Project:          "ja_platform",
				App:              "gasolina",
				ProjectCode:      "JATPROJ111",
			},
			expectError: true,
			errorMsg:    "must be one of the following",
		},
		{
			name: "missing project",
			input: CreateArgoCDProjectInput{
				ProviderClusters: []string{"aws_apps-dev-1"},
				App:              "gasolina",
				ProjectCode:      "JATPROJ111",
			},
			expectError: true,
			errorMsg:    "project",
		},
		{
			name: "missing app",
			input: CreateArgoCDProjectInput{
				ProviderClusters: []string{"aws_apps-dev-1"},
				Project:          "ja_platform",
				ProjectCode:      "JATPROJ111",
			},
			expectError: true,
			errorMsg:    "app",
		},
		{
			name: "missing project_code",
			input: CreateArgoCDProjectInput{
				ProviderClusters: []string{"aws_apps-dev-1"},
				Project:          "ja_platform",
				App:              "gasolina",
			},
			expectError: true,
			errorMsg:    "project_code",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := concreteSvc.validateInput(tt.input)
			if tt.expectError {
				if err == nil {
					t.Error("expected error, got nil")
				} else if !strings.Contains(err.Error(), tt.errorMsg) {
					t.Errorf("expected error containing %q, got %q", tt.errorMsg, err.Error())
				}
			} else {
				if err != nil {
					t.Errorf("expected no error, got %v", err)
				}
			}
		})
	}
}

func TestGenerateAppProject(t *testing.T) {
	content := generateAppProject("ja-platform-gasolina", "ja")

	checks := []string{
		"kind: AppProject",
		"name: ja-platform-gasolina",
		"namespace: argocd",
		"description: ja-platform-gasolina project",
		"namespace: 'ja-platform-gasolina'",
		"role_ja_devops",
		"role_ja_bros",
		"role_ja_developer",
		"proj:ja-platform-gasolina:admin",
		"proj:ja-platform-gasolina:developer",
	}

	for _, check := range checks {
		if !strings.Contains(content, check) {
			t.Errorf("generateAppProject output missing %q", check)
		}
	}
}

// An ArgoCD RBAC object for applications, logs and exec is `<project>/<application>`
// — exactly one slash. ArgoCD compiles policy globs without `/` as a separator, so
// `*` already spans slashes and a three-segment pattern such as
// `<project>/*-dev-*/*` demands a literal slash no real object carries, leaving the
// grant permanently dead. Generated projects must never ship one.
func TestGenerateAppProject_PolicyObjectsAreTwoSegment(t *testing.T) {
	content := generateAppProject("ja-platform-gasolina", "ja")

	policyLine := regexp.MustCompile(`p,\s*(proj:[^,]+),\s*([^,]+),\s*([^,]+),\s*([^,]+),\s*allow`)

	matches := policyLine.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		t.Fatal("generateAppProject produced no policy lines")
	}

	for _, m := range matches {
		subject, resource, action, object := m[1], m[2], m[3], m[4]

		if got := strings.Count(object, "/"); got != 1 {
			t.Errorf("%s %s/%s: object %q has %d slashes, want exactly 1 (a three-segment glob never matches)",
				subject, resource, action, object, got)
		}
		if strings.HasPrefix(object, "/") {
			t.Errorf("%s %s/%s: object %q is missing the project name", subject, resource, action, object)
		}
		if want := "proj:ja-platform-gasolina:"; !strings.HasPrefix(subject, want) {
			t.Errorf("subject %q does not start with %q; group bindings would never match it", subject, want)
		}
		if project := strings.SplitN(object, "/", 2)[0]; project != "ja-platform-gasolina" {
			t.Errorf("%s %s/%s: object project segment %q does not match the AppProject name",
				subject, resource, action, project)
		}
	}
}

func TestGenerateApplicationSet_AWS(t *testing.T) {
	content := generateApplicationSet("aws", "ja-platform-gasolina", "jatproj111", []string{"apps-dev-1"})

	checks := []string{
		"kind: ApplicationSet",
		"name: ja-platform-gasolina",
		"eks-jatproj81-apps-dev-euwe1-1",
		"eks-jatproj81-apps-staging-euwe1-1",
		"eks-jatproj81-apps-prod-euwe1-1",
		"aws/clusters/apps-dev-1/ja-platform-gasolina/*",
		"aws/clusters/apps-staging-1/ja-platform-gasolina/*",
		"aws/clusters/apps-prod-1/ja-platform-gasolina/*",
		"jatproj111",
		"project: \"ja-platform-gasolina\"",
	}

	for _, check := range checks {
		if !strings.Contains(content, check) {
			t.Errorf("generateApplicationSet (AWS) output missing %q", check)
		}
	}

	// Should NOT contain OVH-specific generators
	if strings.Contains(content, "gpu-dev-1") {
		t.Error("AWS application set should not contain gpu-dev-1 generator")
	}
}

func TestGenerateApplicationSet_OVH(t *testing.T) {
	content := generateApplicationSet("ovh", "ja-platform-gasolina", "jatproj111", []string{"apps-dev-1"})

	if !strings.Contains(content, "ovh-jatproj81-apps-dev-fr-1") {
		t.Error("generateApplicationSet (OVH) output missing the dev generator")
	}

	// gpu-dev-1 is decommissioned — OVH application sets must not reference it.
	if strings.Contains(content, "gpu-dev-1") || strings.Contains(content, "gpu-jatproj81") {
		t.Error("OVH application set should not contain gpu-dev-1 generator")
	}
}

func TestGenerateApplicationSet_OVH_ToolsProd(t *testing.T) {
	content := generateApplicationSet("ovh", "ja-platform-gasolina", "jatproj111", []string{"tools-prod-1"})

	if !strings.Contains(content, "ovh/clusters/tools-prod-1/ja-platform-gasolina/*") {
		t.Error("OVH with tools-prod-1 cluster should contain tools-prod-1 generator")
	}
	if !strings.Contains(content, `clusterName: "in-cluster"`) {
		t.Error("tools-prod-1 generator should use in-cluster as clusterName")
	}
}

func TestGenerateApplicationSet_AWS_ToolsProd(t *testing.T) {
	content := generateApplicationSet("aws", "ja-platform-gasolina", "jatproj111", []string{"tools-prod-1"})

	if !strings.Contains(content, "aws/clusters/tools-prod-1/ja-platform-gasolina/*") {
		t.Error("AWS with tools-prod-1 cluster should contain tools-prod-1 generator")
	}
	if !strings.Contains(content, `clusterName: "in-cluster"`) {
		t.Error("tools-prod-1 generator should use in-cluster as clusterName")
	}
}

// applicationSetYAML mirrors the ApplicationSet structure enough to validate
// that generators parse correctly and the YAML is well-formed.
type applicationSetYAML struct {
	Spec struct {
		Generators []struct {
			Git struct {
				Directories []struct {
					Path string `yaml:"path"`
				} `yaml:"directories"`
				Values map[string]string `yaml:"values"`
			} `yaml:"git"`
		} `yaml:"generators"`
	} `yaml:"spec"`
}

// TestGenerateApplicationSet_ValidYAML verifies that every provider/cluster
// combination produces structurally valid YAML with the correct number of
// generators and no tab characters.
func TestGenerateApplicationSet_ValidYAML(t *testing.T) {
	tests := []struct {
		name           string
		provider       string
		clusters       []string
		wantGenerators int
	}{
		{"aws_no_tools", "aws", []string{"apps-dev-1"}, 3},
		{"aws_with_tools", "aws", []string{"apps-dev-1", "tools-prod-1"}, 4},
		{"ovh_no_tools", "ovh", []string{"apps-dev-1"}, 3},
		{"ovh_with_tools", "ovh", []string{"apps-dev-1", "tools-prod-1"}, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := generateApplicationSet(tt.provider, "ja-platform-test", "jatproj99", tt.clusters)

			if strings.Contains(content, "\t") {
				t.Error("generated YAML contains tab characters")
			}

			var parsed applicationSetYAML
			if err := yaml.Unmarshal([]byte(content), &parsed); err != nil {
				t.Fatalf("invalid YAML: %v\n---\n%s", err, content)
			}

			got := len(parsed.Spec.Generators)
			if got != tt.wantGenerators {
				t.Errorf("generators count = %d, want %d", got, tt.wantGenerators)
			}
		})
	}
}

func TestGenerateNamespace(t *testing.T) {
	content := generateNamespace("ja-platform-gasolina", "ja", "ja-platform", "JAT-PRO-J111")

	checks := []string{
		"kind: Namespace",
		"name: ja-platform-gasolina",
		"group: ja",
		"project: ja-platform",
		"ProjectCode: JAT-PRO-J111",
	}

	for _, check := range checks {
		if !strings.Contains(content, check) {
			t.Errorf("generateNamespace output missing %q", check)
		}
	}

	// Verify valid YAML and no tabs
	if strings.Contains(content, "\t") {
		t.Error("generated namespace YAML contains tab characters")
	}

	var parsed map[string]interface{}
	if err := yaml.Unmarshal([]byte(content), &parsed); err != nil {
		t.Fatalf("invalid YAML: %v\n---\n%s", err, content)
	}

	// Verify 2-space indentation under metadata (name should be at column 2)
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		if trimmed == "" {
			continue
		}
		if indent%2 != 0 {
			t.Errorf("odd indentation (%d spaces) on line: %q", indent, line)
		}
		if indent > 4 {
			t.Errorf("excessive indentation (%d spaces) on line: %q", indent, line)
		}
	}
}

func TestGenerateArtifactorySecret_AWS(t *testing.T) {
	content := generateArtifactorySecret("aws", "ja-platform-gasolina", "ja", "apps-dev-1")

	checks := []string{
		"kind: InfisicalSecret",
		"namespace: ja-platform-gasolina",
		"awsIamAuth:",
		"identityId: 47f1be64-7f5d-4360-bbaf-2ffbbfe2ac78",
		"envSlug: dev",
		"projectSlug: ja",
		"secretType: kubernetes.io/dockerconfigjson",
	}

	for _, check := range checks {
		if !strings.Contains(content, check) {
			t.Errorf("generateArtifactorySecret (AWS dev) output missing %q", check)
		}
	}

	if strings.Contains(content, "universalAuth") {
		t.Error("AWS secret should not use universalAuth")
	}
}

func TestGenerateArtifactorySecret_OVH(t *testing.T) {
	content := generateArtifactorySecret("ovh", "ja-platform-gasolina", "ja", "apps-dev-1")

	checks := []string{
		"universalAuth:",
		"universal-auth-credentials",
		"envSlug: dev",
		"projectSlug: ja",
	}

	for _, check := range checks {
		if !strings.Contains(content, check) {
			t.Errorf("generateArtifactorySecret (OVH) output missing %q", check)
		}
	}

	if strings.Contains(content, "awsIamAuth") {
		t.Error("OVH secret should not use awsIamAuth")
	}
}

func TestGenerateArtifactorySecret_StagingIdentity(t *testing.T) {
	content := generateArtifactorySecret("aws", "ja-platform-gasolina", "ja", "apps-staging-1")

	if !strings.Contains(content, "identityId: 2ee5b5fb-fcb6-4b41-a97d-8e63f62ea506") {
		t.Error("apps-staging-1 should use staging identity ID")
	}
	if !strings.Contains(content, "envSlug: staging") {
		t.Error("apps-staging-1 should use staging env slug")
	}
}

func TestGenerateArtifactorySecret_ProdIdentity(t *testing.T) {
	content := generateArtifactorySecret("aws", "ja-platform-gasolina", "ja", "apps-prod-1")

	if !strings.Contains(content, "identityId: bba27dda-14f8-4287-a5e4-8179b21e6553") {
		t.Error("apps-prod-1 should use prod identity ID")
	}
	if !strings.Contains(content, "envSlug: prod") {
		t.Error("apps-prod-1 should use prod env slug")
	}
}

func TestCreateProject_Success(t *testing.T) {
	mock := &mockGitHubServiceForArgoCDProject{
		isRepoAllowed: true,
	}

	svc, err := NewArgoCDProjectService(mock, types.RepoRef{Owner: "test", Repo: "argocd"}, loadTestSchema(t))
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	output, err := svc.CreateProject(context.Background(), CreateArgoCDProjectInput{
		ProviderClusters: []string{"aws_apps-dev-1"},
		Project:          "ja_platform",
		App:              "gasolina",
		ProjectCode:      "JATPROJ111",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if output.PRNumber != 42 {
		t.Errorf("expected PR number 42, got %d", output.PRNumber)
	}

	// Should create 4 files: app-project, application-set, namespace, artifactory-secret
	if len(mock.createdFiles) != 4 {
		t.Errorf("expected 4 files created, got %d", len(mock.createdFiles))
	}

	if len(output.FilesCreated) != 4 {
		t.Errorf("expected 4 files in output, got %d", len(output.FilesCreated))
	}

	// Verify file paths
	expectedPaths := []string{
		"aws/projects/ja-platform-gasolina/app-project.yaml",
		"aws/projects/ja-platform-gasolina/application-set.yaml",
		"aws/clusters/apps-dev-1/ja-platform-gasolina/namespaces-config/namespace.yaml",
		"aws/clusters/apps-dev-1/ja-platform-gasolina/namespaces-config/artifactory-secret.yaml",
	}
	for i, expected := range expectedPaths {
		if mock.createdFiles[i].Path != expected {
			t.Errorf("file %d: expected path %q, got %q", i, expected, mock.createdFiles[i].Path)
		}
	}

	// Verify PR title
	if mock.createdPRTitle != "feat(ja-platform-gasolina): create argocd project" {
		t.Errorf("unexpected PR title: %q", mock.createdPRTitle)
	}

	// Verify labels — 5 base + 1 provider = 6
	if len(mock.addedLabels) != 6 {
		t.Errorf("expected 6 labels, got %d: %v", len(mock.addedLabels), mock.addedLabels)
	}
}

func TestCreateProject_MultipleClusters(t *testing.T) {
	mock := &mockGitHubServiceForArgoCDProject{
		isRepoAllowed: true,
	}

	svc, err := NewArgoCDProjectService(mock, types.RepoRef{Owner: "test", Repo: "argocd"}, loadTestSchema(t))
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	output, err := svc.CreateProject(context.Background(), CreateArgoCDProjectInput{
		ProviderClusters: []string{"aws_apps-dev-1", "aws_apps-staging-1", "aws_apps-prod-1"},
		Project:          "ja_platform",
		App:              "gasolina",
		ProjectCode:      "JATPROJ111",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	// 2 project files + 2 per cluster * 3 clusters = 8
	if len(mock.createdFiles) != 8 {
		t.Errorf("expected 8 files created, got %d", len(mock.createdFiles))
	}

	if len(output.FilesCreated) != 8 {
		t.Errorf("expected 8 files in output, got %d", len(output.FilesCreated))
	}
}

func TestCreateProject_MultipleProviders(t *testing.T) {
	mock := &mockGitHubServiceForArgoCDProject{
		isRepoAllowed: true,
	}

	svc, err := NewArgoCDProjectService(mock, types.RepoRef{Owner: "test", Repo: "argocd"}, loadTestSchema(t))
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	output, err := svc.CreateProject(context.Background(), CreateArgoCDProjectInput{
		ProviderClusters: []string{"aws_apps-dev-1", "ovh_apps-dev-1"},
		Project:          "ja_platform",
		App:              "gasolina",
		ProjectCode:      "JATPROJ111",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	// aws: 2 project + 2*1 cluster = 4; ovh: 2 project + 2*1 cluster = 4; total = 8
	if len(mock.createdFiles) != 8 {
		t.Errorf("expected 8 files created, got %d", len(mock.createdFiles))
	}

	if len(output.FilesCreated) != 8 {
		t.Errorf("expected 8 files in output, got %d", len(output.FilesCreated))
	}

	// Verify labels — 5 base + 2 providers = 7
	if len(mock.addedLabels) != 7 {
		t.Errorf("expected 7 labels, got %d: %v", len(mock.addedLabels), mock.addedLabels)
	}

	// gpu-dev-1 is decommissioned — no generated file should reference it.
	for _, f := range mock.createdFiles {
		if strings.Contains(f.Path, "gpu-dev-1") {
			t.Errorf("no file should reference decommissioned gpu-dev-1, got %q", f.Path)
		}
	}
}

func TestCreateProject_RepoNotAllowed(t *testing.T) {
	mock := &mockGitHubServiceForArgoCDProject{
		isRepoAllowed: false,
	}

	svc, err := NewArgoCDProjectService(mock, types.RepoRef{Owner: "test", Repo: "argocd"}, loadTestSchema(t))
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	_, err = svc.CreateProject(context.Background(), CreateArgoCDProjectInput{
		ProviderClusters: []string{"aws_apps-dev-1"},
		Project:          "ja_platform",
		App:              "gasolina",
		ProjectCode:      "JATPROJ111",
	})

	if !errors.Is(err, types.ErrRepoNotAllowed) {
		t.Errorf("expected ErrRepoNotAllowed, got %v", err)
	}
}

func TestCreateProject_ValidationError(t *testing.T) {
	mock := &mockGitHubServiceForArgoCDProject{
		isRepoAllowed: true,
	}

	svc, err := NewArgoCDProjectService(mock, types.RepoRef{Owner: "test", Repo: "argocd"}, loadTestSchema(t))
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	_, err = svc.CreateProject(context.Background(), CreateArgoCDProjectInput{
		ProviderClusters: []string{"gcp_apps-dev-1"}, // invalid provider_cluster
		Project:          "ja_platform",
		App:              "gasolina",
		ProjectCode:      "JATPROJ111",
	})

	if err == nil {
		t.Error("expected validation error, got nil")
	}
}

func TestCreateProject_CreateBranchFailure(t *testing.T) {
	mock := &mockGitHubServiceForArgoCDProject{
		isRepoAllowed:   true,
		createBranchErr: errors.New("branch exists"),
	}

	svc, err := NewArgoCDProjectService(mock, types.RepoRef{Owner: "test", Repo: "argocd"}, loadTestSchema(t))
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	_, err = svc.CreateProject(context.Background(), CreateArgoCDProjectInput{
		ProviderClusters: []string{"aws_apps-dev-1"},
		Project:          "ja_platform",
		App:              "gasolina",
		ProjectCode:      "JATPROJ111",
	})

	if err == nil {
		t.Error("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "failed to create branch") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestCreateProject_CreateFileFailure_CleansBranch(t *testing.T) {
	mock := &mockGitHubServiceForArgoCDProject{
		isRepoAllowed: true,
		createFileErr: errors.New("file create failed"),
	}

	svc, err := NewArgoCDProjectService(mock, types.RepoRef{Owner: "test", Repo: "argocd"}, loadTestSchema(t))
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	_, err = svc.CreateProject(context.Background(), CreateArgoCDProjectInput{
		ProviderClusters: []string{"aws_apps-dev-1"},
		Project:          "ja_platform",
		App:              "gasolina",
		ProjectCode:      "JATPROJ111",
	})

	if err == nil {
		t.Error("expected error, got nil")
	}

	// Verify branch cleanup was attempted
	if len(mock.deletedBranches) != 1 {
		t.Errorf("expected 1 branch cleanup, got %d", len(mock.deletedBranches))
	}
}

func TestCreateProject_CreatePRFailure_CleansBranch(t *testing.T) {
	mock := &mockGitHubServiceForArgoCDProject{
		isRepoAllowed: true,
		createPRErr:   errors.New("PR create failed"),
	}

	svc, err := NewArgoCDProjectService(mock, types.RepoRef{Owner: "test", Repo: "argocd"}, loadTestSchema(t))
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	_, err = svc.CreateProject(context.Background(), CreateArgoCDProjectInput{
		ProviderClusters: []string{"aws_apps-dev-1"},
		Project:          "ja_platform",
		App:              "gasolina",
		ProjectCode:      "JATPROJ111",
	})

	if err == nil {
		t.Error("expected error, got nil")
	}

	// Verify branch cleanup was attempted
	if len(mock.deletedBranches) != 1 {
		t.Errorf("expected 1 branch cleanup, got %d", len(mock.deletedBranches))
	}
}

func TestGetIdentityIDAndEnvSlug(t *testing.T) {
	tests := []struct {
		cluster    string
		identityID string
		envSlug    string
	}{
		{"apps-dev-1", "47f1be64-7f5d-4360-bbaf-2ffbbfe2ac78", "dev"},
		{"apps-staging-1", "2ee5b5fb-fcb6-4b41-a97d-8e63f62ea506", "staging"},
		{"apps-prod-1", "bba27dda-14f8-4287-a5e4-8179b21e6553", "prod"},
		{"tools-prod-1", "bba27dda-14f8-4287-a5e4-8179b21e6553", "prod"},
	}

	for _, tt := range tests {
		t.Run(tt.cluster, func(t *testing.T) {
			id, slug := getIdentityIDAndEnvSlug(tt.cluster)
			if id != tt.identityID {
				t.Errorf("identityID: got %q, want %q", id, tt.identityID)
			}
			if slug != tt.envSlug {
				t.Errorf("envSlug: got %q, want %q", slug, tt.envSlug)
			}
		})
	}
}

func TestGetClusterNames(t *testing.T) {
	aws := getClusterNames("aws")
	if aws.Dev != "eks-jatproj81-apps-dev-euwe1-1" {
		t.Errorf("AWS dev cluster: got %q", aws.Dev)
	}

	ovh := getClusterNames("ovh")
	if ovh.Dev != "ovh-jatproj81-apps-dev-fr-1" {
		t.Errorf("OVH dev cluster: got %q", ovh.Dev)
	}
}

func TestParseProviderClusters(t *testing.T) {
	tests := []struct {
		name        string
		input       []string
		wantMap     map[string][]string
		expectError bool
		errorMsg    string
	}{
		{
			name:    "single provider single cluster",
			input:   []string{"aws_apps-dev-1"},
			wantMap: map[string][]string{"aws": {"apps-dev-1"}},
		},
		{
			name:  "single provider multiple clusters",
			input: []string{"aws_apps-dev-1", "aws_apps-staging-1", "aws_apps-prod-1"},
			wantMap: map[string][]string{
				"aws": {"apps-dev-1", "apps-staging-1", "apps-prod-1"},
			},
		},
		{
			name:  "multiple providers",
			input: []string{"aws_apps-dev-1", "ovh_apps-dev-1", "ovh_apps-staging-1"},
			wantMap: map[string][]string{
				"aws": {"apps-dev-1"},
				"ovh": {"apps-dev-1", "apps-staging-1"},
			},
		},
		{
			name:        "missing underscore separator",
			input:       []string{"awsapps-dev-1"},
			expectError: true,
			errorMsg:    "invalid provider_cluster format",
		},
		{
			name:        "unknown provider",
			input:       []string{"gcp_apps-dev-1"},
			expectError: true,
			errorMsg:    "unknown provider",
		},
		{
			name:        "unknown cluster for provider",
			input:       []string{"aws_gpu-dev-1"},
			expectError: true,
			errorMsg:    "unknown cluster",
		},
		{
			// gpu-dev-1 is decommissioned — rejected for OVH too now.
			name:        "decommissioned ovh gpu-dev-1 rejected",
			input:       []string{"ovh_gpu-dev-1"},
			expectError: true,
			errorMsg:    "unknown cluster",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := parseProviderClusters(tt.input)
			if tt.expectError {
				if err == nil {
					t.Error("expected error, got nil")
				} else if !strings.Contains(err.Error(), tt.errorMsg) {
					t.Errorf("expected error containing %q, got %q", tt.errorMsg, err.Error())
				}
			} else {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				for provider, wantClusters := range tt.wantMap {
					gotClusters, ok := result[provider]
					if !ok {
						t.Errorf("missing provider %q in result", provider)
						continue
					}
					if len(gotClusters) != len(wantClusters) {
						t.Errorf("provider %q: got %d clusters, want %d", provider, len(gotClusters), len(wantClusters))
						continue
					}
					for i, want := range wantClusters {
						if gotClusters[i] != want {
							t.Errorf("provider %q cluster %d: got %q, want %q", provider, i, gotClusters[i], want)
						}
					}
				}
			}
		})
	}
}
