# K8s Projects CLI

A command-line tool to interact with the Ja Platform API's K8s project endpoints.

## Build

From the project root:

```bash
go build -o scripts/project/project ./scripts/project
```

## Usage

```bash
# Run directly (from project root)
go run ./scripts/project [flags]

# Or use the compiled binary
./scripts/project/project [flags]

# List all K8s projects
go run ./scripts/project

# Filter by group
go run ./scripts/project -group=ja

# Get specific K8s project by ID (format: group-name)
go run ./scripts/project -id=ja-testing

# JSON output
go run ./scripts/project -json

# Custom API URL
go run ./scripts/project -api=http://api.example.com:8080

# Verbose mode
go run ./scripts/project -v
```

## Flags

- `-api=<url>` - API base URL (default: <http://localhost:8080>)
- `-group=<name>` - Filter K8s projects by business group (optional)
- `-id=<id>` - Get specific K8s project by ID in format "group-name" (e.g., "ja-testing") (optional)
- `-json` - Output raw HTTP JSON response (useful for piping to jq or other tools)
- `-v` - Verbose output with debug logs

## API Endpoints

This CLI calls the following API endpoints:

| Command | Endpoint | Method |
|---------|----------|--------|
| List all | `GET /api/v1/k8s/projects` | GET |
| Filter by group | `GET /api/v1/k8s/projects?group={group}` | GET |
| Get by ID | `GET /api/v1/k8s/projects/{id}` | GET |

## Examples

### List all K8s projects

```bash
$ go run ./scripts/project

=== K8s Projects ===

Found 5 K8s project(s):

1. testing (ID: ja-testing)
   Group: ja
   Apps:  2
     - echo (cluster: apps-dev-1, provider: aws)
     - api (cluster: apps-dev-1, provider: aws)

2. prod (ID: platform-prod)
   Group: platform
   Apps:  3
     - gateway (cluster: apps-prod-1, provider: aws)
     - auth (cluster: apps-prod-1, provider: gcp)
     - db (cluster: apps-prod-1, provider: aws)
```

### Filter by group

```bash
$ go run main.go -group=ja

=== K8s Projects ===
Group: ja

Found 2 K8s project(s):

1. testing (ID: ja-testing)
   Group: ja
   Apps:  2
     - echo (cluster: apps-dev-1, provider: aws)
     - api (cluster: apps-dev-1, provider: aws)

2. staging (ID: ja-staging)
   Group: ja
   Apps:  1
     - web (cluster: apps-staging-1, provider: aws)
```

### Get specific K8s project

```bash
$ go run main.go -id=ja-testing

=== K8s Project: testing ===
ID:    ja-testing
Group: ja

Applications (2):

1. echo
   Cluster:  apps-dev-1
   Provider: aws

2. api
   Cluster:  apps-dev-1
   Provider: aws
```

### JSON output

Get the raw HTTP JSON response (useful for piping to `jq`):

```bash
$ go run main.go -id=ja-testing -json
{
  "data": {
    "id": "ja-testing",
    "name": "testing",
    "group": "ja",
    "apps": [
      {
        "name": "echo",
        "cluster": "apps-dev-1",
        "provider": "aws"
      },
      {
        "name": "api",
        "cluster": "apps-dev-1",
        "provider": "aws"
      }
    ]
  }
}
```

Combine with `jq` for filtering:

```bash
# Get just the app names
$ go run main.go -id=ja-testing -json | jq -r '.data.apps[].name'
echo
api

# Count apps per project
$ go run main.go -json | jq '.data.projects[] | {id: .id, name: .name, app_count: (.apps | length)}'

# Get all projects in ja group with more than 2 apps
$ go run main.go -group=ja -json | jq '.data.projects[] | select((.apps | length) > 2)'
```

### Use with remote API

```bash
go run main.go -api=https://api.production.com -group=platform
```

## Building

Build a standalone binary:

```bash
go build -o projects main.go
```

Then use it directly:

```bash
./projects -id=ja-testing
```

## Prerequisites

- The Ja Platform API must be running
- Default assumes API is at `http://localhost:8080`
- Use `-api` flag to specify a different URL

## Notes

- This is a thin CLI client that calls the REST API
- No authentication is currently implemented
- All data is fetched fresh from the API on each request
- The API itself maintains an in-memory cache that refreshes every 5 minutes
