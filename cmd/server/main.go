// Package main implements the JAS REST API server.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/client/argocd"
	"github.com/justadvancetechnology/ja-platform-api/internal/client/github"
	"github.com/justadvancetechnology/ja-platform-api/internal/client/kube"
	"github.com/justadvancetechnology/ja-platform-api/internal/client/notion"
	"github.com/justadvancetechnology/ja-platform-api/internal/config"
	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/http/handler"
	"github.com/justadvancetechnology/ja-platform-api/internal/middleware"
	"github.com/justadvancetechnology/ja-platform-api/internal/openapi"
	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
	"github.com/justadvancetechnology/ja-platform-api/internal/repository"
	"github.com/justadvancetechnology/ja-platform-api/internal/secrets/infisical"
	"github.com/justadvancetechnology/ja-platform-api/internal/service"
	"github.com/justadvancetechnology/ja-platform-api/internal/skills"
	"github.com/justadvancetechnology/ja-platform-api/schemas"
)

// Server and dependency timeouts, named so they sit together rather than being scattered
// through 400 lines of wiring.
const (
	userResolverCacheTTL = 5 * time.Minute
	serviceKeyRefreshTTL = 5 * time.Minute
	serverReadTimeout    = 30 * time.Second
	serverReadHeaderTO   = 10 * time.Second
	shutdownGracePeriod  = 30 * time.Second
	maxRequestBodyBytes  = 2 * 1024 * 1024 // 2MB: PR bodies and file contents
)

