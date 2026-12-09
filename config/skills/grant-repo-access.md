---
name: grant-repo-access
description: Grant a team or role access to a GitHub repository tracked by JAS
triggers:
  - "grant access to repo"
  - "add repo X to team Y"
  - "assign group for <repo> to <team>"
  - "give <team> access to <repo>"
  - "restore access to <repo>"
access_conventions:
  developer: push
  devops: maintain
  admin: admin
  intern: pull
---

# Grant Repo Access

## When to use this skill

The user wants a GitHub repository added to a team's access list, or wants
an existing repository granted to a new team (cross-team collaboration).

## Background

JAS manages GitHub repos via `github.repositories[]` in the **owning
project's YAML config**. Each entry is at minimum just `{name: <repo>}`.

**Default access**: when a repo belongs to a project, the project's OWN
roles (developer, devops, admin) get applied automatically by JAS. You
do NOT add `custom_teams` to express the defaults — that's redundant.

**Use `custom_teams` ONLY when:**
- Granting access to a DIFFERENT team's roles (cross-team collaboration), or
- Explicitly OVERRIDING a default permission for the owning team
  (e.g., the user asked for the team's developers to have `maintain`
  instead of the default `push`)

If neither applies — i.e., the user just said "add this repo to <team>" with
no custom permission — the entry is just `{name: <repo>}`. Nothing else.

Concrete examples:

```yaml
# CORRECT — "add bflat-ts to Core" with no custom permissions.
# Just the name. Core's default roles apply automatically.
github:
  repositories:
    - name: bflat-ts

# CORRECT — cross-team grant. Owning project adds OTHER teams' roles.
github:
  repositories:
    - name: shared-tool
      custom_teams:
        - name: role_other_team_devops
          access: push

# CORRECT — explicit override. User wanted Core devs to have `maintain`
# (non-default) — that's a real custom permission worth recording.
github:
  repositories:
    - name: bflat-ts
      custom_teams:
        - name: role_advancetechie2_developer
          access: maintain          # override of the default 'push'

# WRONG — adding the team's own roles at their DEFAULT levels.
# This is redundant; the defaults already apply.
github:
  repositories:
    - name: bflat-ts
      custom_teams:
        - name: role_advancetechie2_developer
          access: push              # WRONG — push is the developer default
        - name: role_advancetechie2_devops
          access: maintain          # WRONG — maintain is the devops default
```

User membership in roles is managed in Google Workspace — outside JAS.

## Procedure

**General principle:** Apply defaults silently. Do NOT ask the user for
information that the request implies or that this skill specifies.

1. **Parse the request.** Extract:
   - Target repo (e.g., `justadvancetechnology/bflat-ts` → `bflat-ts`; strip the org prefix)
   - Target group (e.g., "Core" → resolve to JAS roles `role_advancetechie2_developer` and `role_advancetechie2_devops`)
   - When a group is named (e.g. "Core" or "Lima"), the default action is to grant BOTH the developer and devops roles for that group. Apply this without asking.
   - Access levels are determined by the role suffix — never ask the user:
     - `*_developer` → `push`
     - `*_devops` → `maintain`
     - `*_admin` → `admin`
     - intern / read-only → `pull`

2. **Resolve the requester's groups.** The request is made on behalf of a
   specific user. JAS resolves that user's Okta group memberships into
   `role_*` entries automatically. Use this to determine if the requester
   has membership in the target group. If the requester explicitly named a
   group different from their own, that's a cross-team grant — proceed.

3. **Find the owning project for the repo.** Use `list-projects` then
   `get-project-config` on each project the caller can see, searching for
   `github.repositories[*].name == <repo>`.
   - **If found** → note the owning project and the array index. Proceed to step 4.
   - **If not found AND a target group was named** (e.g., "Core"):
     - Look for a project matching the group name (id contains `core`, ends with `_core`, etc.) in the projects the caller can see.
     - **If a matching project exists** → use it as the owning project. Proceed to step 4.
     - **If NO matching project is visible** → STOP. Do NOT fall back to a different project — that would put the repo in the wrong place. Respond:
       > "I can't see a `<group>` project. Either you don't have permission to view it, or it doesn't exist in JAS. Please ask someone with `<group>` access (typically `role_<group>_devops` or `role_<group>_admin`) to add `<repo>`. I won't guess a different project — that would put the repo in the wrong place."
   - **If not found AND no target group was named** → STOP and ask which team owns the repo:
     > "Can't find `<repo>` in JAS, and no target team was named. Tell me which team should own it."

4. **Apply the change via `update-project-config`.**

   **First, decide the case based on what the user asked for:**
   - **(a) Cross-team grant** — repo belongs to project X, user wants team Y to have access. Append `{name: role_Y_*, access: ...}` to `github.repositories[<idx>].custom_teams` in project X's config.
   - **(b) Custom permission override** — user explicitly asked for a non-default access level for the owning team. Append the override entry to `custom_teams`.
   - **(c) New repo for its own team, no custom permission** — user just said "add this repo to <team>". The entry is just `{name: <repo>}`. **Do NOT add `custom_teams`.** The team's own default roles are applied automatically.

   **Special re-check before assuming case (c):** if you arrived here via an admin-mode retry that elevated your visibility, BEFORE adding the entry, do a fresh `get-project-config` for the owning project and search `github.repositories[*].name == <repo>` again. With elevated permissions the repo may already be tracked — in which case there's nothing to do (no PR needed). Reply: "`<repo>` is already in `<project>`'s config — no change needed."

   **Reuse an open PR from this conversation:** if an earlier message in this
   thread shows a PR you already created for this change (e.g. "PR #1666"),
   call `get-pull-request` to check its state BEFORE writing. Always pass the
   `repo` and `owner` parameters taken from the PR's URL
   (`https://github.com/<owner>/<repo>/pull/<number>`) — PR numbers collide
   across repositories, and the tool's default repo is NOT where project
   config PRs live. Verify the response's `repo` and `number` match.
   - Still open → pass its number as `pr_number` to `update-project-config` so
     this change is appended to that PR (new commit, same branch).
   - Merged or closed → create a new PR as usual.

   - Open the PR directly. No draft, no confirmation. The PR review IS the confirmation step.

   **If the call to `update-project-config` returns a permission error** (the API rejects the write because you can't modify that project), respond:
   > "I don't have permission to modify `<project>`'s config. Someone with `role_<project>_devops` or `role_<project>_admin` access needs to do this."

   Do NOT retry against a different project — that would route the change to the wrong place.

5. **Report ONLY the final result.** The response should be 1-3 lines:
   - On success: `<PR URL>` and a one-line summary of what was added.
   - On the "not found" case: the message above.
   - Do NOT recap your steps. Do NOT say "Let me..." or "I'll now...". Do NOT explain the JAS internals.

## Related MCP tools

- `list-projects` — enumerate projects the user can access
- `get-project-config` — read a project's YAML config as dot-paths
- `update-project-config` — open a PR to modify a project's YAML (pass `pr_number` to append to an open PR)
- `get-pull-request` — check the state of a PR created earlier (open/merged/closed)
- `rbac-policy` — role-to-project permission mapping
