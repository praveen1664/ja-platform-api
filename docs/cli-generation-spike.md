# Spike: Auto-Generate CLI from Schema (JA-1184)

## Summary

This spike evaluated approaches for auto-generating a CLI from the 15 JSON Schema files that define the JAS API. Three approaches were considered; the **runtime schema-driven CLI** was implemented as the production solution.

**Result**: A single `jas` binary (~412 lines of core logic) that reads all schema files at startup and dynamically builds a Cobra command tree. Adding a new API endpoint requires only adding a `.schema.json` file — zero CLI code changes.

---

## 1. Approaches Evaluated

### Approach A: Custom `text/template` Generator

Write a Go program that reads the JSON schemas and generates Cobra CLI source code using Go templates.

**Pros:**
- Full control over command names, flags, output formatting
- No external tool dependency
- Can generate exactly the code you want

**Cons:**
- Estimated 500-800 lines of template + generator code to maintain
- Must handle: flag parsing, request building, auth, response formatting, error handling, shell completion
- Every schema change requires verifying the generator still works
- Essentially building a mini go-swagger

### Approach B: Swagger 2.0 + go-swagger `generate cli`

Convert the existing OpenAPI 3.0 generator to also output Swagger 2.0, then use go-swagger's `generate cli` command.

**Pros:**
- go-swagger handles all Cobra wiring, flag parsing, HTTP client, auth, shell completion
- Only ~80 new lines of Go code (Swagger 2.0 generator)
- No custom CLI generator to maintain
- Schema changes automatically reflected in CLI

**Cons:**
- Requires Swagger 2.0 (not OpenAPI 3.x) — conversion is lossless for our API
- go-swagger Docker image required as build dependency
- Generated code has known import bugs (requires `goimports` fix)
- Command group names use snake_case (e.g., `argo_c_d` instead of `argocd`)
- JSON-only output by default (no table/pretty-print)
- Generates ~97 files, large diff on regeneration
- 13 MB binary

### Approach C: Runtime Schema-Driven CLI (Implemented)

Read all embedded schema files at startup and build Cobra commands dynamically. No code generation step — the schema files _are_ the CLI definition.

**Pros:**
- Zero generated code to maintain
- Adding a new endpoint = adding a schema file (no CLI code changes)
- Small codebase (~412 lines in `main.go` + ~190 lines auth + ~65 lines config)
- No Docker or external tool dependencies
- Full control over command naming (e.g., `k8s`, `platform`, `pr`)
- Schemas embedded at compile time via `//go:embed`

**Cons:**
- Command tree built at runtime on every invocation (negligible startup cost)
- JSON-only output (no table formatting yet)
- Custom logic needed for auth, output formatting, etc. (but this is also true for Approach B wrappers)

---

## 2. Tool Landscape

Tools evaluated for generating Go CLI clients from API specifications:

| Tool | Input | Output | CLI Support | Status |
|------|-------|--------|-------------|--------|
| **go-swagger** | Swagger 2.0 | Go client + Cobra CLI | Full (flags, auth, completion) | Maintained |
| **openapi-generator** | OpenAPI 3.x | Go client | No CLI command support | Maintained |
| **oapi-codegen** | OpenAPI 3.x | Go client/server | No CLI support | Maintained |
| **Custom `text/template`** | Any | Whatever you write | Full control | N/A (DIY) |
| **Runtime schema parsing** | JSON Schema | Dynamic Cobra commands | Full control | N/A (DIY) |

go-swagger is the only maintained tool that generates a full Cobra CLI binary, but the runtime approach avoids code generation entirely.

---

## 3. Why Runtime (Approach C) Was Chosen Over go-swagger (Approach B)