func main() {
	// Initialize zerolog
	// Configure pretty logging for development (can be changed to JSON for production)
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339})

	// Load .env file first (before checking DEBUG)
	// Ignore error if file doesn't exist - that's fine, env vars can come from shell
	_ = godotenv.Load()

	// Set global log level (can be configured via DEBUG environment variable)
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	if os.Getenv("DEBUG") == "true" {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
		log.Debug().Msg("Debug logging enabled")
	}

	// Load configuration from environment
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load configuration")
		return
	}

	// Create Infisical client early — needed to load secrets before other services
	secretsStore := infisical.New(cfg.InfisicalURL, cfg.InfisicalClientID, cfg.InfisicalClientSecret)
	log.Info().Str("infisical_url", cfg.InfisicalURL).Msg("Secrets service initialized")

	// Load API secrets from Infisical (required — no env var fallback)
	if secretsErr := config.LoadSecrets(context.Background(), cfg, secretsStore); secretsErr != nil {
		log.Fatal().Err(secretsErr).Msg("Failed to load secrets from secret store")
		return
	}

	// Create GitHub client (key loaded from secret store)
	if cfg.GitHub.PrivateKey == "" {
		log.Fatal().Msg("GitHub private key not loaded — check secret store configuration")
		return
	}
	ghClient, err := github.NewClientFromAppKey(
		cfg.GitHub.AppID,
		cfg.GitHub.InstallationID,
		[]byte(cfg.GitHub.PrivateKey),
	)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create GitHub client")
		return
	}
	log.Info().
		Int64("app_id", cfg.GitHub.AppID).
		Int64("installation_id", cfg.GitHub.InstallationID).
		Msg("GitHub App client initialized")

	// Create GitHub service abstraction with allowed repositories
	githubService := service.NewGitHubService(ghClient, cfg.AllowedRepos)

	// Create K8s configuration repository and service for GitOps structure
	k8sConfigurationRepo := repository.NewK8sConfigurationRepository()
	k8sConfigurationService := service.NewK8sConfigurationService(
		githubService,
		k8sConfigurationRepo,
		cfg.GitOpsRepo.Owner,
		cfg.GitOpsRepo.Repo,
		"", // Use default branch (main)
	)
	// Create project repository and service for infrastructure structure
	// Schema loading order:
	// 1. Local: schemas/project.schema.json (for development)
	// 2. Remote: GitHub repo at .schemas/project.schema.json (production)
	remoteSchemaPath := ".schemas/project.schema.json"
	localSchemaPath := "schemas/project.schema.json"

	projectRepo := repository.NewProjectRepository()
	projectService, err := service.NewProjectService(
		githubService,
		projectRepo,
		cfg.InfraRepo.Owner,
		cfg.InfraRepo.Repo,
		"", // Use default branch (main)
		remoteSchemaPath,
		localSchemaPath,
	)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create project service")
		return
	}

	// Build initial RBAC policy (best-effort — empty policy = deny all, safe default)
	var initialProjects []domain.Project
	if projects, listErr := projectService.ListAll(context.Background()); listErr != nil {
		log.Warn().Err(listErr).Msg("Failed to load initial projects for RBAC policy, starting with empty policy")
	} else {
		initialProjects = projects
	}
	rbacSvc := rbac.NewService(initialProjects)
	projectService.AddCacheListener(rbacSvc.OnProjectCacheRefresh)
	authzService := service.NewAuthorizationService(rbacSvc)

	rbacHandler := handler.NewRBACHandler(rbacSvc)
	k8sConfigurationHandler := handler.NewK8sConfigurationHandler(k8sConfigurationService, authzService)
	projectHandler := handler.NewProjectHandler(projectService, authzService, schemas.UpdateProjectConfig)
	log.Info().
		Str("owner", cfg.InfraRepo.Owner).
		Str("repo", cfg.InfraRepo.Repo).
		Str("remote_schema", remoteSchemaPath).
		Str("local_schema", localSchemaPath).
		Msg("Project service initialized")

	// Create pull request monitor (supports both GitOps and Infra repositories)
	prService := service.NewPullRequestService(githubService, cfg.GitOpsRepo, cfg.InfraRepo)
	prMonitorHandler := handler.NewPullRequestMonitorHandler(prService, authzService)

	// Create Helm chart service (for fetching chart schemas from Helm repositories)
	// By default all HTTPS repos are allowed. Set ALLOWED_HELM_REPOS to restrict.
	var allowedHelmRepos []string
	if envRepos := os.Getenv("ALLOWED_HELM_REPOS"); envRepos != "" {
		allowedHelmRepos = strings.Split(envRepos, ",")
		for i := range allowedHelmRepos {
			allowedHelmRepos[i] = strings.TrimSpace(allowedHelmRepos[i])
		}
	}
	helmChartService := service.NewHelmChartService(allowedHelmRepos)
	helmChartHandler := handler.NewHelmChartHandler(helmChartService)
	log.Info().Strs("allowed_repos", allowedHelmRepos).Msg("Helm chart service initialized")

	// Create K8s app service
	k8sAppService := service.NewK8sAppService(githubService, cfg.GitOpsRepo, schemas.UpdateK8sApp, helmChartService)
	k8sAppHandler := handler.NewK8sAppHandler(k8sAppService, authzService)

	// Create ArgoCD project service
	argoCDProjectService, err := service.NewArgoCDProjectService(githubService, cfg.GitOpsRepo, schemas.CreateArgoCDProject)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create ArgoCD project service")
		return
	}
	argoCDProjectHandler := handler.NewArgoCDProjectHandler(argoCDProjectService, authzService)

	// Create per-provider ArgoCD API clients (optional — sync requires at least one)
	syncClients := make(map[string]service.SyncClientInterface)
	for provider, providerCfg := range cfg.ArgoCD {
		syncClients[provider] = argocd.NewClient(providerCfg.ServerURL, providerCfg.AuthToken)
		log.Info().Str("provider", provider).Str("server_url", providerCfg.ServerURL).Msg("ArgoCD API client initialized")
	}
	if len(syncClients) == 0 {
		log.Warn().Msg("No ArgoCD API configured — sync operations will be unavailable (set ARGOCD_{AWS,OVH}_SERVER_URL and ARGOCD_{AWS,OVH}_AUTH_TOKEN)")
	}

	// Create deployment service (generic app lifecycle operations)
	deploymentService, err := service.NewDeploymentService(
		githubService,
		k8sConfigurationService,
		cfg.GitOpsRepo,
		syncClients,
		helmChartService,
		schemas.CreateApp,
		schemas.UpdateApp,
		schemas.SyncApp,
	)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create deployment service")
		return
	}
	deploymentHandler := handler.NewDeploymentHandler(deploymentService, authzService)
	deploymentFileHandler := handler.NewDeploymentFileHandler(deploymentService, authzService)

	// Create diagnostics service (optional — requires KUBE_CONFIG_PATH)
	var diagnosticsService service.DiagnosticsServiceInterface
	if cfg.KubeConfigPath != "" {
		kubeClient, kubeErr := kube.NewClient(cfg.KubeConfigPath)
		if kubeErr != nil {
			log.Fatal().Err(kubeErr).Str("kubeconfig", cfg.KubeConfigPath).Msg("Failed to create kube diagnostics client")
			return
		}
		diagnosticsService = service.NewDiagnosticsService(syncClients, kubeClient)
		log.Info().Str("kubeconfig", cfg.KubeConfigPath).Msg("Diagnostics service initialized")
	} else {
		log.Warn().Msg("KUBE_CONFIG_PATH not set — diagnostics endpoints (pods/logs/events/describe) will return 501")
	}
	// Always register handler — returns 501 when diagnosticsService is nil
	diagnosticsHandler := handler.NewDiagnosticsHandler(diagnosticsService, authzService)
	appFindHandler := handler.NewAppFindHandler(deploymentService, diagnosticsService, authzService)

	// Secrets handler (reuses the Infisical client created earlier)
	secretsHandler := handler.NewSecretsHandler(secretsStore, authzService)

	// Linear token service (manages OAuth refresh lifecycle)
	linearTokenService := service.NewLinearTokenService(secretsStore, cfg.SecretProject, cfg.SecretEnv)

	// Agent config handler (serves LLM + service key config from secret store)
	agentConfigHandler := handler.NewAgentConfigHandler(secretsStore, handler.AgentConfigHandlerConfig{
		ProjectSlug:  cfg.SecretProject,
		Environment:  cfg.SecretEnv,
		AuthProvider: cfg.AuthProvider,
	}, linearTokenService)

	// Notion page service (optional — requires NOTION_READ_TOKEN via secret store)
	var notionService service.NotionServiceInterface
	if cfg.NotionToken != "" {
		notionClient := notion.NewClient(cfg.NotionToken)
		notionService = service.NewNotionService(notionClient)
		log.Info().Msg("Notion page service initialized")
	} else {
		log.Warn().Msg("Notion integration token not configured — notion-pages endpoint will return 501")
	}
	// Always register handler — returns 501 when notionService is nil
	notionPageHandler := handler.NewNotionPageHandler(notionService)

	// Load skills catalog
	skillsCatalog, skillsErr := skills.LoadSkills(cfg.SkillsDir)
	if skillsErr != nil {
		log.Warn().Err(skillsErr).Str("dir", cfg.SkillsDir).Msg("Failed to load skills — serving empty catalog")
		skillsCatalog = skills.EmptyCatalog()
	}
	log.Info().Int("count", len(skillsCatalog.List())).Str("dir", cfg.SkillsDir).Msg("Skills loaded")

	skillsHandler := handler.NewSkillsHandler(skillsCatalog)

	allSchemas := schemas.All()

	schemaHandler := handler.NewSchemaHandler(projectService, allSchemas)

	// Generate OpenAPI spec from schemas at startup
	openAPISpec, err := openapi.Generate(allSchemas)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to generate OpenAPI spec")
		return
	}
	log.Info().Int("schema_count", len(allSchemas)).Str("schema_version", handler.SchemaVersion).Msg("OpenAPI spec generated from schemas")

	healthHandler := handler.NewHealthHandler()
	primaryProvider := cfg.PrimaryOIDCProvider()
	if primaryProvider.Issuer == "" || primaryProvider.ClientID == "" {
		log.Fatal().Msg("No valid OIDC provider configured")
		return
	}
	authHandler, err := handler.NewAuthHandler(primaryProvider)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create auth handler")
		return
	}
	docsHandler := handler.NewDocsHandler(openAPISpec)

	// Create service auth (optional — enabled when service keys path is configured)
	var serviceAuth *middleware.ServiceAuth
	var keyStore *middleware.ServiceKeyStore
	if cfg.ServiceKeysPath != "" {
		provider := cfg.AuthProvider
		projectID, resolveErr := secretsStore.ResolveProjectID(context.Background(), cfg.SecretProject)
		if resolveErr != nil {
			log.Fatal().Err(resolveErr).Str("provider", provider).Msg("Failed to resolve secret store project for provider service credentials")
			return
		}

		getSecret := func(path, key string) string {
			secret, getErr := secretsStore.Get(context.Background(), projectID, cfg.SecretEnv, path, key)
			if getErr != nil {
				log.Fatal().Err(getErr).Str("path", path).Str("key", key).Str("provider", provider).Msg("Failed to load secret from secret store")
				return ""
			}
			return secret.Value
		}

		var userResolver middleware.UserResolverInterface

		switch provider {
		case "authentik":
			keysPath := cfg.AuthentikServiceKeysPath
			if keysPath == "" {
				log.Fatal().Msg("AUTHENTIK_SERVICE_KEYS_PATH is required when service auth is enabled with authentik")
				return
			}
			apiToken := getSecret(keysPath, "authentik_api_token")

			authentikURL := cfg.AuthentikOrgURL
			if authentikURL == "" {
				// Derive from issuer: https://authentik.example.com/application/o/app-slug/ → https://authentik.example.com
				issuer := cfg.Authentik.Issuer
				if idx := strings.Index(issuer, "/application/"); idx > 0 {
					authentikURL = issuer[:idx]
				}
			}
			if authentikURL == "" {
				log.Fatal().Msg("Cannot determine authentik URL: set AUTHENTIK_ORG_URL or AUTHENTIK_ISSUER")
				return
			}

			userResolver = middleware.NewAuthentikUserResolver(authentikURL, apiToken, userResolverCacheTTL)
			log.Info().Str("provider", "authentik").Str("path", keysPath).Str("url", authentikURL).Msg("Authentik service credentials loaded")

		default: // okta
			keysPath := cfg.OktaServiceKeysPath
			if keysPath == "" {
				log.Fatal().Msg("OKTA_SERVICE_KEYS_PATH is required when service auth is enabled with okta")
				return
			}
			clientID := getSecret(keysPath, "okta_client_id")
			privateKey := getSecret(keysPath, "okta_private_key_pem")

			pathParts := strings.Split(strings.TrimRight(keysPath, "/"), "/")
			keyID := pathParts[len(pathParts)-1] + "-key"

			oktaOrg := cfg.OktaOrgURL
			if oktaOrg == "" {
				oktaOrg = strings.TrimSuffix(cfg.Okta.Issuer, "/oauth2/default")
				oktaOrg = strings.TrimRight(oktaOrg, "/")
			}

			oktaResolver, resolverErr := middleware.NewUserResolver(oktaOrg, clientID, privateKey, keyID, userResolverCacheTTL)
			if resolverErr != nil {
				log.Fatal().Err(resolverErr).Msg("Failed to create Okta user resolver")
				return
			}
			userResolver = oktaResolver
			log.Info().Str("provider", "okta").Str("path", keysPath).Str("key_id", keyID).Msg("Okta service credentials loaded")
		}

		serviceAuth = middleware.NewServiceAuth(nil, userResolver)

		keyStoreCfg := middleware.ServiceKeyStoreConfig{
			ProjectSlug:  cfg.SecretProject,
			Environment:  cfg.SecretEnv,
			SecretPath:   cfg.ServiceKeysPath,
			PoliciesPath: cfg.ServiceKeyPoliciesPath,
		}
		keyStore = middleware.NewServiceKeyStore(secretsStore, keyStoreCfg, serviceAuth, serviceKeyRefreshTTL)

		n, resolveErr := keyStore.LoadOnce(context.Background())
		if resolveErr != nil {
			log.Fatal().Err(resolveErr).Msg("Failed to load service API keys from secret store")
			return
		}
		log.Info().
			Int("key_count", n).
			Str("path", cfg.ServiceKeysPath).
			Msg("Service API keys loaded from secret store")

		// Poll for key changes in background
		keyStore.StartPolling(context.Background())
	}

	// Create auth middleware
	oidcProviders := cfg.OIDCProviders()
	authMiddleware, err := middleware.NewAuthMiddleware(oidcProviders, serviceAuth)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create auth middleware")
		return
	}
	for _, p := range oidcProviders {
		log.Info().
			Str("provider", p.Name).
			Str("issuer", p.Issuer).
			Str("client_id", p.ClientID).
			Msg("OIDC authentication provider initialized")
	}

	// Initialize Prometheus metrics (registered with the default registry)
	metrics := middleware.NewMetrics(prometheus.DefaultRegisterer)

	// Set up HTTP routes
	// Protected routes (require authentication)
	protectedMux := http.NewServeMux()
	protectedMux.HandleFunc("GET /", docsHandler.ServeAPIInfo)
	protectedMux.HandleFunc("GET /openapi.yaml", docsHandler.ServeOpenAPISpec)
	protectedMux.HandleFunc("GET /docs", docsHandler.ServeSwaggerUI)
	rbacHandler.RegisterRoutes(protectedMux)
	k8sConfigurationHandler.RegisterRoutes(protectedMux)
	projectHandler.RegisterRoutes(protectedMux)
	schemaHandler.RegisterRoutes(protectedMux)
	k8sAppHandler.RegisterRoutes(protectedMux)
	helmChartHandler.RegisterRoutes(protectedMux)
	argoCDProjectHandler.RegisterRoutes(protectedMux)
	deploymentHandler.RegisterRoutes(protectedMux)
	deploymentFileHandler.RegisterRoutes(protectedMux)
	diagnosticsHandler.RegisterRoutes(protectedMux)
	appFindHandler.RegisterRoutes(protectedMux)
	prMonitorHandler.RegisterRoutes(protectedMux)
	secretsHandler.RegisterRoutes(protectedMux)
	agentConfigHandler.RegisterRoutes(protectedMux)
	skillsHandler.RegisterRoutes(protectedMux)
	notionPageHandler.RegisterRoutes(protectedMux)
	meHandler := handler.NewMeHandler()
	meHandler.RegisterRoutes(protectedMux)

	// Apply auth middleware to protected routes
	var protectedHandler http.Handler = protectedMux
	protectedHandler = metrics.Handler(protectedMux, protectedHandler) // inner: Metrics wraps protectedMux
	protectedHandler = authMiddleware.Auth(protectedHandler)           // outer: Auth wraps Metrics

	// Schema bulk endpoint — behind auth (CLI sends stored tokens after login)
	protectedMux.HandleFunc("GET /api/v1/infra/schemas/all", schemaHandler.GetAllSchemas)

	// Root mux combines protected and unprotected routes
	rootMux := http.NewServeMux()
	rootMux.HandleFunc("GET /health", healthHandler.ServeHTTP)
	authHandler.RegisterRoutes(rootMux)
	rootMux.Handle("/", protectedHandler)
	rootMux.Handle("GET /metrics", middleware.MetricsHandler(prometheus.DefaultGatherer))

	// Apply middleware chain (outermost runs first, innermost closest to handler)
	// httpHandler (all routes):    Recovery → RequestID → Logging → CORS → BodyLimit → rootMux
	// protectedHandler (auth req): Auth → Metrics → protectedMux
	// Full effective chain for authenticated requests:
	//   Recovery → RequestID → Logging → CORS → BodyLimit → Auth → Metrics → handler
	// This ensures RequestID sets the ID before Logging tries to read it.
	// Metrics is inside Auth so 401-rejected requests are not counted.
	var httpHandler http.Handler = rootMux
	httpHandler = middleware.BodyLimit(maxRequestBodyBytes)(httpHandler) // 2MB body limit for POST/PUT/PATCH
	httpHandler = middleware.CORS(httpHandler)
	httpHandler = middleware.Logging(httpHandler)
	httpHandler = middleware.RequestID(httpHandler)
	httpHandler = middleware.Recovery(httpHandler)

	// Graceful shutdown
	server := &http.Server{
		Addr:              ":" + cfg.Server.Port,
		Handler:           httpHandler,
		ReadTimeout:       serverReadTimeout,
		ReadHeaderTimeout: serverReadHeaderTO,
	}
	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		log.Info().Msg("Shutting down server...")

		// Create a deadline for graceful shutdown (30 seconds)
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownGracePeriod)
		defer shutdownCancel()

		// Gracefully shutdown the server, allowing in-flight requests to complete
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Error().Err(err).Msg("Server shutdown error")
			// Force close if graceful shutdown fails
			_ = server.Close()
		}

		// Stop background service-key polling so its goroutine doesn't leak
		if keyStore != nil {
			keyStore.Stop()
			log.Info().Msg("Service API key polling stopped")
		}
	}()

	// Warm caches in background so first request doesn't pay the cost
	go func() {
		ctx := context.Background()
		if _, err := projectService.ListAll(ctx); err != nil {
			log.Warn().Err(err).Msg("Failed to warm project cache")
		} else {
			log.Info().Msg("Project cache warmed")
		}
	}()
	go func() {
		ctx := context.Background()
		if _, err := k8sConfigurationService.ListAll(ctx); err != nil {
			log.Warn().Err(err).Msg("Failed to warm k8s configuration cache")
		} else {
			log.Info().Msg("K8s configuration cache warmed")
		}
	}()

	log.Info().Str("port", cfg.Server.Port).Msg("Server starting")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal().Err(err).Msg("Server failed")
		return
	}
}
