# Ja Platform API

A stateless REST API built in Go that integrates with GitHub repositories to automate GitOps workflows. It manages Kubernetes application configurations and monitors pull requests across monitored repositories.

## Key Features

- **Stateless Design**: All data fetched from GitHub on demand, no database required
- **GitHub App Authentication**: Secure integration using GitHub App credentials
- **Repository Whitelist**: Only configured repositories can be accessed
- **Project Discovery**: Automatic scanning of GitOps repository structure
- **PR Automation**: Create and monitor pull requests with CI/CD status tracking
- **K8s Config Management**: Read and update application configurations via API
- **Infisical Secrets Management**: Read, write, list, and delete secrets from Infisical

## MCP Server (`jas-mcp`)

An MCP (Model Context Protocol) server that exposes the JAS API as tools for AI assistants like Claude. It fetches the OpenAPI spec from the live API at runtime, so tools are always in sync with the latest API version.

### Install with Homebrew (macOS / Linux)

```bash
brew tap justadvancetechnology/jas
brew trust justadvancetechnology/jas
brew install jas-mcp
```

### Install with Scoop (Windows)

[Scoop](https://scoop.sh/) is the recommended package manager on native Windows (no WSL needed).

```powershell
# Bootstrap Scoop (first time only)
Set-ExecutionPolicy -ExecutionPolicy RemoteSigned -Scope CurrentUser
irm get.scoop.sh | iex

# Install jas-mcp
scoop bucket add jas https://github.com/justadvancetechnology/homebrew-jas
scoop install jas/jas-mcp
```

Update: `scoop update jas-mcp`.

### Install from GitHub Releases

Download the latest release from [GitHub Releases](https://github.com/justadvancetechnology/homebrew-jas/releases).

**macOS (Apple Silicon):**

```bash
curl -Lo jas-mcp.tar.gz https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas-mcp_$(curl -s https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest | grep tag_name | cut -d'"' -f4 | sed 's/^v//')_darwin_arm64.tar.gz
tar xzf jas-mcp.tar.gz jas-mcp
sudo mv jas-mcp /usr/local/bin/
rm jas-mcp.tar.gz
```

**macOS (Intel):**

```bash
curl -Lo jas-mcp.tar.gz https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas-mcp_$(curl -s https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest | grep tag_name | cut -d'"' -f4 | sed 's/^v//')_darwin_amd64.tar.gz
tar xzf jas-mcp.tar.gz jas-mcp
sudo mv jas-mcp /usr/local/bin/
rm jas-mcp.tar.gz
```

**Linux (amd64):**

```bash
curl -Lo jas-mcp.tar.gz https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas-mcp_$(curl -s https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest | grep tag_name | cut -d'"' -f4 | sed 's/^v//')_linux_amd64.tar.gz
tar xzf jas-mcp.tar.gz jas-mcp
sudo mv jas-mcp /usr/local/bin/
rm jas-mcp.tar.gz
```

**Linux (arm64):**

```bash
curl -Lo jas-mcp.tar.gz https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas-mcp_$(curl -s https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest | grep tag_name | cut -d'"' -f4 | sed 's/^v//')_linux_arm64.tar.gz
tar xzf jas-mcp.tar.gz jas-mcp
sudo mv jas-mcp /usr/local/bin/
rm jas-mcp.tar.gz
```

**Windows (amd64) — PowerShell:**

```powershell
$ver = (Invoke-RestMethod https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest).tag_name.TrimStart('v')
Invoke-WebRequest -Uri "https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas-mcp_${ver}_windows_amd64.zip" -OutFile jas-mcp.zip
Expand-Archive jas-mcp.zip -DestinationPath .
Remove-Item jas-mcp.zip
# Move jas-mcp.exe to a directory on your PATH (e.g. C:\Tools\jas)
```

**Windows (arm64):** same as above, swap `windows_amd64.zip` → `windows_arm64.zip`.

### Build from Source

```bash
git clone git@github.com:justadvancetechnology/ja-platform-api.git
cd ja-platform-api
go build -o jas-mcp ./cmd/mcp/
./jas-mcp --help
```

For Windows native build: `GOOS=windows GOARCH=amd64 go build -o jas-mcp.exe ./cmd/mcp/` (cross-compile from any host).

### Authentication

The MCP server handles authentication automatically. On first run (or when tokens expire), it opens your browser to sign in through the JAS API's identity provider (Authentik) — no CLI dependency required.

Tokens are stored at `~/.config/jas/tokens.json` and shared with the `jas` CLI. If you get a 401 during a tool call, the server first tries a silent token refresh, and only opens your browser for a full re-login if there's no refresh token cached or the provider rejects it.

### Configure in Claude Code

Add a `.mcp.json` file to your project root (or `~/.claude/.mcp.json` for global access):

```json
{
  "mcpServers": {
    "jas": {
      "command": "jas-mcp"
    }
  }
}
```

If you installed via Homebrew, use the full path:

```json
{
  "mcpServers": {
    "jas": {
      "command": "/opt/homebrew/bin/jas-mcp"
    }
  }
}
```

Restart Claude Code after adding the configuration. The server will appear in the MCP tools list.

### Configure in Other MCP Clients

The server communicates over stdio using the MCP protocol. For any MCP-compatible client, point it to the `jas-mcp` binary:

```json
{
  "command": "jas-mcp"
}
```

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `JAS_HOSTNAME` | `ja-hosting-api.aws.prod-justadvancetechnology.xyz` | API hostname |
| `JAS_SCHEME` | auto (`https` for remote, `http` for localhost) | Override URL scheme |

### How It Works

1. On startup, fetches the OpenAPI spec from `{JAS_HOSTNAME}/openapi.yaml`
2. Parses all operations and generates one MCP tool per API endpoint
3. Each tool accepts the same parameters as the API (path params, query params, request body fields)
4. Requests are proxied to the API with the bearer token from `~/.config/jas/tokens.json`
5. Responses are returned as formatted JSON

---

## CLI (`jas`)

A command-line tool for interacting with the Just Advance Hosting Services API. Manage platforms, Kubernetes apps, Helm charts, and pull requests from your terminal.

### Install with Homebrew (macOS / Linux)

```bash
brew tap justadvancetechnology/jas
brew trust justadvancetechnology/jas
brew install jas
```

### Install with Scoop (Windows)

[Scoop](https://scoop.sh/) is the recommended package manager on native Windows (no WSL needed).

```powershell
# Bootstrap Scoop (first time only)
Set-ExecutionPolicy -ExecutionPolicy RemoteSigned -Scope CurrentUser
irm get.scoop.sh | iex

# Install jas
scoop bucket add jas https://github.com/justadvancetechnology/homebrew-jas
scoop install jas/jas
```

Verify: `jas --version`. Update: `scoop update jas`.

The first `jas login` opens the default browser to sign in through the JAS API's identity provider (Authentik). Tokens save to `%USERPROFILE%\.config\jas\tokens.json`.

### Install from GitHub Releases

Download the latest release from [GitHub Releases](https://github.com/justadvancetechnology/homebrew-jas/releases).

**macOS (Apple Silicon):**

```bash
curl -Lo jas.tar.gz https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas_$(curl -s https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest | grep tag_name | cut -d'"' -f4 | sed 's/^v//')_darwin_arm64.tar.gz
tar xzf jas.tar.gz jas
sudo mv jas /usr/local/bin/
rm jas.tar.gz
```

**macOS (Intel):**

```bash
curl -Lo jas.tar.gz https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas_$(curl -s https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest | grep tag_name | cut -d'"' -f4 | sed 's/^v//')_darwin_amd64.tar.gz
tar xzf jas.tar.gz jas
sudo mv jas /usr/local/bin/
rm jas.tar.gz
```

**Linux (amd64):**

```bash
curl -Lo jas.tar.gz https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas_$(curl -s https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest | grep tag_name | cut -d'"' -f4 | sed 's/^v//')_linux_amd64.tar.gz
tar xzf jas.tar.gz jas
sudo mv jas /usr/local/bin/
rm jas.tar.gz
```

**Linux (arm64):**

```bash
curl -Lo jas.tar.gz https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas_$(curl -s https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest | grep tag_name | cut -d'"' -f4 | sed 's/^v//')_linux_arm64.tar.gz
tar xzf jas.tar.gz jas
sudo mv jas /usr/local/bin/
rm jas.tar.gz
```

**Windows (amd64) — PowerShell:**

```powershell
$ver = (Invoke-RestMethod https://api.github.com/repos/justadvancetechnology/homebrew-jas/releases/latest).tag_name.TrimStart('v')
Invoke-WebRequest -Uri "https://github.com/justadvancetechnology/homebrew-jas/releases/latest/download/jas_${ver}_windows_amd64.zip" -OutFile jas.zip
Expand-Archive jas.zip -DestinationPath .
Remove-Item jas.zip
# Move jas.exe to a directory on your PATH (e.g. C:\Tools\jas)
```

**Windows (arm64):** same as above, swap `windows_amd64.zip` → `windows_arm64.zip`.

### Build from Source

```bash
git clone git@github.com:justadvancetechnology/ja-platform-api.git
cd ja-platform-api
make build-cli
./bin/jas --version
```

For Windows native build: `GOOS=windows GOARCH=amd64 go build -o jas.exe ./cmd/jas/` (cross-compile from any host).

### Quick Start

```bash
# Authenticate (opens browser to sign in via the JAS API)
jas login --hostname jas.example.com

# List all platforms
jas platform list

# Get help for any command
jas --help
jas platform --help
```

## Prerequisites

- Go 1.26+ (see `go.mod`)
- Docker with Compose v2
- Make

## Configuration

Credentials are **not** environment variables. GitHub App, OIDC (Authentik/Okta)
and ArgoCD credentials are fetched from the Infisical secret store at boot
(`internal/config.LoadSecrets`), selected by `SECRET_PROJECT` + `SECRET_ENV`.
The env vars below are only what points the process at those secrets and repos.

Required environment variables:

- **`INFRA_REPO`**: Infrastructure repository, `owner/repo` (e.g. `justadvancetechnology/terragrunt`)
- **`GITOPS_REPO`**: GitOps repository, `owner/repo` (e.g. `justadvancetechnology/argocd`)
- **`INFISICAL_UNIVERSAL_AUTH_CLIENT_ID`**: Infisical machine identity
- **`INFISICAL_UNIVERSAL_AUTH_CLIENT_SECRET`**: Infisical machine identity secret

Optional environment variables:

- **`PORT`**: HTTP port (default: `8080`)
- **`DEBUG`**: Enable debug logging (set to `true` for debug mode)
- **`SECRET_PROJECT`**: Infisical project (default: `ja-platform`)
- **`SECRET_ENV`**: Infisical environment (default: `prod`; local dev uses `dev`)
- **`AUTH_PROVIDER`**: OIDC provider — `authentik` or `okta` (default: `okta`, kept for the legacy path; local dev and prod set `authentik`)
- **`KUBE_CONFIG_PATH`**: kubeconfig for pod logs / diagnostics. Without it those endpoints report unavailable
- **`SERVICE_KEYS_PATH`**: secret path holding service API keys (default: `/apps/just-advance-hosting-services/service-keys`)
- **`SERVICE_KEY_POLICIES_PATH`**: secret path holding each key's admin ceiling (default: `/apps/just-advance-hosting-services/service-key-policies`)
- **`AUTHENTIK_SERVICE_KEYS_PATH`** / **`OKTA_SERVICE_KEYS_PATH`**: impersonation credentials for agent user resolution
- **`AUTHENTIK_ORG_URL`** / **`OKTA_ORG_URL`**: override the org URL otherwise derived from the issuer

Repository access is whitelisted to `INFRA_REPO` and `GITOPS_REPO` — no other
repo can be read or written.

### Secret store layout

Paths are defined in `internal/config/secret_paths.go` (fixed) and
`internal/config/config.go` (the two overridable ones). They are the same in
every environment; `SECRET_ENV` picks which environment of the
`ja-platform` Infisical project is read. Everything below is the **dev**
content, i.e. what a local stack sees.

| Path | Keys (dev) | Used for | Required to boot |
|---|---|---|---|
| `/apps/just-advance-hosting-services/api` | `github_app_id`, `github_installation_id`, `github_private_key` | GitHub App auth | **yes** |
| `/apps/just-advance-hosting-services/api` | `argocd_aws_server_url`, `argocd_aws_auth_token`, `argocd_ovh_server_url`, `argocd_ovh_auth_token` | ArgoCD per provider | no — a provider is skipped with a warning if either half is missing |
| `/apps/just-advance-hosting-services/api` | `NOTION_READ_TOKEN` | Notion pages | no — absent in dev, endpoint returns 501 |
| `/apps/authentik/just-advance-hosting-services` | `authentik_client_id`, `authentik_client_secret`, `authentik_issuer` | OIDC, when `AUTH_PROVIDER=authentik` | **yes** |
| `/apps/okta/just-advance-hosting-services` | `okta_client_id`, `okta_client_secret`, `okta_issuer` | OIDC, when `AUTH_PROVIDER` is unset or `okta` | **yes**, on that path only |
| `/apps/authentik/jas-agent-impersonation` | `authentik_api_token` | Resolving the user behind `X-On-Behalf-Of` | no, but agent impersonation is dead without it |
| `/apps/just-advance-hosting-services/service-keys` | `jas-agent` | Bare service tokens. Every secret at this path is a valid key | no |
| `/apps/just-advance-hosting-services/service-key-policies` | `jas-agent` | That key's admin ceiling. A key with no entry here wields no admin | no |
| `/apps/just-advance-hosting-services/agent` | `llm_api_key`, `llm_base_url` | Agent LLM config | no |

Only the OIDC block for the *active* provider is read, so a dev identity needs
`/apps/authentik/**` but not `/apps/okta/**`.

The OIDC paths sit **outside** `/apps/just-advance-hosting-services/`. That matters
when scoping a machine identity: a role granting only the
`just-advance-hosting-services` subtree boots nothing, because
`internal/config.LoadSecrets` returns an error on a failed OIDC read and
`cmd/server/main.go` turns that into `log.Fatal`.

### The dev machine identity

Local development uses the Infisical identity **`jas-local-dev`** — org role
`no-access`, one project membership on `ja-platform`, custom role
`jas-local-dev-read` granting `describeSecret` + `readValue` on `dev` for the
paths above and nothing else. It cannot read any other environment, any other
workspace, or write anything. Ask a maintainer for the client id and secret;
they are the one credential that cannot live in the store the identity unlocks.

Two consequences worth knowing before you debug something:

- **The identity is read-only**, so `jas secrets create/update/delete` and
  cross-project secret browsing fail against a local stack. Exercise those
  against a deployed environment.
- **Infisical denies reads by filtering, not refusing.** Listing a path the
  identity may not read returns `200` with an empty list, not `403`. A
  mis-scoped role therefore surfaces as "secret not found", never as a
  permission error. Writes do return `403`.

Never point a local run at `SECRET_ENV=prod`, and never use the org-wide
`admin` identity — see [JA-3076](https://linear.app/justadvancetechnology/issue/JA-3076).

## Getting Started

### Local Development (recommended: the compose stack)

The API is normally run as part of the full JAS stack, from the parent `jas/`
directory that holds this repo alongside `ja-platform-frontend` and
`ja-platform-agents`:

```bash
cd ..                        # the jas/ root, where compose.yaml lives
docker compose up -d api
curl -f http://localhost:8080/health   # OK
```

Source is volume-mounted at `/app`, so saving a Go file hot-reloads the running
process — no rebuild, no restart. Compose supplies `SECRET_ENV=dev`,
`AUTH_PROVIDER=authentik`, both repo vars, and mounts your kubeconfig read-only
at `/etc/jas/kubeconfig`. The only thing you provide is the root `.env` with the
Infisical machine identity. See `jas/AGENT.md` § "Running the Stack Locally".

### Local Development (standalone)

Running the binary directly still works, but you own the environment:

1. **Set up environment variables** — create a `.env` file in this repo root:

   ```bash
   INFRA_REPO=justadvancetechnology/terragrunt
   GITOPS_REPO=justadvancetechnology/argocd

   # Infisical machine identity — everything else is fetched from the store
   INFISICAL_UNIVERSAL_AUTH_CLIENT_ID=your_client_id
   INFISICAL_UNIVERSAL_AUTH_CLIENT_SECRET=your_client_secret
   SECRET_ENV=dev

   AUTH_PROVIDER=authentik
   KUBE_CONFIG_PATH=/Users/you/.config/jas/kubeconfig
   DEBUG=true
   ```

   Never point a local run at `SECRET_ENV=prod`.

2. **Install dev tools:**

   ```bash
   make setup   # Air, for live reloading
   make install # Pre-warm the pinned Go tools, create the semgrep venv
   make hooks   # pre-commit + pre-push hooks (run the same targets CI runs)
   ```

   The linters and scanners need no install step: every check target invokes its tool
   through `go run -modfile=tools/<name>/go.mod`, so the pinned version builds on demand.
   `make install-tools` pre-warms them into the module cache if you want the first run to
   be fast.

3. **Run it:**

   ```bash
   make run   # Air hot-reload; installs Air first if missing
   ```

4. **Verify:**

   ```bash
   curl http://localhost:8080/health
   # Should return: OK
   ```

5. **Access API documentation:**

   - Swagger UI: `http://localhost:8080/docs`
   - OpenAPI spec: `http://localhost:8080/openapi.yaml`
   - API info: `http://localhost:8080/`

### Available Make Commands

Three composite targets, each a strict superset of the one before it, so a hook and the
pipeline cannot enforce different things. They fan out across cores on their own.

```bash
make precommit       # fmt-check, vet, lint, nilaway, tidy-check, secrets, actionlint, test
make prepush         # precommit + vulncheck, osv, verify-deps, secret history scan
make ci              # prepush + semgrep + all three binaries. What GitHub Actions runs
```

Individual targets:

```bash
make run             # Run with hot-reload (installs Air if needed)
make setup           # Install Air
make install-tools   # Pre-warm the pinned dev tools into the module cache (optional)
make hooks           # Install the pre-commit and pre-push hooks
make build           # Build the API binary (cmd/server) into bin/
make build-cli       # Build the jas CLI into bin/
make build-mcp       # Build the MCP server into bin/
make install-cli     # Build and install the jas CLI
make test            # Run tests with the race detector
make test-coverage   # Run tests with a coverage report
make cover-check     # Fail if total coverage drops below COVERAGE_MIN
make lint            # Run golangci-lint
make fmt             # Format and apply every available autofix
make fmt-check       # Fail if formatting would change anything (non-mutating)
make vet             # go vet
make actionlint      # Lint the GitHub Actions workflows
make nilaway         # Nil-flow analysis across function and interface boundaries
make semgrep         # Project invariants (rules in .semgrep/). Needs make install-semgrep
make secrets         # Scan the working tree for secrets
make secrets-history # Scan the commits this branch adds on top of main
make secrets-all     # Scan all history (an audit, not a gate)
make vulncheck       # govulncheck: vulnerabilities on reachable call paths
make osv             # osv-scanner: vulnerabilities in the go.mod lockfile
make osv-tools       # Same for the dev tools. Advisory, never blocks
make tidy            # go mod tidy, all modules
make tidy-check      # Fail if any go.mod or go.sum would change
make verify-deps     # go mod verify, all modules
make validate-skills # Validate config/skills definitions
make clean           # Remove build artifacts
```

Tool versions are pinned as `tool` directives in `tools/<name>/go.mod`, never as Makefile
variables — that keeps them visible to Dependabot, so the pins get bumped instead of
quietly rotting. `GO_VERSION` lives in the Makefile and CI reads it back out with
`make print-go-version`.

### Docker

Build and run with Docker:

```bash
docker build -t ja-platform-api .
docker run -p 8080:8080 \
  -e INFRA_REPO=justadvancetechnology/terragrunt \
  -e GITOPS_REPO=justadvancetechnology/argocd \
  -e INFISICAL_UNIVERSAL_AUTH_CLIENT_ID=your_client_id \
  -e INFISICAL_UNIVERSAL_AUTH_CLIENT_SECRET=your_client_secret \
  -e SECRET_ENV=dev \
  -e AUTH_PROVIDER=authentik \
  -e KUBE_CONFIG_PATH=/etc/jas/kubeconfig \
  -v ~/.config/jas/kubeconfig:/etc/jas/kubeconfig:ro \
  ja-platform-api
```

GitHub App, OIDC and ArgoCD credentials are read from the secret store using the
Infisical identity above — there are no key files to mount.

## API Endpoints

The API provides the following endpoint categories:

- **Projects** - List and retrieve project information from GitOps repository
- **K8s Apps** - Manage Kubernetes application configurations
- **Pull Requests** - Monitor and track PR status with CI/CD checks
- **Documentation** - Swagger UI, OpenAPI spec, health checks

For detailed endpoint documentation, visit the Swagger UI at `http://localhost:8080/docs` when the server is running.

## Utility Scripts

The `scripts/` directory contains CLI tools for interacting with the API:

### Project Script

Query projects from the GitOps repository:

```bash
# List all projects
go run scripts/project/main.go

# Filter by group
go run scripts/project/main.go -group=ja

# Get specific project by ID
go run scripts/project/main.go -id=ja-testing

# JSON output (pipe to jq)
go run scripts/project/main.go -json | jq
```

See `scripts/project/README.md` for more details.

### K8s App Script

Interact with K8s app configurations:

```bash
go run scripts/k8s-app/main.go -cluster=apps-dev-1 -project_id=ja-testing -app=echo
```

See `scripts/k8s-app/README.md` for more details.

### Pull Request Script

Monitor pull requests:

```bash
go run scripts/pull-requests/main.go -owner=justadvancetechnology -repo=argocd
```

See `scripts/pull-requests/README.md` for more details.

## Project Structure

```
.
├── cmd/
│   ├── server/                # API entry point (built by `make build`)
│   ├── jas/                   # CLI tool source
│   └── mcp/                   # MCP server source
├── internal/
│   ├── auth/                  # OIDC login/token exchange
│   ├── authctx/               # Authenticated caller context
│   ├── cli/                   # Schema-driven Cobra command generation
│   ├── client/github/         # GitHub API client (REST + GraphQL)
│   ├── commit/                # Git commit/PR authoring
│   ├── config/                # Env config + secret-store loading
│   ├── domain/                # Domain models (Project, K8sApp)
│   ├── http/
│   │   ├── handler/           # HTTP handlers + CLI schema definitions
│   │   └── types/             # API request/response types
│   ├── middleware/            # Auth, service auth, logging, recovery, request ID
│   ├── openapi/               # OpenAPI spec generation (served at /openapi.yaml)
│   ├── rbac/                  # Permission model and policy evaluation
│   ├── repository/            # Data access layer (in-memory cache)
│   ├── schema/                # JSON-schema loading and validation
│   ├── secrets/               # Secret store client (Infisical)
│   ├── service/               # Business logic services
│   ├── skills/                # Agent skill loading
│   ├── types/                 # Common types and errors
│   └── util/                  # Utility functions
├── config/skills/             # Agent skill definitions (Markdown)
├── schemas/                   # JSON schemas served by the API
├── docs/                      # Architecture, security and design docs
├── scripts/                   # CLI utilities for API interaction
│   ├── project/               # Project query tool
│   ├── k8s-app/               # K8s app management tool
│   └── pull-requests/         # PR monitoring tool
└── .github/workflows/         # CI/CD pipelines
```

The OpenAPI spec is generated from handler annotations at runtime, not checked
in — fetch it from `/openapi.yaml` on a running instance.

## Schema Development

The API serves JSON schemas for validating infrastructure project configurations. Schemas are the source of truth for both backend validation and frontend UI generation.

### Schema Loading Order

The API automatically checks for schemas in this order:

1. **Local**: `schemas/project.schema.json` (for development)
2. **Remote**: GitHub repo at `.schemas/project.schema.json` (production fallback)

This means during development, you can simply edit the local schema file and restart the API - no environment variables needed.

### Developing Schemas Locally

1. Edit the schema in `schemas/project.schema.json`

2. Run the API:
   ```bash
   make run
   ```

3. Verify the schema is served correctly:
   ```bash
   # /api/v1/infra/** is behind auth — send a token or a service key
   curl -H "Authorization: Bearer $JAS_SERVICE_API_KEY" \
     http://localhost:8080/api/v1/infra/schemas/project | jq .
   ```

4. Test with the frontend to ensure validation and UI work correctly

5. When ready, push the schema to the terragrunt repo at `.schemas/project.schema.json`

For detailed schema development guidelines, see `schemas/README.md`.

## Architecture

- **Stateless**: No database, all data fetched from GitHub on demand
- **Dependency Injection**: Constructor-based injection throughout
- **Layered**: Handler → Service → Repository/Client
- **Error Handling**: Wrapped errors with context
- **Logging**: Structured logging with zerolog
- **Testing**: Table-driven tests with comprehensive coverage

## Documentation

- **Agent Guidelines**: See `AGENT.md` for development patterns and conventions
- **Running the full stack locally**: See `AGENT.md` in the parent `jas/` directory
- **API Reference**: Visit the `/docs` endpoint or fetch `/openapi.yaml`
- **Swagger UI**: Interactive API documentation at `/docs`