| Consideration | go-swagger (B) | Runtime (C) |
|---|---|---|
| New endpoint workflow | Add schema → regenerate → rebuild | Add schema → rebuild |
| Build dependencies | Docker + go-swagger + goimports | Go toolchain only |
| Generated files to manage | ~97 files | 0 |
| Command naming | snake_case (`argo_c_d`) | Configurable (`k8s`, `pr`, `helm`) |
| Maintenance surface | Generator config + template overrides | `main.go` (~412 lines) |
| Binary size | ~13 MB | ~8 MB |
| CI complexity | Docker build step + goimports fix | `go build` |

The runtime approach is simpler to maintain and gives full control over the developer experience, with no meaningful trade-offs for our use case.

---

## 4. Implementation Details

### Architecture

```
schemas/*.schema.json          cmd/jas/main.go              User
        │                            │                         │
        ▼                            ▼                         ▼
  //go:embed FS ──────► Parse schemas at startup    $ jas k8s app get --project-id=X
                              │
                              ▼
                   Build Cobra command tree
                   from cli.path fields
                              │
                              ▼
                   Register flags from
                   parameters + properties
                              │
                              ▼
                   Execute HTTP request
                   Pretty-print JSON response
```

### Schema → Command Mapping

Each schema's `cli.path` field determines its position in the command tree:

| Schema file | `cli.path` | CLI command |
|---|---|---|
| `get-project.schema.json` | `platform get` | `jas platform get` |
| `list-projects.schema.json` | `platform list` | `jas platform list` |
| `get-k8s-configuration.schema.json` | `k8s config get` | `jas k8s config get` |
| `list-k8s-configurations.schema.json` | `k8s config list` | `jas k8s config list` |
| `get-k8s-app.schema.json` | `k8s app get` | `jas k8s app get` |
| `update-k8s-app.request.schema.json` | `k8s app update` | `jas k8s app update` |
| `create-argocd-project.request.schema.json` | `project create-argocd-project` | `jas project create-argocd-project` |
| `get-provider-clusters.schema.json` | `project get-provider-clusters` | `jas project get-provider-clusters` |
| `list-k8s-app-pull-requests.schema.json` | `k8s app list-pull-requests` | `jas k8s app list-pull-requests` |
| `get-pull-request.schema.json` | `pr get` | `jas pr get` |
| `list-pull-requests.schema.json` | `pr list` | `jas pr list` |
| `get-helm-chart-schema.schema.json` | `helm get-schema` | `jas helm get-schema` |

### Flag Generation

Flags are automatically registered from schema definitions:

- **Path parameters** (`parameters.path`) → required flags (e.g., `--project-id`)
- **Query parameters** (`parameters.query`) → optional flags (e.g., `--group`)
- **Request body properties** (`properties`) → flags for POST/PUT (e.g., `--name`, `--provider`)
- **Type mapping**: `string` → `--flag`, `integer` → `--flag` (int), `boolean` → `--flag` (bool), `array` → `--flag` (string slice)
- **Enum values** appended to flag description automatically

### Authentication

- **Auto-login on 401**: When no explicit tokens are provided and the API returns 401, the CLI automatically triggers browser-based login via the JAS frontend
- **Browser flow**: Opens `{frontend}/cli/auth?port=8457`, which forces a fresh OIDC authentication (bypassing any cached session tokens) and posts newly issued tokens back to the CLI's local callback server
- **Fresh tokens guaranteed**: The frontend CLI auth page always triggers a new OAuth flow against the configured provider (Authentik), resolved at runtime via `getProviders()`, so tokens are never stale. If the user has an active SSO session, this happens automatically without interaction.
- **Manual mode**: `jas login --access-token=X --id-token=Y`
- **Token storage**: `~/.config/jas/tokens.json` (0600 permissions)
- **Priority**: CLI flags → config file → auto-login

### CLI Structure

