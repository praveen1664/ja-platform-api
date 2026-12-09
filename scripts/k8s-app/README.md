# K8s App Configuration Scripts

Test scripts for the K8s App Configuration API endpoints.

## Overview

The K8s App Configuration API manages Kubernetes application configurations stored in the `justadvancetechnology/argocd` repository.

**Repository**: `justadvancetechnology/argocd` (hardcoded for security)
**Directory Path Pattern**: `aws/clusters/{cluster}/{namespace}/{appName}/`

## Script

### `main.go`

Unified command-line tool for managing Kubernetes application configurations.

## Commands

### Get Configuration

Retrieves and displays all files in the Kubernetes application directory.

```bash
go run main.go get
```

**Output Example:**

```
🔍 Getting k8s app configuration...
Cluster: apps-dev-1
Namespace: ja-testing
App Name: echo

GET http://localhost:8080/api/v1/k8s/apps?cluster=apps-dev-1&namespace=ja-testing&app=echo

Response Status: 200 OK

📦 Configuration Details:
   Provider: aws
   Cluster: apps-dev-1
   Group: ja
   Project: testing
   Namespace: ja-testing
   App Name: echo
   Directory Path: aws/clusters/apps-dev-1/ja-testing/echo
   File Count: 2

📄 File 1: values.yaml
─────────────────────────────────────────────────────────────
# Echo service configuration
replicaCount: 2

image:
  repository: hashicorp/http-echo
  tag: "0.2.3"
  pullPolicy: IfNotPresent

service:
  type: ClusterIP
  port: 5678
─────────────────────────────────────────────────────────────

📄 File 2: config.yaml
─────────────────────────────────────────────────────────────
# Additional configuration
enabled: true
─────────────────────────────────────────────────────────────

✅ Success! Configuration retrieved.
```

**Features:**

- ✅ Lists all files in the application directory
- ✅ Displays each file with its relative path
- ✅ Shows repository and directory path metadata
- ✅ Clean, readable output with separators
- ✅ Preserves original file structure

### Update Configuration

Updates Kubernetes application configuration files by creating a branch and pull request.
This example updates **two test files** to demonstrate the multi-file update capability.

**Automatic PR Labeling:**
All PRs are automatically tagged with metadata labels for easy filtering:

- `created_by:ja-platform-api` - Source identifier (all PRs from this API)
- `provider:{provider}` - Cloud provider (e.g., `provider:aws`)
- `cluster:{cluster}` - Cluster name (e.g., `cluster:apps-dev-1`)
- `group:{group}` - Business group (e.g., `group:ja`)
- `project:{project}` - Project name (e.g., `project:testing`)
- `app:{appName}` - Application name (e.g., `app:echo`)

These labels are added in addition to any user-provided labels.

```bash
go run main.go update
```

**With Flags:**

```bash
go run main.go update -branch my-custom-branch -auto-merge
```

**What it does:**

- Creates 2 test files: `values.test1.yaml` and `values.test2.yaml`
- Each file gets its own commit
- All commits are grouped in a single PR
- Automatically adds metadata labels: `created_by:ja-platform-api`, `provider:aws`, `cluster:apps-dev-1`, `group:ja`, `project:testing`, `app:echo`
- Adds any additional user-provided labels

**Output Example:**

```
📝 Updating k8s app configuration...
Cluster: apps-dev-1
Namespace: ja-testing
App Name: echo
Branch: test-update
Auto-merge: false

PUT http://localhost:8080/api/v1/k8s/apps?cluster=apps-dev-1&namespace=ja-testing&app=echo

Request Body:
{
  "cluster": "apps-dev-1",
  "namespace": "ja-testing",
  "app_name": "echo",
  "files": [
    {
      "file_path": "values.test1.yaml",
      "content": "# Test file 1 - Echo service configuration\nreplicaCount: 2\n..."
    },
    {
      "file_path": "values.test2.yaml",
      "content": "# Test file 2 - Additional configuration\nenvironment: development\n..."
    }
  ],
  "branch_name": "test-update",
  "title": "Update apps-dev-1/ja-testing/echo configuration (multi-file test)",
  "description": "Automated test update with multiple files",
  "auto_merge": false,
  "labels": ["automated", "test", "multi-file"]
}
  "values_yaml": "...",
  "branch_name": "test-update",
  "title": "Update apps-dev-1/ja-testing/echo configuration",
  "description": "Automated test update of application configuration",
  "auto_merge": false,
  "labels": ["automated", "test"]
}

Response Status: 200 OK
Response Body:
{
  "pr_number": 123,
  "pr_url": "https://github.com/justadvancetechnology/argocd/pull/123",
  "branch_name": "platform/ja-testing/echo/xyz12",
  "base_branch": "main",
  "files_updated": [
    "aws/clusters/apps-dev-1/ja-testing/echo/values.test1.yaml",
    "aws/clusters/apps-dev-1/ja-testing/echo/values.test2.yaml"
  ]
}

✅ Success! Configuration update PR created.
```

### Help

Shows usage information.

```bash
go run main.go help
```

## Environment Variables

Configure the script behavior using environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `API_URL` | `http://localhost:8080` | API base URL |
| `CLUSTER` | `apps-dev-1` | Kubernetes cluster name |
| `NAMESPACE` | `ja-testing` | Kubernetes namespace |
| `APP_NAME` | `echo` | Application name |

## Usage Examples

### Basic Usage

```bash
# Get configuration for default app (echo in ja-testing)
go run main.go get

# Update configuration for default app
go run main.go update
```

### Custom Environment

```bash
# Get configuration for a different app
CLUSTER=apps-prod-1 NAMESPACE=production APP_NAME=api go run main.go get

# Update with custom settings
CLUSTER=apps-prod-1 APP_NAME=api go run main.go update -branch prod-update
```

### Different Environments

```bash
# Development environment
API_URL=http://localhost:8080 go run main.go get

# Staging environment
API_URL=https://staging.example.com CLUSTER=apps-staging-1 go run main.go get

# Production environment
API_URL=https://api.example.com CLUSTER=apps-prod-1 go run main.go get
```

### Update with Flags

```bash
# Custom branch name
go run main.go update -branch feature-xyz

# Enable auto-merge
go run main.go update -auto-merge

# Both
go run main.go update -branch hotfix-123 -auto-merge
```

## API Endpoints

The script uses these query string-based endpoints:

**GET Configuration:**

```
GET /api/v1/k8s/apps?cluster={cluster}&namespace={namespace}&app={appName}
```

**PUT Configuration:**

```
PUT /api/v1/k8s/apps?cluster={cluster}&namespace={namespace}&app={appName}
```

## Requirements

- Go 1.22+ (for enhanced HTTP routing features)
- Access to the API (running locally or remotely)
- Valid GitHub App credentials configured in the API

## Notes

- The repository `justadvancetechnology/argocd` is hardcoded in the API for security
- Branch names are auto-generated in the format `platform/{namespace}/{app}/{random-id}`
- The `branch_name` field in the request is ignored (auto-generated for consistency)
- Auto-merge is best-effort and may fail if not supported by the repository
- Labels are also best-effort and warnings will be returned if they fail
- The get command displays all files with proper formatting for better readability
- Each file in the update creates its own commit, but all are grouped in a single PR
