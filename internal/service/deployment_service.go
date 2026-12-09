package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/service/prutil"
	"github.com/justadvancetechnology/ja-platform-api/internal/types"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// DeploymentServiceInterface defines generic application deployment operations.
// Implementations are backend-specific (e.g., ArgoCD) but consumers never reference the backend.
type DeploymentServiceInterface interface {
	ListApps(ctx context.Context, input ListAppsInput) (*ListAppsOutput, error)
	GetAppDetail(ctx context.Context, input GetAppDetailInput) (*GetAppDetailOutput, error)
	CreateApp(ctx context.Context, input CreateAppInput) (*CreateAppOutput, error)
	UpdateApp(ctx context.Context, input UpdateAppInput) (*UpdateAppOutput, error)
	SyncApp(ctx context.Context, input SyncAppInput) (*SyncAppOutput, error)
	ReleaseList(ctx context.Context, input ReleaseListInput) (*ReleaseListOutput, error)
	ReleaseGet(ctx context.Context, input ReleaseGetInput) (*ReleaseGetOutput, error)
	Inspect(ctx context.Context, input InspectInput) (*InspectOutput, error)
	Status(ctx context.Context, input StatusInput) (*StatusOutput, error)
	ResourceList(ctx context.Context, input ResourceListInput) (*ResourceListOutput, error)
	ResourceGet(ctx context.Context, input ResourceGetInput) (*ResourceGetOutput, error)
	ResourceUpdate(ctx context.Context, input ResourceUpdateInput) (*ResourceUpdateOutput, error)
	ResourceCreate(ctx context.Context, input ResourceCreateInput) (*ResourceCreateOutput, error)

	// Unified file management
	FileGet(ctx context.Context, input FileGetInput) (*FileGetOutput, error)
	FileUpdate(ctx context.Context, input FileUpdateInput) (*FileUpdateOutput, error)
	FileCreate(ctx context.Context, input FileCreateInput) (*FileCreateOutput, error)
	FileDelete(ctx context.Context, input FileDeleteInput) (*FileDeleteOutput, error)
}

// ArgoApp holds the name and destination cluster of an ArgoCD application.
type ArgoApp struct {
	Name    string
	Cluster string // spec.destination.name as reported by ArgoCD
}

