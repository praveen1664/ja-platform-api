# JAS Agent Architecture

How AI agents interact with the JAS platform — authentication, RBAC, secrets, and MCP integration.

## Overview

```
                ┌─────────────┐  ┌─────────────┐  ┌──────────────┐
                │  Web Chat   │  │  Slack Bot  │  │ Linear Agent │
                │  (Next.js)  │  │ (Socket Mode│  │  (Webhook,   │
                │             │  │, @jas/slack)│  │ @jas/linear) │
                └──────┬──────┘  └──────┬──────┘  └──────┬───────┘
                       │                │                │
                       └───────┬────────┴────────────────┘
                               │ (ja-platform-agents monorepo)
                               │
                ┌──────────────┴──────────────┐
                │                             │
         LLM inference                   MCP (Streamable HTTP,
      (OpenAI-compatible API)             tools + auth headers)
                │                             │
                ▼                             ▼
   ┌───────────────────────────┐   ┌──────────────────────────────┐
   │         LiteLLM           │   │       MCP Server (Go)        │
   │  OpenAI-compatible proxy  │   │  Internal only — ClusterIP   │
   │  routing to Anthropic /   │   │  Auto-generates 48+ tools    │
   │  OpenAI; rate limits,     │   │  from OpenAPI spec           │
   │  per-team budgets, usage  │   │  Forwards auth headers       │
   │  metering, fallbacks      │   │  per-request                 │
   └─────────────┬─────────────┘   └──────────────┬───────────────┘
                 │                                │ HTTP with auth headers
                 ▼                                ▼
   ┌───────────────────────────┐   ┌──────────────────────────────┐
   │   Anthropic / OpenAI      │   │        JAS API (Go)          │
   │     (upstream models)     │   │  Secrets from Infisical      │
   └───────────────────────────┘   │  RBAC applied per-request    │
                                   │  Port 8080                   │
                                   └──────────────────────────────┘
```

The three adapters (`web`, `slack`, `linear`) share a common core
(`@jas/core`) that provides: `runAgent` (Vercel AI SDK wrapper), `SkillsCatalog`
(skill discovery), `UserIdentityCache` (IdP groups lookup), `SecretStore`
(service-API-key rotation), `ConcurrencyLimiter`, and a per-request tagged
logger (`log` + `withLogContext`). Each adapter is a thin shell that
translates its platform's event model (HTTP chat / Slack Bolt events /
Linear webhooks) into a shared `runAgent` call.

Every agent request fans out to **two independent downstream paths**, both
internal to the cluster:

- **LLM inference** → LiteLLM, which hides the choice of upstream model provider behind an OpenAI-compatible interface and enforces per-team budgets.
- **Tools/actions** → MCP server, which exposes every JAS API endpoint as a tool the LLM can call. RBAC is enforced here per-request using the impersonated user's groups.

Neither path carries state across requests — both are pure request/response
on every turn of the agent loop.

## Authentication Flow

### 1. Service API Keys

Agents authenticate to the JAS API using **service API keys** — not user credentials. Keys are stored in Infisical at `/apps/just-advance-hosting-services/service-keys/` and loaded by the API at startup via `ServiceKeyStore`. Keys auto-refresh every 5 minutes without restart.

```
Authorization: Bearer <service-api-key>
```

The API recognizes the bearer token as a service key (not a JWT) and routes to the service auth path.

### 2. User Impersonation

When an agent acts on behalf of a user, it sends the `X-On-Behalf-Of` header:

```
Authorization: Bearer <service-api-key>
X-On-Behalf-Of: user@justadvancetechnology.io
```

The API resolves the user's identity by calling the identity provider selected by `AUTH_PROVIDER` to fetch their groups:

- **Authentik** (current): one call to the **authentik Core API** —
  `GET {authentik_url}/api/v3/core/users/?email=<email>` with
  `Authorization: Bearer <authentik_api_token>`. Groups come back inline on the
  user object (`groups_obj`), so no second request is needed.
  (`middleware.NewAuthentikUserResolver`, 5-minute cache.)
- **Okta** (legacy path): the **Okta Management API** with **ES256
  private_key_jwt** — the API signs a JWT assertion with an EC P-256 private key
  registered with the Okta service app, then looks up the user and their groups
  in two calls. (`middleware.NewUserResolver`.)