```
jas
├── k8s                    Kubernetes operations
│   ├── app                Kubernetes application operations
│   │   ├── get            Get K8s App
│   │   ├── update         Update K8s App
│   │   └── list-pull-requests  List K8s App Pull Requests
│   └── config             K8s configuration operations
│       ├── get            Get K8s Configuration
│       └── list           List K8s Configurations
├── platform               Infrastructure project operations
│   ├── get                Get Project
│   └── list               List Projects
├── project                ArgoCD project operations
│   ├── create-argocd-project      Create ArgoCD Project
│   └── get-provider-clusters      Get Provider Clusters
├── pr                     Pull request operations
│   ├── get                Get Pull Request
│   └── list               List Pull Requests
├── helm                   Helm chart operations
│   └── get-schema         Get Helm Chart Schema
├── login                  Authenticate with the JAS API
├── logout                 Remove saved authentication tokens
└── completion             Shell completion (bash/zsh/fish/powershell)
```

### Global Flags

```
--hostname    API hostname (default: ja-hosting-api.aws.prod-justadvancetechnology.xyz)
--scheme      http or https (auto-detected from hostname)
--token       Bearer token for authentication
--id-token    ID token for authentication (X-ID-Token header)
--output      Output format (default: json)
```

---

## 5. Files

| File | Purpose | Lines |
|------|---------|-------|
| `cmd/jas/main.go` | Core CLI engine: schema parsing, command building, HTTP execution | ~412 |
| `cmd/jas/login.go` | Browser-based and manual token authentication | ~192 |
| `cmd/jas/config.go` | Token config file management (`~/.config/jas/tokens.json`) | ~66 |
| `cmd/jas/main_test.go` | Auto-login and token retry tests | ~113 |
| `cmd/jas/login_test.go` | Login flow, token persistence, logout tests | ~250 |
| `schemas/embed.go` | `//go:embed *.schema.json` for compile-time embedding | 6 |
| `schemas/*.schema.json` | 15 API endpoint definitions | ~640 total |

---

## 6. Build

```bash
# Build the CLI binary
make build-cli
# Output: bin/jas

# Run tests
make test
```

No Docker, no code generation, no post-processing steps.

---

## 7. Path to Production

### 7.1 Output Formatting

Currently JSON-only. Options for human-friendly output:

- **`--output=table` flag**: Add a table renderer using `tablewriter` that formats JSON responses as columns. ~50-100 lines of code.
- **`jq` integration**: Rely on `jas platform list | jq '.projects[].name'` for ad-hoc formatting. Zero code changes.

### 7.2 CI Integration

```yaml
- name: Build CLI
  run: make build-cli

- name: Test CLI
  run: make test
```

No Docker dependency. Standard Go build.

### 7.3 Release Pipeline

Use `goreleaser` to cross-compile for linux/darwin/windows (amd64/arm64) and publish to GitHub Releases.

### 7.4 Testing Strategy

1. **Unit tests** (implemented): Auto-login flow, token management, command execution
2. **Build verification**: `go build` + `go vet` in CI
3. **Integration tests**: Run CLI against a test API instance
4. **Schema coverage**: Existing `schema_coverage_test.go` ensures all endpoints have schemas

### 7.5 Future Enhancements

| Enhancement | Effort | Notes |
|---|---|---|
| Table output (`--output=table`) | Small | Add response formatter based on schema `response` field |
| `--dry-run` flag | Small | Print HTTP request without sending |
| Config file for defaults | Small | `~/.config/jas/config.yaml` for hostname, scheme |
| Shell completion installation | Small | `jas completion bash > ~/.bashrc.d/jas` |
| MCP server wrapper | Medium | Wrap CLI commands as MCP tools for AI agents |

---

## 8. Known Limitations

| Limitation | Impact | Mitigation |
|---|---|---|
| JSON-only output | No table/human-friendly output | `jq` for now, add `--output=table` later |
| No `--dry-run` | Can't preview requests | Add flag that prints request and exits |
| Command tree built at startup | Negligible perf cost | Schemas are small, parsing is fast |
| No offline help for response fields | `--help` shows flags but not response shape | Could add `--describe` from schema `response` |
