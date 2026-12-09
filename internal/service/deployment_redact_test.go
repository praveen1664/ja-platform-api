package service

import (
	"context"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/service/fileformat"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
)

// capturingGitHub wraps mockGitHubForFileGet and records the content passed to
// UpdateFile, so tests can assert that the real (unredacted) value is committed
// even though the API response redacts it.
type capturingGitHub struct {
	*mockGitHubForFileGet
	lastUpdateContent string
}

func (m *capturingGitHub) UpdateFile(_ context.Context, _, _, _, content, _, _, _ string) error {
	m.lastUpdateContent = content
	return nil
}

// findChange returns the ValueChange with the given path, or nil if absent.
func findChange(changes []fileformat.ValueChange, path string) *fileformat.ValueChange {
	for i := range changes {
		if changes[i].Path == path {
			return &changes[i]
		}
	}
	return nil
}

const redactTestValues = "replicaCount: 1\ndb_password: oldsecret\n"

func newCapturingGitHub(filePath, content string) *capturingGitHub {
	return &capturingGitHub{
		mockGitHubForFileGet: &mockGitHubForFileGet{
			files: map[string]string{filePath: content},
		},
	}
}

// assertSecretRedacted verifies the secret change is redacted in the response
// while the non-secret change is left intact.
func assertSecretRedacted(t *testing.T, changes []fileformat.ValueChange) {
	t.Helper()

	secret := findChange(changes, "db_password")
	if secret == nil {
		t.Fatalf("expected a change for db_password, got %+v", changes)
	}
	if secret.Previous != fileformat.RedactedValue {
		t.Errorf("db_password Previous = %v, want %q", secret.Previous, fileformat.RedactedValue)
	}
	if secret.New != fileformat.RedactedValue {
		t.Errorf("db_password New = %v, want %q", secret.New, fileformat.RedactedValue)
	}

	plain := findChange(changes, "replicaCount")
	if plain == nil {
		t.Fatalf("expected a change for replicaCount, got %+v", changes)
	}
	if plain.New == fileformat.RedactedValue {
		t.Error("replicaCount New should not be redacted")
	}
}

func TestResourceUpdate_RedactsSecretsInResponse(t *testing.T) {
	filePath := "aws/clusters/apps-dev-1/proj81/myapp/config.yaml"
	gh := newCapturingGitHub(filePath, redactTestValues)
	svc := newTestDeploymentService(gh, &MockK8sConfigService{})

	out, err := svc.ResourceUpdate(context.Background(), ResourceUpdateInput{
		Provider: "aws", Cluster: "apps-dev-1", ProjectID: "proj81", AppName: "myapp",
		File: "config.yaml",
		Set:  []string{"replicaCount=3", "db_password=newsecret"},
	})
	if err != nil {
		t.Fatalf("ResourceUpdate() error = %v", err)
	}

	assertSecretRedacted(t, out.Changes)

	// The real secret must still be committed to git, only the response is redacted.
	if !strings.Contains(gh.lastUpdateContent, "newsecret") {
		t.Errorf("committed content lost the real secret value: %q", gh.lastUpdateContent)
	}
	if strings.Contains(gh.lastUpdateContent, fileformat.RedactedValue) {
		t.Errorf("committed content was redacted, should keep real value: %q", gh.lastUpdateContent)
	}
}

func TestFileUpdate_RedactsSecretsInResponse(t *testing.T) {
	filePath := "aws/clusters/apps-dev-1/proj81/myapp/config.yaml"
	gh := newCapturingGitHub(filePath, redactTestValues)
	svc := newTestDeploymentService(gh, &MockK8sConfigService{})

	out, err := svc.FileUpdate(context.Background(), FileUpdateInput{
		Provider: "aws", Cluster: "apps-dev-1", ProjectID: "proj81", AppName: "myapp",
		File: "config.yaml",
		Set:  []string{"replicaCount=3", "db_password=newsecret"},
	})
	if err != nil {
		t.Fatalf("FileUpdate() error = %v", err)
	}

	assertSecretRedacted(t, out.Changes)

	if !strings.Contains(gh.lastUpdateContent, "newsecret") {
		t.Errorf("committed content lost the real secret value: %q", gh.lastUpdateContent)
	}
}

func TestUpdateApp_RedactsSecretsInResponse(t *testing.T) {
	filePath := "aws/clusters/apps-dev-1/proj81/myapp/values.yaml"
	gh := newCapturingGitHub(filePath, redactTestValues)

	k8sCfg := &MockK8sConfigService{
		GetByIDFunc: func(_ context.Context, _ string) (*domain.K8sConfiguration, error) {
			return &domain.K8sConfiguration{Group: "proj", Apps: []domain.K8sApp{
				{Name: "myapp", Cluster: "apps-dev-1", Provider: "aws"},
			}}, nil
		},
	}

	updateSchema := loadDeployTestSchema(t, "update-app.request.schema.json")
	dummySchema := []byte(`{"type":"object"}`)
	svcIface, err := NewDeploymentService(gh, k8sCfg, types.RepoRef{Owner: "justadvancetechnology", Repo: "argocd"}, nil, nil, dummySchema, updateSchema, dummySchema)
	if err != nil {
		t.Fatalf("NewDeploymentService() error = %v", err)
	}

	out, err := svcIface.(*DeploymentService).UpdateApp(context.Background(), UpdateAppInput{
		Provider: "aws", Cluster: "apps-dev-1", ProjectID: "proj81", AppName: "myapp",
		Set: []string{"replicaCount=3", "db_password=newsecret"},
	})
	if err != nil {
		t.Fatalf("UpdateApp() error = %v", err)
	}

	assertSecretRedacted(t, out.Changes)

	if !strings.Contains(gh.lastUpdateContent, "newsecret") {
		t.Errorf("committed content lost the real secret value: %q", gh.lastUpdateContent)
	}
}