The resolved groups are used to build an `authctx.User` with the same RBAC permissions as if the user called the API directly with their own JWT.

#### How each adapter resolves the user email

The `X-On-Behalf-Of` header needs an email the identity provider knows. Each
adapter obtains one differently, based on what its platform exposes at event
time:

- **Web chat (`packages/web`)**: the email is passed directly from the frontend. The Next.js server reads the authenticated user's email from the NextAuth session (backed by Authentik OIDC) and forwards it as `X-On-Behalf-Of` when proxying chat requests to `@jas/web`'s `/chat` endpoint. No additional lookup is needed — the frontend is already authenticated as that user.

- **Slack bot (`packages/slack`)**: Slack events carry an opaque Slack user id (e.g., `U07M2A93ENB`), never an email. The bot's `UserResolver` calls `users.info` on Slack's Web API to fetch the user's profile, which contains `profile.email`. This requires the `users:read.email` OAuth scope on the bot app. Resolution is cached by Slack user id for the lifetime of the process. A user whose Slack profile has no email (uncommon at Just Advance Technology, since SSO populates it) causes the request to fail closed with a clear error — the agent never silently falls back to an unauthenticated mode.

- **Linear agent (`packages/linear`)**: webhook payloads carry `creatorId` as a Linear-internal UUID, not an email. `resolveLinearUserEmail` calls `linearClient.user(userId)` (GraphQL `user(id: ID!)` query) to fetch the Linear User and read `user.email`. That email matches the user's identity-provider email only because Linear is federated to the IdP via SAML — if the workspace weren't SSO'd, this assumption would break. If the fetched user has no email, the request fails with a descriptive error rather than guessing.

Once an email is in hand, the rest of the impersonation flow is identical
across adapters: `X-On-Behalf-Of: <email>` is sent on every JAS API call
(including every MCP tool invocation routed through `runAgent`), and the
JAS API resolves that email to groups via the identity provider (see
"Group Resolution Service Credentials" below).

### 3. Service-Only Auth (No Impersonation)

For internal endpoints that don't access user-scoped data (e.g., `GET /api/v1/agent/config`), agents can authenticate with just the service API key — no `X-On-Behalf-Of` required:

```
Authorization: Bearer <service-api-key>
```

The request gets a service-only identity (`ImpersonatedBy` is set, but no user email/groups). Handlers that require user-scoped data will reject these requests.

## RBAC — Acting as the User

The core principle: **the agent can never do more than the user it's acting on behalf of**.

When `X-On-Behalf-Of: user@justadvancetechnology.io` is sent:

1. The user resolver calls the identity provider (authentik Core API) → gets the user's groups (e.g., `role_alpha_developer`, `role_ja_devops`)
2. Groups are filtered to `role_*` only (matching the JWT groups claim filter)
3. An `authctx.User` is constructed with those groups
4. `ImpersonatedBy` is set to the service name (e.g., `jas-agent`) for audit logging
5. Every handler applies RBAC checks using `AuthorizationService` — identical to direct JWT auth

If the user is a developer with read-only access to `alpha-lima`, the agent also has read-only access. If the user is a devops with write access, the agent can write. Admin mode and assume-role headers work the same way.

### Admin Mode (auto-enable policy)

#### Why admin mode exists

Platform team members (`role_ja_admin`, `role_ja_platform_devops`)
field requests for work across every project in the platform, not just the
projects they happen to be members of. When a Bravo developer asks the bot
to add a new repo to the Bravo project config, the person on-call to
answer that request is almost never also in `role_bravo_devops` — and it
wouldn't scale, or make sense, to add platform members to every team's
devops role just to unblock these cases. Doing so would defeat the whole
point of per-project RBAC.

Admin mode lets the bot, acting on behalf of a platform-team member, reach
across projects to do whatever that member would need to do to help. The
guardrail that matters is not "can the bot touch this project?" but:

- **Every config change is a pull request.** Adding repo access, editing project configs, onboarding a new app — all of these produce a GitHub PR against the GitOps repo. The PR review is the actual gate; the bot proposes, humans merge.
- **Some surfaces are hard-deny regardless of admin mode.** The MCP server excludes secrets, agent-config, and RBAC-policy endpoints entirely when running in HTTP (hosted) mode — admin mode does NOT unlock them. See ["Excluded Endpoints (HTTP Mode)"](#excluded-endpoints-http-mode) below for the list and rationale.

Admin mode is a **temporary measure** for the current rollout window,
while platform-team activity is the dominant traffic pattern. The
long-term replacement is a **self-signing** flow, where the original
requester (the Bravo developer in the example above) authorizes the
specific action themselves — scoped to exactly what they asked the bot to
do, with their own identity on the PR. Once the bots are widely rolled
out and self-signing ships, auto-admin gets turned off and platform-team
escalation goes back to being an explicit, per-action choice.

#### Policy

The Slack and Linear adapters enable admin mode **automatically** for users whose IdP groups include `role_ja_admin` or `role_ja_platform_devops` (see `isAdminEligible` in `@jas/core`). Non-eligible users never run in admin mode — their requests behave exactly as if they called the API directly. The policy is deterministic and stateless: eligibility is re-evaluated per request from the cached identity, and there is no per-session bookkeeping.

Mechanics:

1. When a request arrives, the adapter resolves the user's email (see "How each adapter resolves the user email" above).
2. The adapter calls `UserIdentityCache.get(email)`, which fetches groups from `GET /api/v1/me` (cached for 5 minutes).
3. If `isAdminEligible(groups)` returns true, the adapter sets `adminMode: true` on the `runAgent` call. This propagates as an `X-Admin-Mode: true` header on every MCP tool invocation, which the JAS API consumes when constructing the request's `authctx.User`.
4. The system prompt receives an "## You are running in Admin Mode" section so the LLM knows it has elevated scope.

Web chat does not auto-enable admin mode — web requests always run as the
authenticated user with their own scope.

### Audit Trail

Every impersonated request is logged:

```
INF Service authenticated (impersonation) service=jas-agent on_behalf_of=user@justadvancetechnology.io groups=[role_alpha_developer, role_ja_devops]
```

The `subject` field is `service:<service-name>:<user-email>`, making it easy to distinguish agent actions from direct user actions in logs and metrics.

## LLM Gateway (LiteLLM)

All LLM calls from every adapter go through an internal LiteLLM proxy, not
directly to Anthropic or OpenAI. This gives us one place to manage model
access, cost controls, and provider failover.

- **OpenAI-compatible API**: the Vercel AI SDK's `createOpenAI` provider is used with `compatibility: "compatible"` and `baseURL` pointing at LiteLLM. Any OpenAI-SDK-compatible client works; switching providers upstream (Anthropic vs OpenAI vs fallback) is transparent to adapters.
- **Config loaded from Infisical**: each adapter calls `loadAgentConfig()` at startup, which `GET`s `/api/v1/agent/config` from the JAS API. The response contains `llm_base_url` and `llm_api_key`, sourced from `/apps/just-advance-hosting-services/agent/` in Infisical. The API key is scoped to the agent workload, not to any specific human user.
- **Per-request routing**: the LiteLLM key may map to a virtual team or model group. Rate limits, monthly budget caps, and model-specific routing are all configured on the LiteLLM side; agents are unaware of which upstream provider actually served a given call.
- **Usage accounting**: LiteLLM stamps responses with `x-litellm-*` headers (call id, model id, spend, timeout) — visible in the agent-bot logs and useful when correlating a costly run to a specific ticket/thread via the per-request log tag.

The API-key rotation pattern is identical to JAS service keys: change the
value in Infisical, and adapters pick it up within their refresh cycle
(`SecretStore.pollIntervalMs`, 5 min by default).

## MCP Server

### How It Works

The MCP server (`cmd/mcp/`) is a protocol bridge between MCP clients and the JAS API:

1. **At startup**: Fetches `GET /openapi.yaml` from the JAS API using a service API key
2. **Parses the OpenAPI spec**: Generates one MCP tool per `operationID`
3. **Serves tools via Streamable HTTP**: Clients connect to `POST /mcp`

When a tool is called:

1. The MCP server extracts auth headers from the incoming HTTP request (`Authorization`, `X-On-Behalf-Of`)
2. Builds the JAS API HTTP request (method, path, query params, body) from the tool arguments
3. Forwards the auth headers to the JAS API
4. Returns the API response as the tool result

### Adding New Tools

No code changes needed. When a new endpoint is added to the JAS API with OpenAPI annotations, the MCP server picks it up automatically on next restart. The tool name is the endpoint's `operationID`.

### Excluded Endpoints (HTTP Mode)

For security, the following API paths are **not exposed as tools** when the MCP server runs in HTTP transport mode (hosted agents). They remain available via stdio mode (CLI/Claude Code) and direct API calls (web UI).

| Path prefix | Reason |
|-------------|--------|
| `/api/v1/secrets` | Secrets CRUD — agents must not read/write Infisical secrets directly |
| `/api/v1/agent` | Agent config endpoint — internal service configuration |
| `/api/v1/rbac` | RBAC policy — exposes role-to-project access mappings |

This is enforced at the tool generation level in `cmd/mcp/main.go`. The API endpoints still exist and are protected by auth — the MCP server simply doesn't create tools for them in HTTP mode.

### Transport Modes

| Mode | Use case | Auth |
|------|----------|------|
| **stdio** | Claude Code, local dev | Browser-based OIDC login, tokens from disk |
| **HTTP** | Deployed agents, web chat | Service API key + impersonation headers per-request |

Set via `MCP_TRANSPORT=http` env var. Default is stdio.

## Skills Catalog

Skills are named procedures the LLM invokes via the `get-skill(<name>)`
MCP tool — things like `grant-repo-access`, `onboard-new-app`, and so on.
Each skill is a structured instruction document with triggers, inputs,
and step-by-step actions the agent executes by composing other MCP tools.

### Source of truth: the JAS API

Skills live in the **`ja-platform-api` repo**, not in any bot. The
API owns both sides of the skill data:

- **Skill index** — `GET /api/v1/skills` returns `{ skills: [{ name, description, triggers }, ...] }`. This is the shortlist the LLM sees inside its system prompt, so it knows which skills exist and which trigger phrases should invoke them.
- **Skill bodies** — `GET /api/v1/skills/:name` returns the full procedure text, fetched on demand via the `get-skill` MCP tool.

**Why this matters for operations:** to ship a new skill or edit an
existing one, change it in the API repo and redeploy the API — **no bot
restart, no bot redeploy**, no cross-repo coordination. All bots pick up
the change automatically; see propagation timing below.

### How bots consume skills

`SkillsCatalog` in `@jas/core` keeps a local cached copy of the skill
**index** (name / description / triggers) in every bot. Behavior:

1. At **startup**, each adapter calls `skillsCatalog.start()` which fetches `GET /api/v1/skills` once and stores the result in memory.
2. A **background refresh** runs every `refreshIntervalMs` (5 minutes in all three adapters) via `setInterval`. On failure the last-good index is kept — refresh errors are fail-soft and never break an in-flight request.
3. On **every agent request**, `runAgent` calls `skillsCatalog.list()` — a cheap in-memory read, no network. The index is injected into the system prompt.
4. When the LLM decides to invoke a skill, it calls the `get-skill` MCP tool, which hits `GET /api/v1/skills/:name` directly. **The body is not cached in the bot**; it's fetched fresh every invocation.

This two-tier design keeps the hot path fast — just an in-memory read of
the index per request — while guaranteeing that the actual instructions
the LLM follows are always the current version from the API. If the
author edits a skill's body, the very next `get-skill` call sees the new
text; no wait, no cache invalidation, no restart.

### Propagation timing

| Change | How fast bots see it |
|--------|----------------------|
| Edit the body of an existing skill | Next invocation — fetched per-call via MCP |
| Rename / add / remove a skill from the index | Within the bot's refresh interval — up to 5 minutes |
| Change which skills a given client type sees | Up to 5 minutes (see "Per-adapter scoping" below) |

A newly-published skill won't appear in bots' system prompts until the
next scheduled refresh completes (up to 5 min). Until then, the LLM
doesn't know the skill exists and won't call it. Existing skills whose
body was edited never go stale, because the body isn't cached.

### Per-adapter scoping

Every skills-index fetch sends `X-Client-Type: web | slack | linear`.
The API uses this to filter which skills are visible per adapter — e.g.,
Linear-specific skills are hidden from Slack and vice versa — so each
bot's system prompt only advertises skills appropriate to its surface.
Changing a skill's visibility on the API side propagates with the same
5-minute refresh interval.

## Secret Management

### Principle: No Secrets in Env Vars

The JAS API loads all secrets from Infisical at startup. Only two bootstrap credentials are env vars:

| Env var | Purpose |
|---------|---------|
| `INFISICAL_UNIVERSAL_AUTH_CLIENT_ID` | Connect to Infisical |
| `INFISICAL_UNIVERSAL_AUTH_CLIENT_SECRET` | Connect to Infisical |

Everything else comes from Infisical:

| Secret | Path |
|--------|------|
| GitHub App ID, Installation ID, Private Key | `/apps/just-advance-hosting-services/api/` |
| Authentik OIDC Client ID, Client Secret, Issuer, Org URL | `/apps/authentik/just-advance-hosting-services/` |
| Okta OIDC client config (legacy path) | `/apps/okta/just-advance-hosting-services/` |
| ArgoCD AWS/OVH Server URLs and Auth Tokens | `/apps/just-advance-hosting-services/api/` |
| Service API Keys | `/apps/just-advance-hosting-services/service-keys/` |
| Service API Key Policies (admin ceiling per key) | `/apps/just-advance-hosting-services/service-key-policies/` |
| Authentik impersonation token (`authentik_api_token`) | `/apps/authentik/jas-agent-impersonation/` |
| Okta Service App (ES256 private key, legacy) | `/apps/okta/jas-agent-impersonation/` |
| LLM Config (base URL, API key) | `/apps/just-advance-hosting-services/agent/` |

The OIDC and impersonation paths are picked by `AUTH_PROVIDER`; the fixed paths
are the constants in `internal/config/secret_paths.go`, and the impersonation
paths are overridable via `AUTHENTIK_SERVICE_KEYS_PATH` /
`OKTA_SERVICE_KEYS_PATH`.

### Kubernetes Secret Sync

In production, `InfisicalSecret` CRDs sync secrets from Infisical into Kubernetes secrets. The Infisical Secrets Operator authenticates via AWS IAM Auth with a dedicated machine identity.

```yaml
apiVersion: secrets.infisical.com/v1alpha1
kind: InfisicalSecret
spec:
  authentication:
    awsIamAuth:
      identityId: bba27dda-14f8-4287-a5e4-8179b21e6553
      secretsScope:
        projectSlug: ja-platform
        envSlug: prod
        secretsPath: /apps/just-advance-hosting-services/service-keys
```

### Service API Key Lifecycle

1. Keys are created in Infisical at `/apps/just-advance-hosting-services/service-keys/`
2. The `InfisicalSecret` CRD syncs them to a K8s secret (`service-keys-secret`)
3. The JAS API's `ServiceKeyStore` loads keys from Infisical directly (not from K8s secrets) and polls every 5 minutes
4. MCP and frontend pods get the key from the K8s secret via `secretKeyRef`
5. To rotate: update the key in Infisical. The API picks it up within 5 minutes. Restart MCP/frontend pods to get the new key from K8s.

## Group Resolution Service Credentials

The JAS API resolves user groups by calling the identity provider directly, using
a dedicated service credential rather than anything tied to a human admin. Which
credential it loads is decided by `AUTH_PROVIDER` in `cmd/server/main.go`.

### Authentik (current)

1. **Secret**: `authentik_api_token` at `AUTHENTIK_SERVICE_KEYS_PATH` (default
   `/apps/authentik/jas-agent-impersonation`) — a service-account token with read
   access to users and groups, nothing more.
2. **Base URL**: `AUTHENTIK_ORG_URL`, or derived by stripping
   `/application/o/<slug>/` off the OIDC issuer. Startup fails loudly if neither
   yields a URL.
3. **User resolution** per request (`AuthentikUserResolver`):
   - `GET {url}/api/v3/core/users/?email=<email>` with
     `Authorization: Bearer <authentik_api_token>`
   - Groups are read from `groups_obj` on the returned user — one call, no
     follow-up request
   - Filter to `role_*` groups only
   - Cache result for 5 minutes (TTL)

### Okta Service App (ES256 private_key_jwt, legacy)

Retained for the `AUTH_PROVIDER=okta` path. Instead of an SSWS token (tied to a
human admin), it uses a dedicated Okta service app with OAuth2 client
credentials:

1. **Terraform** (`terraform-saas-okta-apps`) creates the Okta service app with:
   - `type = "service"`, `grant_types = ["client_credentials"]`
   - `token_endpoint_auth_method = "private_key_jwt"`
   - EC P-256 key pair (public key registered as JWKS, private key stored in Infisical)
   - `READ_ONLY_ADMIN` role for Management API access
   - `okta.users.read` and `okta.groups.read` API scopes

2. **At runtime**, the `UserResolver`:
   - Builds a JWT assertion: `iss=client_id, sub=client_id, aud=token_url, exp=now+5min`
   - Signs with ES256 using the private key
   - Exchanges for an access token at `POST {org_url}/oauth2/v1/token`
   - Caches the token (1 hour, with 30-second safety margin)
   - Uses `Authorization: Bearer <token>` for Management API calls

3. **User resolution** per request:
   - `GET /api/v1/users?search=profile.email eq "user@email"` → get user ID
   - `GET /api/v1/users/{id}/groups` → get groups
   - Filter to `role_*` groups only
   - Cache result for 5 minutes (TTL)

## Kubernetes Cluster Access

### Diagnostics (Pods, Logs, Events)

The JAS API accesses Kubernetes clusters for diagnostics (pod listing, log streaming, event watching) using a dedicated `jas-diagnostics` ServiceAccount on each cluster:

| Component | Location |
|-----------|----------|
| ServiceAccount | `jas-system/jas-diagnostics` on each cluster |
| ClusterRole | `jas-diagnostics-reader` (read-only: pods, logs, events, deployments) |
| Token | `jas-diagnostics-token` secret (long-lived SA token) |
| Kubeconfig | Stored in Infisical at `/apps/just-advance-hosting-services/api/kubeconfig` |

The kubeconfig contains contexts for all clusters, each pointing to the Pinniped concierge endpoint with the SA token. The API loads this kubeconfig at startup and uses it for all diagnostics operations.

### ArgoCD Operations (Sync, Status)

App sync and status operations go through the ArgoCD API, not directly to Kubernetes:

- ArgoCD server URLs and auth tokens loaded from Infisical
- Per-provider clients (AWS, OVH) created at startup
- Token-based auth (ArgoCD service account, not user identity)

## Deployment Architecture

All three services run in the `ja-hosting-services` namespace on `aws-tools-prod-1`:

| Service | Image | Port | Access |
|---------|-------|------|--------|
| `api` | `ja-platform-api:main` | 8080 | Public (via HTTPRoute) |
| `mcp` | `ja-platform-api:main` (different entrypoint) | 8081 | Internal only (ClusterIP) |
| `web` | `ja-platform-frontend:main` | 3000 | Public (via HTTPRoute) |

The API and MCP share the same Docker image (scratch-based, zero OS packages). The MCP uses `./jas-mcp` as its entrypoint instead of `./ja-platform-api`.

### Frontend Config Loading

The frontend loads OIDC config from the JAS API at startup via `instrumentation.ts`:

1. Next.js server starts
2. `register()` hook calls `GET /api/v1/agent/config` with the service API key
   (retries up to 10 times, then throws — the server refuses to run without
   config)
3. Receives the active provider's client ID, client secret and issuer
4. Sets them as `process.env.AUTHENTIK_*` for NextAuth
5. No OIDC client env vars needed on the production deployment

In **local dev** this is not sufficient on its own: Next's dev server does not
propagate that `process.env` write to the request worker, so `AUTHENTIK_*` are
also set as real container env in `compose.yaml`. See the frontend README
§ "Authentik in Local Dev".

## Agent Adapters (ja-platform-agents)

All three adapters live in a single TypeScript pnpm monorepo
(`ja-platform-agents`) and share a common core. Each adapter translates
its platform's event model into a `runAgent(...)` call.

### Web chat (`packages/web`)

- Hono HTTP server, `POST /chat` endpoint, SSE response stream via Vercel AI SDK's `toUIMessageStreamResponse()`.
- Authenticated with the frontend's service API key (`Authorization: Bearer`).
- User identity comes from the `X-On-Behalf-Of` header (set by the Next.js server from the user's NextAuth session).
- Admin mode is NOT auto-enabled here — web chat runs strictly as the authenticated user.

### Slack bot (`packages/slack`)

- `@slack/bolt` Socket Mode (no public ingress needed).
- Trigger events:
  - `app_mention` — user types `@jas <question>` in a channel.
  - `reaction_added` — user reacts with the configured trigger emoji (`SLACK_TRIGGER_EMOJI`, default `robot_face`, current deployment `jas`).
- User identity resolved via Slack's `users.info` — see "How each adapter resolves the user email" above.
- Auto-admin for eligible users — see "Admin Mode" above.
- Lifecycle UX: bot reacts `:eyes:` while working, replaces it with `:white_check_mark:` on success or `:x:` on error, and streams the final response by updating a placeholder message posted in-thread.

### Linear agent (`packages/linear`)

- Hono webhook on `POST /webhook/linear`, HMAC-signed (`linear-signature` header verified against the webhook secret).
- Handles `AgentSessionEvent` with two action types:
  - `created` — new session kicked off by a user mention or delegation. User intent comes from `payload.promptContext` (a pre-formatted XML string with issue title, description, and prior comments).
  - `prompted` — follow-up comment in an existing session. User's new message is in `payload.agentActivity.body`. Prior conversation is **not** included in the webhook; we fetch it via GraphQL (see "Linear conversation history" below).
- User identity resolved via Linear's `user(id)` GraphQL query — see "How each adapter resolves the user email" above.
- Auto-admin for eligible users — see "Admin Mode" above.
- Agent progress is emitted back to the Linear UI as `agentActivityCreate` mutations — `thought`, `action` (tool calls), `response`, `error`, `elicitation`.

### Linear conversation history

Linear's `prompted` webhook contains only the new comment — no prior turns.
To give the LLM full context, `fetchSessionHistory` (in `packages/linear/src/context.ts`) executes a GraphQL query against Linear:

```graphql
query AgentSessionActivities($sessionId: String!) {
  agentSession(id: $sessionId) {
    issue { identifier title description }
    activities(first: 100) {
      nodes {
        id
        createdAt
        content {
          __typename
          ... on AgentActivityPromptContent { body }
          ... on AgentActivityResponseContent { body }
          ... on AgentActivityElicitationContent { body }
        }
      }
    }
  }
}
```

The result is mapped to alternating `user` / `assistant` messages, with the
issue title + description prepended as the initial user turn so the LLM
sees the original ask. Activities of type `thought` / `action` / `error` are
skipped — they're internal to the agent loop and would only confuse the LLM
if replayed. If the GraphQL fetch fails for any reason, the handler falls
back to using the new comment alone as the sole user message and logs a
warning — the agent still responds, just without prior-turn context.

### Per-request log tagging

All three adapters use `@jas/core`'s `withLogContext(tag, fn)` +
`log.info/warn/error` (backed by Node's `AsyncLocalStorage`) so every log
line produced while handling a single request is prefixed with a stable
UID. This lets you demultiplex concurrent requests from `docker logs`
output with `grep "\[JA-1709\]"`.

| Adapter | Tag |
|---------|-----|
| Linear  | Ticket identifier from `agentSession.url`, e.g. `JA-1709` |
| Slack   | Thread ts, e.g. `1708012345.678901` |
| Web     | Requester email from `X-On-Behalf-Of` |

Startup banners (`[agents-linear] Starting...`) and one-off pre-request
event logs (`[slack] bot user id: ...`) are intentionally left untagged.

## Adding a New Agent

To connect a new agent:

1. **Create a service API key** in Infisical at `/apps/just-advance-hosting-services/service-keys/<agent-name>`.
2. **Add a new package** under `ja-platform-agents/packages/<agent-name>` mirroring the existing adapters. Implement the event handler, resolve user email from the platform, then hand off to `@jas/core`'s `runAgent`.
3. **Set the `X-Client-Type` header** (e.g., `"linear"`, `"slack"`) when calling `loadAgentConfig`, `SkillsCatalog`, and `UserIdentityCache`. The API uses this to scope skill visibility per client type.
4. **Use MCP via `runAgent`** — the core wires `Authorization: Bearer <service-api-key>`, `X-On-Behalf-Of: <email>`, and (when applicable) `X-Admin-Mode: true` headers automatically per tool call.
5. **Opt into per-request logging** by wrapping the per-request entry point in `withLogContext(tag, fn)` — any `log.*` calls transitively invoked will carry the tag.
6. RBAC enforcement is already end-to-end: the user's groups constrain what the LLM can do via tools, even when admin mode is on.
