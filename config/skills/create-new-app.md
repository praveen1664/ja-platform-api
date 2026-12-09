---
name: create-new-app
description: Scaffold a new application in JAS within an existing project, avoiding stale chart versions and unnecessary cluster-specific config
triggers:
  - "create a new app"
  - "deploy a new app"
  - "scaffold app"
  - "new app"
  - "add a new application"
  - "bootstrap app"
  - "create app"
  - "deploy <name> to <cluster>"
  - "set up a new service"
  - "stand up a new app"
---
# Create New App

## When to use this skill

The user is asking you to stand up a brand-new application inside an
**existing project**, on a specific cluster. Examples:

- *"deploy a new app `foo-api` to `apps-dev-1`"*
- *"create a new service `bar` in `ja-testing`"*
- *"scaffold `jas-linear-e2e-demo` on aws/apps-dev-1"*

If the user is asking for a new **project** (not an app inside an existing
one), that is a human-driven setup — there is no `create-project` MCP tool.
Acknowledge the ask, explain that new projects currently require a platform
admin to bootstrap, and ask which existing project the app should live in.

## Critical pitfalls (read before doing anything)

These show up every time and produce stale or over-specific PRs if ignored.

### 1. A single peer app is NOT a template

Looking at one existing app for inspiration is fine. Treating its `values.yaml`
as authoritative is not — you will inherit that app's specific history:
its chart version pin, its node constraints, its tolerations, its historical
quirks. **Peer apps are inspiration, never templates.**

If the project has more than one app, sample **2–3 peers** with `get-app`
and look for what they agree on. Treat their common ground as project
convention; treat divergences as optional choices that don't automatically
apply to you.

### 2. Chart version ≠ "whatever the first neighbour pins"

`get-helm-chart-schema` called **without** a `version` argument returns the
schema of the **latest** released chart version. Use it. Only pin to an
older version if:

- The user explicitly asked for that version, or
- Every peer app in the project agrees on that version AND a recent
  release notes / commit explains the pin.

If two peer apps disagree on version, prefer the newer one. Do not copy the
older one just because you saw it first.

### 3. `nodeSelector`, `tolerations`, `affinity` are opt-in, not default

These belong only to apps that genuinely need to land on specific node pools
(GPU workloads, ARM nodes, dedicated tainted node groups). A plain HTTP
service does **not** need them. If a peer app has them, that is a hint the
cluster has such pools available — not that every app must target them.

**Unless the user explicitly asks for a specific node pool, or the workload
requires special hardware, omit these fields entirely.** The scheduler will
place the pod on whatever nodes it can.

### 4. Start minimal; add nothing speculatively

Only include `values.yaml` fields that are:

- Explicitly requested by the user, or
- Required by the chart schema, or
- Project-wide convention (observed consistently across 2+ peer apps — e.g.
  image registry proxy prefix).

Do NOT speculatively add `podAnnotations`, `podDisruptionBudget`,
`autoscaling`, `antiAffinityPreset`, `serviceMonitor`, `extraContainers`,
extra env vars, or probes unless the user asks or the chart requires.

## Procedure

1. **Collect the inputs.** You need:
   - App name (DNS-safe, lowercase, hyphens allowed)
   - Cluster (e.g., `apps-dev-1`)
   - Project ID (e.g., `ja-testing`)
   - Provider (`aws` or `ovh`)
   - Container image (repository + tag)
   - Container port
   - Replicas (default to `1` if unspecified)

   If any of these cannot be determined from the ticket and cannot be safely
   defaulted, ask the user rather than guess.

2. **Verify the targets exist.**
   - `list-projects` → confirm the project ID.
   - `list-apps --cluster X --project Y` → confirm the app name is not
     already taken and see what peers exist.

3. **Fetch the latest chart schema.**
   - `get-helm-chart-schema` with `chart=generic-app` and
     `repo=oci://justadvancetechnology.jfrog.io/ja-helmoci-virtual` (the standard
     repo for this org), **no version argument**. This is your schema of
     record for the latest chart.

4. **Sample peer apps — but only as inspiration.** If 2+ peer apps exist in
   the same project or cluster, `get-app` on 2–3 of them and compare:
   - Fields present in all peers → likely project-wide convention (keep).
   - Fields present in only one peer → likely that app's quirk (drop
     unless user asked).
   - Chart versions → prefer the newest observed; if they all agree and the
     latest from step 3 is newer, still prefer latest.

5. **Draft minimal `values.yaml`.** Include:
   - `nameOverride` (the app name)
   - `replicaCount` (user-specified or `1`)
   - `image.repository`, `image.tag`, `image.pullPolicy` (use project
     registry convention if observed; otherwise user-provided values)
   - `service.type` (`ClusterIP` unless stated otherwise), `service.ports`
     (one entry matching the requested container port)
   - `deployment.enabled: true`
   - `serviceAccount.create: true`
   - If the user asked for ingress / HTTPRoute: add `HTTPRoute` (preferred
     on istio-based clusters) or `ingress`; otherwise omit entirely.

   Do NOT include `nodeSelector`, `tolerations`, `affinity`, `autoscaling`,
   `podDisruptionBudget`, `podAnnotations` unless the user asked or the
   schema requires.

6. **Draft `kustomization.yaml`** referencing:
   - `name: generic-app`
   - `repo: oci://justadvancetechnology.jfrog.io/ja-helmoci-virtual`
   - `version:` → the latest version (step 3); if you cannot determine the
     exact version string from the schema response alone, sample peer apps'
     `kustomization.yaml` and pick the newest version observed — then flag
     in your summary that you used the newest peer-observed version.
   - `valuesFile: values.yaml`
   - `releaseName:` the app name
   - `namespace:` the project ID

7. **Create the files** via repeated `create-app` calls (one per file). The
   JAS backend opens a single PR automatically.

8. **Summarise your choices in the final reply.** For each non-default
   decision — chart version, any optional field, any peer-app pattern you
   copied — state *why*. Reviewers read this summary; a PR that bundles
   unexplained copied blocks will be rejected.

## Red flags — stop and ask the user

- Cluster or project cannot be confirmed via `list-projects` / `list-apps`.
- Requested image does not match any registry the project normally uses
  (possible typo).
- A peer app has unusual config (GPU, large resources, HostNetwork,
  elevated privileges) that doesn't match the user's stated ask.
- You cannot fetch the chart schema (chart name wrong, registry unreachable).
- Two peer apps disagree wildly on chart version and there's no recent commit
  explaining which is current.

## Related MCP tools

- `list-projects` — confirm project exists
- `list-apps` — find peer apps, verify uniqueness
- `get-app` — read a peer app's files as inspiration
- `get-helm-chart-schema` — fetch latest chart schema
- `create-app` — create one file in the new app's directory
- `release-list`, `release-get` — inspect a peer's rendered helm release
- `get-project-config` — read project-wide conventions
