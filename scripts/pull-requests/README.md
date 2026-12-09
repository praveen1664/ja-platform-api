# Pull Requests Script

A command-line tool to query and monitor pull requests created by the Ja Platform API.

## Features

- List all PRs created by the API with rich filtering
- Get detailed status of a specific PR
- Filter by labels (group, project, app, provider, cluster)
- Filter by state (open, closed, all)
- Query specific repositories (GitOps or Infrastructure)
- Beautiful formatted output or JSON for scripting

## Build

From the project root:

```bash
go build -o scripts/pull-requests/pr ./scripts/pull-requests
```

## Usage

```bash
# Run directly (from project root)
go run ./scripts/pull-requests [flags]

# Or use the compiled binary
./scripts/pull-requests/pr [flags]
```

## Usage

### List All Open Pull Requests

```bash
go run ./scripts/pull-requests
```

**Output:**

```
📋 Found 3 Pull Request(s):

─────────────────────────────────────────────────────────────────
PR #123: Update echo app configuration
  URL: https://github.com/justadvancetechnology/argocd/pull/123
  State: open
  Branch: update-echo-config → main
  Author: ja-platform-api[bot]
  Created: 2024-12-24 10:30:00
  Updated: 2024-12-24 10:35:00
  Checks: ✅ success
  Mergeable: ✅ Yes
  Auto-merge: 🤖 Enabled
  Labels: created_by:ja-platform-api, provider:aws, cluster:apps-dev-1, group:ja, project:testing, app:echo

─────────────────────────────────────────────────────────────────
```

### Filter by Labels

Filter PRs using the `--label` flag (can be specified multiple times):

```bash
# PRs for a specific group
go run ./scripts/pull-requests --label group:ja

# PRs for a specific project
go run ./scripts/pull-requests --label group:ja --label project:testing

# PRs for a specific app
go run ./scripts/pull-requests --label group:ja --label project:testing --label app:echo

# PRs for a specific cluster
go run ./scripts/pull-requests --label cluster:apps-dev-1

# PRs for a specific provider
go run ./scripts/pull-requests --label provider:aws

# Combine multiple labels (AND logic - all must match)
go run ./scripts/pull-requests --label group:ja --label cluster:apps-dev-1 --label provider:aws

# Any custom label
go run ./scripts/pull-requests --label my-label:my-value
```

**Note**: The `created_by:ja-platform-api` label is automatically included in all queries.

### Filter by State

```bash
# Open PRs (default)
go run ./scripts/pull-requests --state open

# Closed PRs
go run ./scripts/pull-requests --state closed

# All PRs (open + closed)
go run ./scripts/pull-requests --state all
```

### Query Specific Repository

```bash
# Query GitOps repo (default)
go run ./scripts/pull-requests

# Query Infrastructure repo
go run ./scripts/pull-requests --owner justadvancetechnology --repo infra

# Query custom repo
go run ./scripts/pull-requests --owner myorg --repo myrepo
```

### Get Specific Pull Request

```bash
# Get PR by number (from default GitOps repo)
go run ./scripts/pull-requests --number 123

# Get PR from specific repo
go run ./scripts/pull-requests --number 456 --owner justadvancetechnology --repo infra
```

**Output:**

```
📋 Pull Request Details:

═══════════════════════════════════════════════════════════════════
PR #123: Update echo app configuration
═══════════════════════════════════════════════════════════════════

🔗 URL: https://github.com/justadvancetechnology/argocd/pull/123

📊 Status:
   State: open
   Checks: ✅ success
   Mergeable: ✅ Yes
   Auto-merge: 🤖 Enabled

🌿 Branches:
   Head: update-echo-config
   Base: main

👤 Author: ja-platform-api[bot]

🕐 Timeline:
   Created: 2024-12-24 10:30:00
   Updated: 2024-12-24 10:35:00

🏷️  Labels:
   • created_by:ja-platform-api
   • provider:aws
   • cluster:apps-dev-1
   • group:ja
   • project:testing
   • app:echo

═══════════════════════════════════════════════════════════════════
```

### JSON Output

Perfect for scripting and automation:

```bash
go run ./scripts/pull-requests --json
```

