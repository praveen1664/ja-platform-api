# Dev/prod credential segregation

Status: **the exposure this document was opened for is closed, but a larger one
is open** — see §3d (2026-08-03): the Infisical machine identity in the local
`.env` is an org-admin credential that reads prod secrets directly, bypassing
every control below. Tracked in
[JA-3076](https://linear.app/justadvancetechnology/issue/JA-3076).
The prod service key has been rotated
(zero downtime, exposed value now rejected) and dev no longer holds any
prod-privileged credential except the two accepted-risk ones. Code is complete and
self-reviewed but **not pushed**; the ArgoCD account work is split out to
[JA-3036](https://linear.app/justadvancetechnology/issue/JA-3036). Not yet reviewed by a
human.
Date: 2026-07-24, updated 2026-07-27 after executing the ops rollout.

**Residual risk, stated plainly — reduced 2026-07-29, not eliminated.** JAS no
longer holds the shared `github_actions` token anywhere: prod uses the `jas`
ArgoCD account, dev uses `jas-readonly` (JA-3036, §4 item 1). What remains is
history, not current state — the old value still sits in dev Infisical's version
history, so anyone with dev read access can recover it. Its blast radius is now
much smaller than when this document was written: after argocd#9470 the
`github_actions` account holds only `applications, get` and `projects, get`, and
`policy.default` no longer grants pod logs, so a recovered token reads
application state and nothing else. Rotating it is CI's call, and nothing in JAS
depends on it any more.

**Correction, 2026-07-27 (JA-3036).** Earlier revisions of this document said
that token carried sync/rollback/override. It does not, and never did:
`github_actions` holds exactly `applications, get` and `projects, get` on both
clusters (the only grants for it in `justadvancetechnology/argocd`), and
`policy.default: role:readonly` adds read-only on top. There is no `sync`,
`override`, `delete`, `update` or `exec` grant anywhere. The exposure was
information disclosure at full prod scope — which includes pod logs, so secrets
and PII — not mutation. Severity claims below are corrected in place.

This document records a security finding, the decisions taken, and the work that
remains. It is a decision log for review, not a spec.

---

## 1. The finding

The question that started this: *"how can I protect JAS so someone with codebase
access can't do bad things? Right now, running it locally, I could change the
groups allowed to be admin and become admin."*

The first half of that fear turned out to be unfounded, and the second half
turned out to be worse than described.

**Editing the RBAC code locally achieves nothing against production.** Identity
comes from a `groups` claim in an OIDC ID token whose signature is verified
against the trusted issuer (`internal/middleware/auth.go:128-150,163`). The
admin-role mapping is compiled into the *deployed* binary
(`internal/rbac/service.go:26-29`). Every privileged action is re-checked
server-side; `X-Admin-Mode` is refused unless the caller's *verified* groups
already grant admin (`auth.go:207-215`). Nothing a person edits on their laptop
changes what production believes.

**The real problem: the dev environment was trusted with production
credentials.** `populate-dev-secrets.sh` copied prod secrets into the dev
Infisical env so `docker compose` could boot. RBAC is irrelevant to this: an
operator who holds prod credentials does not need to defeat the doorman, they
walk around the building.

Three production-reaching capabilities were handed to anyone able to run the
stack locally:

| Capability | Source | Impact |
|---|---|---|
| Prod `jas-agent` service key | `populate-dev-secrets.sh:100-101` | **Full admin on the live prod API.** The key is valid against prod, and `X-On-Behalf-Of: <any admin>` + `X-Admin-Mode: true` inherits that admin's real groups (`service_auth.go:88,97` → `auth.go:96,207`). No allowlist restricted which user a key could name. Admin emails are not secret. |
| Prod ArgoCD tokens (AWS + OVH) | `populate-dev-secrets.sh:79-82` | Read every application **and every pod log** on **both** production clusters (435 apps). No mutation — see the correction above. |
| Prod Authentik impersonation token | `populate-dev-secrets.sh:98-99` | Read IdP group memberships. |

The GitHub App key was also copied, but see the decision below.

Root cause in one sent: **a developer-runnable environment held credentials that
reach production.**

---

## 2. Decisions

### Taken by Advancetechie

1. **GitHub App: keep sharing the same credential.** It can only open pull
   requests, so the worst a dev instance can do is raise a PR, which still needs
   review and merge. Capability removed from the threat list.
   *Assumption worth confirming once:* the App genuinely cannot push to a
   protected branch and holds no admin scope.
2. **ArgoCD in dev: read-only scoped token,** not a dev ArgoCD instance and not
   the prod token. Accepted trade-off: local operators can read prod cluster
   state (information disclosure) but cannot mutate.
3. **ArgoCD logs: denied,** except the `ja-testing` namespace on the dev
   cluster. Prod pod logs can leak secrets and PII, so they stay off-limits from
   a laptop.
4. **Bots sometimes need admin,** so no hard block on service-token elevation.
5. **External agents (slack/linear) may assume platform tier, never full admin.**
6. **Authentik dev token: read users/groups only.** Low risk, done for hygiene.
7. No Linear ticket for this work.

### Taken autonomously (flagged for review)

8. **The cap is a per-credential ceiling, applied at one chokepoint.** The nine
   downstream admin checks in `authorization_service.go` were each of the form
   `user.AdminMode && rbac.AdminTierOf(role) >= X`. Patching a cap into nine
   conditionals means a tenth added later silently escapes it, so they were
   collapsed onto `user.EffectiveAdminTier(role)`, which folds in both admin mode
   and the cap. Future call sites inherit the cap for free.
9. **Assume-role is bounded by the *capped* tier, not the raw group tier.**
   Without this a read-capped key could assume `role_ja_admin` and recover
   exactly the privilege the cap removed.
10. **Key policy parsing lives in `ServiceAuth`, not `ServiceKeyStore`.** The
    store stays a dumb fetcher, there is exactly one place that interprets a key,
    and the existing `name→value` plumbing needed zero changes.
11. **Fail-closed parsing rules.** Unparseable policy or missing `key` field →
    the key is *dropped entirely* rather than loaded unrestricted. Unrecognised
    `maxAdminTier` → key stays usable but wields no admin, and warns (a typo
    should not silently grant privilege, nor take a bot fully offline). A policy
    that does not declare a tier defaults to `none`.
12. **A bare legacy token gets no admin capability.** Consequence: see the deploy
    ordering warning in §5.
13. **The impersonation allowlist is checked before the IdP lookup,** so a
    rejected subject costs no resolver call and the resolver cannot be used to
    probe which emails exist.
14. **ArgoCD credentials made optional at boot.** This one goes beyond the
    original plan and is the decision most worth challenging, so the reasoning in
    full: `LoadSecrets` previously returned an error when an ArgoCD secret was
    missing, and `main.go` turns that into `log.Fatal`. So the API could not start
    without a production-grade ArgoCD token. **That is the pressure that caused
    the prod tokens to be copied into dev in the first place.** If booting demands
    a prod token, people paste the prod token. It is safe to relax because the
    downstream code was already written for the absent case and simply
    unreachable: `main.go:170-172` warns when the client map is empty,
    `deployment_sync_app.go:45-46` and `diagnostics_service.go:70` both return a
    clean error, and `secrets.go` already treats the Notion token this way. A
    provider is now registered only when both its URL and token are present.
15. **The dev bootstrap replaces a bare legacy service key rather than
    preserving it.** A bare token in the dev store is almost certainly the value
    previously copied from prod, which is precisely what must not sit on a
    laptop.

---

## 3. What the code now does

A service API key is two secrets of the same name in two sibling paths. The split
is load-bearing — see §5 for why putting the policy in the value breaks prod.

```
service-keys/<name>          "raw-token"        <- the client credential, bare
service-key-policies/<name>  {"maxAdminTier":"read","allowedSubjects":["a@b.io"]}
```

An inline form (`{"key":"…","maxAdminTier":"…"}` in the value) is still parsed and
is fine where nothing else consumes that value, but it must not be used in any
environment whose clients read the secret. A key with no policy entry wields no
admin.

- `maxAdminTier` (`none` | `read` | `full`) becomes the credential's
  `rbac.AdminCap`, an upper bound applied on top of whatever tier the
  impersonated identity would otherwise grant. A cap can only lower a tier, never
  raise one, so a cap can never itself be an escalation.
- `allowedSubjects` restricts which emails the key may pass in `X-On-Behalf-Of`.
  Absent or empty means any subject. Matching is case-insensitive because the IdP
  and callers disagree on email casing.
- Interactive OIDC/JWT users are completely unaffected: the zero-value cap is
  *uncapped*.
- `/me` reports the capped tier, so a credential never advertises privilege it
  will be denied. The RBAC policy endpoint's full-policy exposure gate respects
  the cap. Audit logs record the tier actually in force, plus the identity's own
  tier when a cap lowered it.

### Commits (branch `main`, **not pushed**)

| Commit | Contents |
|---|---|
| `3427c26` | `feat(rbac): cap admin tier per credential` — `rbac.AdminCap`, `ParseAdminTier`, `authctx` chokepoint methods, rewiring of the 9 authorization sites, handlers and audit logging |
| `d5a5192` | `feat(rbac): give service keys their own policy` — JSON policy form, `allowedSubjects`, fail-closed parsing |
| `6590807` | `fix(config): make argocd secrets optional at boot` — decision 14 |
| `ca12763` | `refactor(rbac): drop dead HasAdminRole helper` — removed a cap-blind helper whose docstring still advertised it as the way to gate admin |
| `a03fd89` | `fix(rbac): require membership for assume-role` — §3b review fixes: assume-role membership, duplicate-token determinism, BOM |
| `7821297` | `fix(rbac): move key policies to own secret path` — §5 defect: policies moved off the client-facing value onto a sibling path |

Full suite: **1609 tests pass**, `go vet` and `gofmt` clean.

### Changed but not committable

`compose.yaml` and the root `AGENT.md` live in `jas/`, which is not a git
repository. Those edits exist in the working tree only.

**`populate-dev-secrets.sh` no longer exists (removed 2026-07-29, Advancetechie).** It
was a one-off he ran to populate the dev environment, not a tool anyone else
uses, so earlier references to it in this document describe history only. What
replaced it is nothing: the dev secrets are already in Infisical, and the local
stack reads them itself — `.env` carries the Infisical machine identity and
`compose.yaml` sets `SECRET_ENV=dev`, so the API fetches the dev environment at
boot. A developer supplies only their own kubeconfig at
`~/.config/jas/kubeconfig`, which `compose.yaml` mounts read-only at
`/etc/jas/kubeconfig`.

Consequence worth stating: nothing now *checks* the dev/prod split on the way in.
The split is enforced only by what is stored in each Infisical environment, so
anyone hand-editing dev secrets can reintroduce a prod credential without a
warning. §4 item 1 is what makes that unlikely to matter for ArgoCD — dev holds
`jas-readonly`, which cannot mutate anything.

---

## 3b. Adversarial review of the above (and what it found)

The cap commits were reviewed against seven stated invariants. Three defects were
found and fixed; one is a pre-existing hole left open and flagged.

**Fixed — `X-Assume-Role` escaped the cap entirely (was HIGH).** The gate only
bounded the *admin tier* of the assumed role, but `rbac.AdminTierOf` returns
`None` for every ordinary project role, so any project role cleared it, while
`AuthorizationService.resolveRoles` substitutes the assumed role with no
membership check. A key capped at `read` could therefore: enter admin mode, read
`/api/v1/rbac/policy` (which in admin mode enumerates every role's per-project
write/secrets flags — free target selection), then assume any write-capable role
and obtain write + secrets + logs on that project. Repeat per project. That is
the entire privilege the cap was built to remove.
Fix: an assumed role must be one the caller holds, unless their effective tier is
`full` (a full admin already holds everything cross-project, so assuming a role
is a genuine narrowing and "inspect as role" still works).

> **Behaviour change worth your attention:** this also closes the hole for a
> *human* read-tier admin (`role_ja_platform_devops`), who could previously
> assume an unheld write-capable role. They can no longer assume a role they do
> not hold. It costs them nothing for reading (admin mode already grants
> cross-project read) and it matches the intent already documented in that
> function. An existing test asserted the permissive behaviour and was updated —
> it dated from when admin mode was a flat bypass, where assuming any role really
> was a narrowing; the tier split silently turned it into a widening. **If the
> frontend admin pane offers an arbitrary-role dropdown to platform-tier admins,
> it will now get 403s for unheld roles.** Not verified in the frontend.

**Fixed — duplicate token produced a nondeterministic ceiling (was MEDIUM).**
`storeKeys` did last-writer-wins over a Go map range (randomized order), and the
key store re-runs it every poll. Two secrets resolving to the same token — very
plausible mid-migration, e.g. `jas-agent` still bare while `jas-agent-v2`
declares `full` — would make the effective cap *flip between refreshes*.
Duplicates now resolve to the strictest combination (`AdminCap.Stricter`, which
is commutative; allowlists intersected), logged at error level with `audit=true`.
This required tracking `subjectsRestricted` separately from the allowlist map,
because an empty map previously meant allow-all, which would have made an empty
intersection of two disjoint lists mean allow-all — the exact opposite of intent.

**Fixed — UTF-8 BOM (was LOW).** `strings.TrimSpace` does not strip U+FEFF, so a
BOM-prefixed policy failed the `{` check and became a bare token equal to the
whole JSON document. Not an escalation (that path hard-codes cap `none`) but it
broke the key and made the policy document a valid bearer token.

**NOT fixed, pre-existing, and it caps how much all of the above buys you:
`/api/v1/agent/config` leaks secrets to any service key.**
`internal/http/handler/agent_config_handler.go:85` gates solely on
`user.ImpersonatedBy != ""` — i.e. "is this a service identity". `AdminCap`,
`AdminMode`, `Groups` and `allowedSubjects` are all irrelevant there. **Any**
valid service key, including a legacy bare token capped at `none` with no
`X-On-Behalf-Of` at all, receives the OIDC client secret and, with
`?adapter=slack|linear`, the bot platform tokens and Linear webhook secret.

So the honest scope statement: the cap stops a leaked key from *acting* as a full
admin, but a leaked key still *exfiltrates* those secrets from this one endpoint.
Fixing it properly means scoping which adapters a key may fetch — naturally an
extension of the per-key policy (e.g. an `allowedAdapters` field) rather than a
blanket tightening, since the bots legitimately need their own config. Left
undone deliberately: it is outside the approved scope, and a blind tightening
would break the bots. Recommend doing it next.

### Invariants confirmed to hold

Cap only lowers, never raises; interactive OIDC/JWT users byte-identically
unaffected (zero-value cap is uncapped, and the two rewritten predicates are
logically identical for an uncapped user); malformed policy fails closed with no
zero-value policy ever reaching `Authenticate`; `AdminCap`'s unexported fields
make it unconstructable-uncapped via JSON and it copies by value; the cap is
never lost mid-request (same pointer throughout); atomic key swap has no torn
read and every race outcome is fail-closed; ArgoCD-optional introduces no nil map
write or nil deref, and the ArgoCD-free code path still authorizes every result.
Token comparison is a Go map lookup (full-string hash, no per-byte early exit),
so constant-time comparison would buy nothing here.

## 3c. Live findings from executing the ops work (2026-07-27)

Verified against the real systems, not inferred.

**The prod ArgoCD credential is the shared `github_actions` CI account — and the
dev copy is byte-identical.** Both `argocd_aws_auth_token` and
`argocd_ovh_auth_token` resolve to `username: github_actions` on
`argocd.aws.justadvancetechnology.dev` and `argocd.ovh.justadvancetechnology.dev`. That account can
list **435 applications** across both clusters. Only two ArgoCD accounts exist at
all — `admin` (login-only) and `github_actions` (apiKey, currently 2 live
tokens). There is no JAS-specific account and no read-only account.

Two consequences, both of which change earlier assumptions:

1. The credential on every developer laptop is not "JAS's ArgoCD token", it is
   **the org's CI account token**, with CI's blast radius.
2. **Rotating it would break CI for everyone**, not just JAS. Decision 2's
   "read-only scoped token" therefore cannot be delivered by rotating this
   token — it needs a *new, dedicated* account. See §4.

**What that account can actually do (verified 2026-07-27, JA-3036).** Read
only. `p, github_actions, applications, get, *` and `p, github_actions,
projects, get, *` are its only policy lines on either cluster, and 60 days of
`argocd-server` logs show it calling `List`, `ManagedResources`,
`ServerSideDiff` and `SettingsService/Get` — all covered by `applications, get`
— with zero permission denials. Two corollaries:

- The laptop exposure was read-everything, not sync. Corrected above.
- **JAS's own `app sync` against prod ArgoCD is failing 403 today**, because
  nothing in either policy grants `applications, sync` to `github_actions`. The
  dedicated `jas` account fixes that, which makes the new token a capability
  *increase*, not a like-for-like swap.

**`policy.default: role:readonly` made the planned log restriction
unimplementable, and this is the load-bearing finding.** ArgoCD evaluates
`policy.default` in a separate `Enforce` pass with the subject replaced by the
default role (`argo-cd v3.2.3 util/rbac/rbac.go`, `enforce()`), and builtin
`role:readonly` contains `p, role:readonly, logs, get, */*, allow`. Their docs
put it beyond doubt: *"All authenticated users get at least the permissions
granted by the default policies. This access cannot be blocked by a `deny`
rule."* So decision 3's "deny logs globally with an `ja-testing` carve-out"
could not work at all — the deny would be a no-op, and within a single pass a
deny beats an allow, so a global deny plus a narrow allow denies everything.
The only lever is the default itself, which JA-3036 replaces with a custom
`role:authenticated` (an exact mirror of `role:readonly` minus `logs, get`).

**JAS never read pod logs through ArgoCD in the first place.** `app logs` goes
through the Kubernetes API (`internal/client/kube/client.go:439 GetLogs`) using
`KUBE_CONFIG_PATH` — on a laptop that is the developer's own
`~/.config/jas/kubeconfig`, so their k8s credentials already bound it. The
ArgoCD log restriction is defence-in-depth on the token itself, for someone
pointing `argocd` or `curl` at prod directly. No JAS feature changes.

**The Authentik impersonation token is genuinely narrow — confirmed, not
assumed.** It maps to `svc-jas-agent-impersonation`, `is_superuser: false`, no
group memberships, type `service_account`. `GET /core/tokens/` returns HTTP 200
but a count of **1** (Authentik scopes list results by object permission, so it
sees only its own token). Decision 6's "low risk" holds.

**Dev is now severed from prod, and the severance is verified end to end.** The
dev `jas-agent` secret was confirmed byte-identical to prod, then replaced with a
freshly generated dev-only token in policy form
(`{"key":"…","maxAdminTier":"read"}`), with the inner token mirrored into the
local `.env`. Presenting that dev key to the **production** API
(`ja-hosting-api.aws.prod-justadvancetechnology.xyz`) with
`X-On-Behalf-Of: <an admin>` + `X-Admin-Mode: true` returns **401** — it is not
recognised as a service token and falls through to the JWT path. The
laptop→prod-admin path via the service key is closed.

**Caveat that still argues for rotating prod: Infisical keeps version history.**
The dev secret is now v2, but v1 held the production value and remains in the
secret's history for anyone with dev read access. Severing the current value does
not un-expose the old one.

## 3d. The bootstrap credential itself was never scoped (2026-08-03)

Everything above reasons about *which secrets* dev holds. It never asked what
the credential that fetches them can reach. Probed read-only against
`https://app.infisical.com`:

The `.env` identity is the org identity named **`admin`**
(`36ca7185-dcd2-4773-b685-0333b8425e0f`, org
`bd3329c0-dc33-48c9-9333-e355e4d7df1e`), **org role `admin`**, created
2024-05-21. It enumerates all **30 workspaces** (each dev/staging/prod).
`ja-platform`/`prod`/`/apps/just-advance-hosting-services/api` → 200, 11
secrets; the sibling `service-keys` path → 200, 1 secret, which is the live
prod service token. Universal-auth trusted IPs are `0.0.0.0/0` and `::/0`;
access-token TTL and max TTL are both 2592000s. Only two org-admin identities
exist (`admin`, `urgent`) out of 21.

Consequence for this document: **§3's severance is real but not sufficient.**
The dev `jas-agent` value is genuinely a dev-only token and prod genuinely
returns 401 to it — that all still holds. But the laptop→prod path it closed
was never the shortest one. A developer does not need the dev service key to
reach prod; they hold a credential that reads the prod service key out of
Infisical directly, and the API is not in that path at all. `SECRET_ENV=dev`
bounds what the API *fetches*, not what the credential *can* fetch.

This is item 5 of §4, promoted from "consider" to a tracked finding:
[JA-3076](https://linear.app/justadvancetechnology/issue/JA-3076).

**Dev side done, same day.** Identity `jas-local-dev`
(`282f7a15-1e5d-4a64-8dad-5830b3bae1b9`), org role `no-access`, one project
membership on `ja-platform`, custom role `jas-local-dev-read`, access-token
TTL 3600s. Four permission rows, all conditioned on environment `dev`:
`describeSecret` + `readValue` on `$glob /apps/just-advance-hosting-services/**`,
folder `read` on the same glob, and `describeSecret` + `readValue` on exactly
`/apps/authentik/just-advance-hosting-services` and
`/apps/authentik/jas-agent-impersonation`. Verified: the dev paths return the
same key sets `admin` saw, prod single-secret GET is `403`, a write to an
allowed dev path is `403`, another workspace is `403`, workspace enumeration is
1 (was 30), and the api boots clean on it — OIDC discovered, Authentik service
credentials loaded, both ArgoCD providers up, service keys loaded, `/health`
200, 0 restarts.

Two things that scoping exercise surfaced, both worth carrying forward:

1. **The OIDC secrets live outside the app's own subtree.** A role granting only
   `/apps/just-advance-hosting-services/**` boots nothing: `LoadSecrets` returns an
   error on a failed OIDC read and `main.go` fatals. Full inventory now in
   `README.md` § "Secret store layout".
2. **Infisical denies reads by filtering, not refusing.** A path the identity
   may not read lists as `200` with an empty array. A mis-scoped role therefore
   presents as "secret not found", never as a permission error — so any
   verification of a scope has to assert a positive control (the expected keys
   are present) and not just the negative one.

Still open, and why the ticket is not closed: `admin` is untouched — not
rotated, not deleted, org role unchanged — because whether CI, terragrunt or the
InfisicalSecret operator authenticate as it is unknown, and rotating it blind
would be the ArgoCD `github_actions` mistake again. Other developers' `.env`
still holds it. Whether the prod api also runs as `admin` is unchecked; if it
does, that is a separate conversation, since prod genuinely needs the breadth
for the user-facing `jas secrets` feature.

---

## 4. Outstanding ops work

None of this can be done from the repo, and some of it is deliberately left for
a human because it is destructive or outward-facing.

Status key: **[done]** completed and verified · **[blocked]** needs a credential
or authority I do not have · **[hold]** deliberately not done, premise changed.

1. **[in progress — JA-3036] Create dedicated ArgoCD accounts, then mint tokens.**
   Ref: https://linear.app/justadvancetechnology/issue/JA-3036
   Revised from "mint read-only tokens" because of §3c: there is no JAS account
   to mint against, only the shared `github_actions` CI account. Two PRs are open
   against `justadvancetechnology/argocd` and **must merge in this order**:
   a. **[open — argocd#9474] Repair the dead developer log grants first.** Every
      AppProject `developer` role writes its grant as
      `<project>/apps-dev-*/*` — three segments. A logs object is
      `<project>/<application>` (one slash) and ArgoCD compiles globs without `/`
      as a separator, so the pattern demands a slash no object has. All 68 were
      dead, which means the `role:readonly` default has been silently serving
      those developers org-wide instead. 67 files, 67 lines, every one a
      `logs, get` object; 281 enforcer assertions went from 68 failures to 1
      (the deliberately untouched `ja-sierra` admin line, JA-3044).
      Without this, flipping the default would strip the ArgoCD log view from
      ~15 people across 8 groups, 4 of whose groups have no `pinniped-developer`
      kubectl fallback.
   b. **[open — argocd#9470] Then the accounts and the floor.** Adds
      `accounts.jas` and `accounts.jas-readonly` (capability `apiKey`) to
      `argocd-cm`; replaces `policy.default: role:readonly` with a custom
      `role:authenticated` holding only `applications`/`applicationsets`/
      `clusters`/`projects` get (scoped to 60 days of observed traffic); grants
      `jas` read + sync, and `jas-readonly` read plus
      `logs, get, ja-testing/apps-dev-1-jatproj81-*`. **No deny rules** —
      see §3c on why they cannot work. Landed via the `jas` tool per the repo
      rule; the AppProject repair in (a) could not be, since no `jas` command
      reaches `*/projects/*/app-project.yaml`.
   c. **[done 2026-07-29] Mint tokens.** Never actually blocked:
      `admin.enabled: "false"` on both clusters, but `advancetechie` holds
      `role_ja_admin` and `role_ja_platform_devops` → `role:admin` →
      `accounts, update, *`, which is what mints local-account tokens
      (`can-i update accounts jas` → `yes` on both). Login needs
      `argocd login <host> --sso --grpc-web --skip-test-tls`: the proxy in front
      of ArgoCD does not carry HTTP/2, so without `--grpc-web` the CLI dies with
      `failed to write client preface`.
   d. **[done 2026-07-29] Point prod at `jas` and dev at `jas-readonly`.**
      All four secrets at `/apps/just-advance-hosting-services/api` now decode to the
      intended account (`sub=jas:apiKey` in prod, `sub=jas-readonly:apiKey` in
      dev). **The `github_actions` token is absent from every JAS secret path**,
      so any future rotation of it is purely CI's concern.
      Live behaviour, checked against both instances before and after the write:

      | token | read app | prod pod logs | `ja-testing` dev logs | sync |
      |---|---|---|---|---|
      | `jas` (prod) | 200 | 403 | 403 | 200 |
      | `jas-readonly` (dev) | 200 | 403 | 200 | 403 |

      Prod was restarted once (`kubectl rollout restart deploy/api`) because
      `LoadSecrets` runs only at boot (`cmd/server/main.go:61`); the new pod came
      up `1/1` with 0 restarts, `/health` 200, and logs
      `ArgoCD API client initialized` for **both** providers. End-to-end proof:
      `jas app list` returns 539 apps, and `jas app sync --dry-run` on
      `apps-dev-1-jatproj81-echo` succeeds — the same call that could only have
      returned 403 under `github_actions`, which holds no `sync` grant.
      The 38 `invalid or missing JAS access level` warnings on boot are
      pre-existing (identical count in the pre-restart pod) and unrelated.
      Not done, deliberately: `jas` was left without `logs, get`. It would be a
      no-op — `app logs` reads the Kubernetes API, and prod already holds
      cluster-wide `pods/log` via `jas-diagnostics` — so granting it would only
      add dead policy of exactly the kind JA-3043 cleaned up.
   Note the API wires only `aws`/`ovh` (`internal/config/secrets.go`); reaching a
   dev cluster at all is a prerequisite for the logs carve-out. Note also that
   merging (b) rolls the ArgoCD control plane on both `tools-prod-1` clusters,
   because the chart stamps a `checksum/cm` pod annotation; (a) touches only
   AppProject CRs and rolls nothing.
2. **[dropped — accepted risk, Advancetechie 2026-07-27] Dev-scoped Authentik service
   account.** Not worth doing. The prod token was verified to be
   `svc-jas-agent-impersonation`: not a superuser, no group memberships, sees
   only its own token, and can read users/groups but write nothing. Sharing it
   with dev exposes the staff directory and group memberships, which any employee
   can already see from Slack. This supersedes decision 6's "done for hygiene":
   the hygiene is not worth an Authentik admin's time.
   (It was also blocked in practice — the only available Authentik token cannot
   create accounts, and browser SSO admin access is not usable programmatically.)
3. **[hold] Convert the prod `jas-agent` secret to the JSON policy form** — must
   happen *after* the code is deployed, see the ordering warning below.
4. **Rotate the exposed prod secrets — revised, and partly on hold.**
   - **`jas-agent` service key [DONE 2026-07-27, zero downtime].** Rotated to
     `jas-agent-v2`; the exposed value is now rejected by prod. Zero downtime,
     because the API accepts every secret at the keys path simultaneously, so both
     the old and new key are valid throughout and **no pod can ever hold an
     invalid credential**. In-place rotation would not be safe: the API stops
     honouring the old token within its 5-minute poll while running pods keep it
     in their env until restarted, which 401s all four consumers in the gap.
     Steps:
     1. **[done]** Added `jas-agent-v2` (fresh 32-byte token) to prod
        `service-keys`, plus its `service-key-policies` entry at `read` tier.
     2. **[done]** Verified the new key is live on the prod API — 401 on the first
        two attempts, 200 after ~2 min, confirming the poll picked it up. Also
        verified via `kubectl` that the InfisicalSecret operator mirrored both
        keys into the `service-keys-secret` k8s Secret, which must precede any
        repoint or the pods would fail `CreateContainerConfigError`.
     3. **[done]** Repointed the four `values.yaml` (slack-bot, linear-bot, mcp,
        web) in `ja-hosting-services` on aws/`tools-prod-1` to
        `key: jas-agent-v2` in one atomic PR,
        [argocd#9468](https://github.com/justadvancetechnology/argocd/pull/9468). Diff was
        exactly four lines, one per app. All substantive checks passed (both
        ArgoCD diffs, YAML lint, pre-commit); merged with `--admin` past
        `codeowner-approval` per the ArgoCD repo rule. Changing the secretKeyRef
        alters the pod template, so ArgoCD rolled the pods with no separate
        restart step.
     4. **[done]** Verified all four rolled to the new key at `1/1` ready with
        **0 restarts** and **0 auth errors** in logs. Runtime, not just
        "deployment ready":
        - `web` → `200` on `/api/health`, log shows
          `[instrumentation] Config loaded` — it fetches OIDC config with the
          service key at startup, so it could not boot on a bad key.
        - `mcp` → log shows `Starting JAS MCP server with 37 tools`; it fetches
          the OpenAPI spec with the service key, so tool generation proves it.
        - `linear-bot` → `200` on its public `/health`.
        - `slack-bot` → Ready, no auth errors.
     5. **[done]** Deleted the old `jas-agent` secret and its policy entry. The
        exposed token was confirmed still valid (`200`) immediately before
        deletion, then **`401` after ~4 min** once the API poll dropped it, while
        the new key continued returning `200`. The k8s Secret now contains only
        `jas-agent-v2`. That 401 is the proof the leaked credential is dead.
   - **Both ArgoCD tokens [hold — premise changed].** These are the shared
     `github_actions` CI account (§3c). Rotating them would break CI across the
     org, not just JAS. Do the dedicated-account work in item 1 first, which
     removes the CI token from JAS entirely and makes any rotation CI's own call.
   - **Authentik impersonation token [dropped]** — per item 2, the token is
     read-only over users/groups and sharing it with dev is an accepted risk, so
     there is nothing meaningful to rotate away from.
   - GitHub App key rotation stays optional given decision 1.
5. **[open — JA-3076] Scope the Infisical identity dev uses.** Was "consider
   restricting Infisical prod-read access"; §3d turned it from a hypothetical
   into a measured one — the `.env` identity is org role `admin` and reads prod
   directly, so it caps how much everything else in this document buys.
6. **Scope `/api/v1/agent/config` per key** (see §3b). Currently any service key
   reads the OIDC client secret and the bot platform tokens. Recommended as the
   next piece of work.
7. **Check the frontend admin pane's assume-role control** against the behaviour
   change in §3b: platform-tier admins can no longer assume roles they don't
   hold.

---

## 5. Deploy ordering — resolved, and why the original design was wrong

The original design put the policy in the secret's **value**
(`{"key":"…","maxAdminTier":"read"}`). Executing the rollout showed that would
have broken production, because that value is not server-side config — **it is
also the client credential**:

```
Infisical /apps/just-advance-hosting-services/service-keys/jas-agent
  -> InfisicalSecret operator (resyncInterval 60s)
  -> k8s Secret service-keys-secret
  -> secretKeyRef -> JAS_SERVICE_API_KEY env var
  -> Authorization: Bearer <the whole value>     (client-context.ts:56)
```

Four prod consumers read that one secret — **slack-bot, linear-bot, mcp, and the
web frontend**. Putting JSON in the value makes all four send the policy document
as their bearer token. Under the deployed code that still matches by accident
(both sides use the full string); the moment the new parser ships, the API
accepts only the inner `key` and **all four 401 simultaneously**. The frontend is
the worst case: it uses the key at startup in `instrumentation.ts`, so it would
fail to boot rather than merely degrade.

**Fixed by moving policies to a sibling path**,
`/apps/just-advance-hosting-services/service-key-policies/<same-name>`, holding the
same document minus `key`. The client-facing value stays a bare token, so a key
can be capped with **no pod restart and no client change**. Env var
`SERVICE_KEY_POLICIES_PATH`.

### Ordering (no outage, and already pre-staged)

1. **[done] Create the prod sidecar policy first.**
   `/apps/just-advance-hosting-services/service-key-policies/jas-agent` =
   `{"maxAdminTier":"read"}` now exists in prod. It is **inert** until the code
   ships: the deployed API lists only the `service-keys` path, non-recursively,
   so a sibling folder is invisible to it. Verified prod `/health` 200 and a full
   API round-trip after writing it, and confirmed the `service-keys` value is
   still a bare token.
   Creating it *first* is what removes the gap — without it, the new code would
   see a bare token with no policy and silently drop the bots to `none`.
2. **[done 2026-07-29] Then deploy the code.** On rollout the API reads the
   sidecar and the bots are capped at platform (read) tier immediately, with no
   window at `none` and no pod restarts.
   Verified in prod, runtime and not just "deployment ready":
   - The six cap commits plus the AppProject glob fix shipped as `e2ce9ef`;
     ArgoCD Image Updater rolled `api` and `mcp` onto
     `ja-platform-api:main@sha256:39d0338d`, both `1/1` with **0 restarts**,
     and `/health` returns 200.
   - The API logs `Service API keys loaded from secret store key_count=1` at boot
     and `Service API keys refreshed policy_count=1 service_count=1` on every
     5-minute poll — i.e. the sidecar policy for `jas-agent-v2` is being read and
     the cap is in force, exactly the no-gap path §5 was written to guarantee.
   - **0** error/fatal/panic lines in the API across 80 minutes, and **0** 401s
     or 403s in `slack-bot`, `linear-bot`, `web` and `mcp`. `mcp` logs
     `Starting JAS MCP server with 37 tools`, which it can only do by fetching
     the OpenAPI spec with the capped service key — so read-tier auth works
     end to end.
   - Note for the archive: the first push of this code failed CI, not because of
     the code but because the shared build action runs Trivy with
     `severity: CRITICAL,HIGH`, `ignore-unfixed: true` and `exit-code: 1`. A Go
     dependency CVE published after the previous green build (2026-07-24) failed
     the gate; a dependabot bump of 6 modules (`3cb4c8e`) cleared it. The image
     is `FROM scratch`, so the Go binary is the only scannable surface.
3. **Then rotate** (see §4), once dedicated ArgoCD accounts exist.

Capping at `read` was verified not to affect the frontend admin pane: that pane
authenticates with the **user's** OIDC tokens (`Authorization` + `X-ID-Token`,
`lib/http/client.ts:106-113`), not the service key. The service key is used only
for the agent/chat/startup-config flows, which is exactly what decision 5 says to
bound.

**Known limitation:** `jas-agent` is a single key shared by all four consumers,
so one cap applies to all of them. Splitting it into per-consumer keys (each with
its own policy, and `allowedSubjects` where the triggering set is known) is the
natural follow-up — the per-key policy mechanism already supports it; it just
needs four `values.yaml` updates and a rolling restart.

---

## 6. Verification

Automated (done):

- `go test ./...` — 1609 pass; `go vet ./...` and `gofmt -l` clean.
- Coverage includes: a full admin capped at read behaving identically to a native
  platform admin; cap-at-none refusing admin mode; a capped key being refused a
  full-tier assume-role; the zero-value cap leaving interactive admins
  untouched; a cap never granting admin to a non-admin; legacy bare keys capped
  at none; allowlist in/out/empty/absent/mixed-case; malformed policies dropping
  the key; unknown tier capping at none; atomic refresh; and ArgoCD absent /
  partial / half-credentialled at boot.
- Plus the §3b regressions: assume-role membership across capped and uncapped
  callers at each tier; duplicate tokens resolving to the strictest cap over 50
  rebuilds (a map-order-dependent result showed up within 2 iterations before the
  fix); disjoint allowlists intersecting to deny rather than allow-all;
  BOM-prefixed policies; and `Stricter` commutativity.

Manual, still to do (needs the ops steps above):

1. Boot the local stack with the dev-only key and read-only tokens. Confirm dev
   Authentik login works, `list-apps`/`app-status` succeed, `sync` fails 403
   without breaking boot, and prod-namespace logs are refused.
2. **The decisive negative test:** present the *dev* service key to the *prod*
   API with `X-On-Behalf-Of: <an admin>`. Expect `401 invalid service API key`,
   proving the dev key is inert against prod. Auth-rejection probe only, no
   mutation.
3. Bot regression: on behalf of a platform/admin human, confirm the bot gets at
   most platform tier; on behalf of a non-admin, non-admin. Restart with
   `docker compose restart slack-bot linear-bot`.