// findArgoApp searches apps for one matching the given cluster (spec.destination.name) and
// app name suffix. Returns (name, nil) on success. On no match, the error includes a hint
// listing any other clusters where the app name was found, to help diagnose cluster name mismatches.
func findArgoApp(apps []ArgoApp, cluster, appName string) (string, error) {
	suffix := "-" + appName
	var matches []string
	for _, app := range apps {
		if app.Cluster == cluster && strings.HasSuffix(app.Name, suffix) {
			matches = append(matches, app.Name)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("ambiguous: %d applications match %q on cluster %q: %v", len(matches), appName, cluster, matches)
	}

	// Not found on this cluster — check other clusters for a helpful hint.
	seen := make(map[string]bool)
	var otherClusters []string
	for _, app := range apps {
		if strings.HasSuffix(app.Name, suffix) && app.Cluster != cluster && !seen[app.Cluster] {
			seen[app.Cluster] = true
			otherClusters = append(otherClusters, app.Cluster)
		}
	}
	if len(otherClusters) > 0 {
		return "", fmt.Errorf("no application %q found on cluster %q (searched %d apps); found on: %v — check --cluster", appName, cluster, len(apps), otherClusters)
	}
	return "", types.NewArgoAppNotFoundError(fmt.Sprintf("no application found matching %q on cluster %q (searched %d apps)", appName, cluster, len(apps)))
}

// SyncClientInterface abstracts the deployment backend's sync API.
// Defined in the service package (where consumed), not the client package.
type SyncClientInterface interface {
	SyncApp(ctx context.Context, appName string, prune, dryRun bool) (*SyncResult, error)
	GetAppStatus(ctx context.Context, appName string) (*AppStatus, error)
	// ListApps returns apps matching the given project filter, including destination cluster.
	ListApps(ctx context.Context, project string) ([]ArgoApp, error)
	// GetManifests returns the rendered K8s manifests for an application.
	GetManifests(ctx context.Context, appName string) ([]RawManifest, error)
}

// RawManifest is a single rendered K8s manifest from the deployment backend.
type RawManifest struct {
	Kind      string
	Name      string
	Namespace string
	Content   map[string]interface{} // the full manifest as a map
}

// SyncResult holds the result of a sync operation.
type SyncResult struct {
	Status   string
	Revision string
}

// AppStatus holds the status of an application.
type AppStatus struct {
	SyncStatus   string
	HealthStatus string
	Revision     string
}

// DeploymentService implements DeploymentServiceInterface using ArgoCD as the backend.
// Git-based operations (create, update) write to the GitOps repo via GitHub.
// Sync operations call the deployment backend's REST API (per-provider).
type DeploymentService struct {
	github          GitHubServiceInterface
	k8sConfigSvc    K8sConfigurationServiceInterface
	gitOpsRepo      types.RepoRef
	syncClients     map[string]SyncClientInterface // keyed by provider (e.g., "aws", "ovh")
	helmChartSvc    HelmChartServiceInterface
	createValidator *util.SchemaValidator
	updateValidator *util.SchemaValidator
	syncValidator   *util.SchemaValidator
	logger          zerolog.Logger
}

// NewDeploymentService creates a new deployment service.
// syncClients maps provider names (e.g., "aws", "ovh") to their ArgoCD API clients.
// helmChartSvc is optional — if provided, UpdateApp validates values against chart schemas.
// Returns DeploymentServiceInterface (not concrete type) per codebase convention.
func NewDeploymentService(
	gh GitHubServiceInterface,
	k8sConfigSvc K8sConfigurationServiceInterface,
	gitOpsRepo types.RepoRef,
	syncClients map[string]SyncClientInterface,
	helmChartSvc HelmChartServiceInterface,
	createSchema []byte,
	updateSchema []byte,
	syncSchema []byte,
) (DeploymentServiceInterface, error) {
	createValidator, err := util.NewSchemaValidatorFromContent(createSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to create app schema validator: %w", err)
	}
	updateValidator, err := util.NewSchemaValidatorFromContent(updateSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to create update schema validator: %w", err)
	}
	syncValidator, err := util.NewSchemaValidatorFromContent(syncSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to create sync schema validator: %w", err)
	}
	return &DeploymentService{
		github:          gh,
		k8sConfigSvc:    k8sConfigSvc,
		gitOpsRepo:      gitOpsRepo,
		syncClients:     syncClients,
		helmChartSvc:    helmChartSvc,
		createValidator: createValidator,
		updateValidator: updateValidator,
		syncValidator:   syncValidator,
		logger:          log.With().Str("service", "deployment").Logger(),
	}, nil
}

// resolveBranchForPR resolves the target branch for a write operation.
func (svc *DeploymentService) resolveBranchForPR(
	ctx context.Context, prNumber int, projectID, appName string,
) (branch, baseBranch string, cleanup func(), err error) {
	newBranchName := ""
	if prNumber == 0 {
		newBranchName = svc.buildDeployBranchName(projectID, appName)
	}
	return prutil.ResolveBranch(
		ctx, svc.github,
		svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo,
		prNumber,
		newBranchName,
	)
}

// finalizePR creates a new PR or appends to an existing one.
func (svc *DeploymentService) finalizePR(
	ctx context.Context, prNumber int, draft bool,
	title, summaryLine, branch, baseBranch string,
	labels []string, autoMerge bool,
) (finalPRNumber int, prURL string, err error) {
	return prutil.Finalize(
		ctx, svc.github,
		svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo,
		prNumber, draft,
		title, summaryLine, branch, baseBranch,
		labels, autoMerge,
	)
}

// resolveReadBranch returns the PR's head branch if prNumber > 0, else "".
func (svc *DeploymentService) resolveReadBranch(ctx context.Context, prNumber int) (string, error) {
	return prutil.ResolveReadBranch(
		ctx, svc.github,
		svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo,
		prNumber,
	)
}

// fetchAppFileChart reads the ArgoCD Application manifest and extracts chart info.
// Returns nil if the app file doesn't exist or contains no chart source.
func (svc *DeploymentService) fetchAppFileChart(ctx context.Context, appFilePath, branch string) *util.HelmChartInfo {
	if appFilePath == "" {
		return nil
	}
	content, _, err := svc.github.GetFile(ctx, svc.gitOpsRepo.Owner, svc.gitOpsRepo.Repo, appFilePath, branch)
	if err != nil {
		return nil
	}
	name, repo, version := parseArgoSourceChart(content)
	if name == "" {
		return nil
	}
	return &util.HelmChartInfo{
		Name:    name,
		Repo:    repo,
		Version: version,
	}
}