```json
[
  {
    "owner": "justadvancetechnology",
    "repo": "argocd",
    "number": 123,
    "title": "Update echo app configuration",
    "author": "ja-platform-api[bot]",
    "url": "https://github.com/justadvancetechnology/argocd/pull/123",
    "state": "open",
    "draft": false,
    "mergeable_state": "clean",
    "branch": "update-echo-config",
    "labels": [
      "created_by:ja-platform-api",
      "provider:aws",
      "cluster:apps-dev-1",
      "group:ja",
      "project:testing",
      "app:echo"
    ],
    "reviewers": [],
    "overall_check_status": "success",
    "checks": [
      {
        "name": "ci/test",
        "status": "completed",
        "conclusion": "success"
      }
    ],
    "needs_assistance": false,
    "updated_at": "2024-12-24T10:35:00Z",
    "required_checks_state": "passing"
  }
]
```

## Command-Line Flags

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--api` | string | `http://localhost:8080` | API base URL |
| `--owner` | string | _(GitOps repo)_ | Repository owner (optional) |
| `--repo` | string | _(GitOps repo)_ | Repository name (optional) |
| `--state` | string | `open` | Filter by state: `open`, `closed`, `all` |
| `--label` | string | - | Filter by label in `key:value` format (can be repeated) |
| `--number` | int | - | Get specific PR by number |
| `--json` | bool | `false` | Output as JSON |
| `--v` | bool | `false` | Verbose output (debug mode) |

### Label Filtering

The `--label` flag accepts labels in `key:value` format and can be specified multiple times:

- **Automatic**: `created_by:ja-platform-api` is always included
- **Common labels**: `group:X`, `project:Y`, `app:Z`, `provider:P`, `cluster:C`
- **Custom labels**: Any label you've added to your PRs
- **Logic**: All specified labels must match (AND logic)

## Examples

### Common Use Cases

```bash
# 1. Monitor all open PRs
go run ./scripts/pull-requests

# 2. Check PRs for a specific project
go run ./scripts/pull-requests --label group:ja --label project:testing

# 3. Find all PRs on a specific cluster
go run ./scripts/pull-requests --label cluster:apps-prod-1

# 4. Check closed PRs for an app
go run ./scripts/pull-requests --label app:echo --state closed

# 5. Get PR details for troubleshooting
go run ./scripts/pull-requests --number 123

# 6. Query infrastructure repo
go run ./scripts/pull-requests --owner justadvancetechnology --repo infra

# 7. Export all PRs as JSON for processing
go run ./scripts/pull-requests --state all --json > prs.json

# 8. Verbose debugging
go run ./scripts/pull-requests --v --label group:ja
```

### Scripting Examples

**Count open PRs per cluster:**

```bash
for cluster in apps-dev-1 apps-prod-1; do
  count=$(go run ./scripts/pull-requests --label cluster:$cluster --json | jq 'length')
  echo "Cluster $cluster: $count PRs"
done
```

**Find PRs pending merge:**

```bash
go run ./scripts/pull-requests --json | jq '.[] | select(.overall_check_status == "success" and .mergeable_state == "clean")'
```

**Monitor failed checks:**

```bash
go run ./scripts/pull-requests --json | jq '.[] | select(.overall_check_status == "failure") | {number, title, url}'
```

**Group PRs by label:**

```bash
# Get all PRs and extract unique groups
go run ./scripts/pull-requests --json | jq -r '.[].labels[] | select(startswith("group:")) | split(":")[1]' | sort -u
```

## Status Symbols

The script uses emojis to make status information more readable:

| Symbol | Meaning |
|--------|---------|
| ✅ | Success / Yes |
| ❌ | Failure / No |
| 🔄 | Pending / In Progress |
| ❓ | Unknown |
| 🤖 | Auto-merge enabled |

## API Endpoints Used

- `GET /api/v1/pull-requests` - List pull requests with filters
- `GET /api/v1/pull-requests/{number}` - Get specific pull request

## Notes

- **All PRs returned** are created by the Ja Platform API (have the `created_by:ja-platform-api` label, which is automatically included in all queries)
- If `--owner` and `--repo` are not specified, the script queries the default GitOps repository configured in the API
- Label filters use AND logic (all specified labels must be present)
- Labels must be in `key:value` format (e.g., `--label group:ja`)
- The API uses efficient server-side filtering via GitHub's Issues API for better performance

## Troubleshooting

**No PRs found:**

- Check if the API is running: `curl http://localhost:8080/health`
- Verify your filter criteria aren't too restrictive
- Use `--v` flag for verbose output to see the actual API request

**Connection refused:**

- Ensure the API is running on the specified port
- Use `--api` flag to specify the correct API URL

**Permission errors:**

- The API must have access to the repository you're querying
- Check the API's `ALLOWED_REPOS` configuration

## Related

- [K8s App Script](../k8s-app/README.md) - Manage Kubernetes applications
- [Project Script](../project/README.md) - List and explore projects
