# JSON Schemas for Infrastructure Projects

This directory contains JSON Schema files used for validating infrastructure project configurations.

## Schema Architecture

The backend automatically loads schemas in this order:

```
1. Local (checked first):
   schemas/project.schema.json (this directory)
       ↓
   GET /api/v1/infra/schemas/project

2. Remote (fallback):
   Terragrunt Repo (.schemas/project.schema.json)
       ↓
   Backend fetches from GitHub
       ↓
   GET /api/v1/infra/schemas/project
```

This means during development, schemas are automatically loaded from this directory without any configuration.

## Files

### `project.schema.json`

The JSON Schema for Terragrunt project configuration files (`config/project_*.yaml`).

This schema defines:
- **roles**: Cloud provider roles (AWS, GCP, Google Workspace)
- **infisical**: Secrets management configuration
- **artifactory**: Artifact repository configuration

## Source of Truth

In **production**, the authoritative schema lives in the **terragrunt repository** at `.schemas/project.schema.json`. The backend fetches it from GitHub.

In **development**, when GitHub is unavailable, the backend falls back to the local file in this directory.

## Developing the Schema

### Workflow

1. **Edit the schema** in this directory (`schemas/project.schema.json`)

2. **Run the backend** (schema is loaded automatically from this directory):
   ```bash
   make run
   ```

3. **Verify via API**:
   ```bash
   curl http://localhost:8080/api/v1/infra/schemas/project | jq .
   ```

4. **Test validation** by creating/updating a project via the frontend

5. **Push to terragrunt repo** when ready:
   - Copy the schema to the terragrunt repository at `.schemas/project.schema.json`
   - Create a PR and merge
   - Production deployments will use the schema from the repo

### Adding a New Field

Example: Adding a new `monitoring` section to projects.

1. Edit `schemas/project.schema.json`:
   ```json
   {
     "$defs": {
       "Monitoring": {
         "type": "object",
         "title": "Monitoring",
         "properties": {
           "enabled": { "type": "boolean" },
           "provider": {
             "type": "string",
             "enum": ["datadog", "prometheus", "cloudwatch"]
           }
         },
         "required": ["enabled"]
       }
     },
     "properties": {
       "monitoring": { "$ref": "#/$defs/Monitoring" }
     }
   }
   ```

2. Test locally with `LOCAL_SCHEMA_PATH`

3. Update frontend UI to handle the new field (optional, UI is schema-driven)

4. Push schema to terragrunt repo

### Adding a New Schema

To add an entirely new schema (e.g., for a different config type):

1. Create the new schema file in this directory (e.g., `schemas/k8s-app.schema.json`)

2. Update `internal/service/terragrunt_project_service.go` or create a new service

3. Add a new handler endpoint or extend the existing schema handler

4. Update the frontend to fetch the new schema

## Schema Validation

The backend validates project YAML files against the schema:

- **On project fetch**: Validates cached data
- **On config update**: Validates before creating PR
- **On schema refresh**: Re-validates when schema changes

Validation errors are returned as HTTP 400 responses with details.

## Schema Paths

| Location | Path | Purpose |
|----------|------|---------|
| Local | `schemas/project.schema.json` | Development (checked first) |
| Remote | `.schemas/project.schema.json` | Production (in terragrunt repo) |

No environment variables needed - the backend automatically checks local first, then remote.

## UI Extension Properties

The schema supports custom extension properties for controlling how sections are displayed in the frontend:

| Extension | Type | Description |
|-----------|------|-------------|
| `x-ui-title` | string | Human-readable title for the section (e.g., "Infisical Secrets Management") |
| `x-ui-color` | string | Color theme for the section (e.g., "cyan", "green", "orange", "purple", "blue") |

### Example

```json
{
  "properties": {
    "infisical": {
      "$ref": "#/$defs/Infisical",
      "x-ui-title": "Infisical Secrets Management",
      "x-ui-color": "green"
    }
  }
}
```

These extensions are optional. If not provided:
- **Title**: Falls back to the schema `title` property, then the formatted section name
- **Color**: Falls back to a deterministic color from the palette based on section order

## Best Practices

1. **Keep schemas backward compatible** when possible
2. **Add descriptions** to new fields for documentation
3. **Use `required` carefully** - new required fields break existing configs
4. **Test with real data** before pushing to production
5. **Version the schema** if breaking changes are necessary (future feature)
6. **Use UI extensions** for custom display titles and colors in new sections
