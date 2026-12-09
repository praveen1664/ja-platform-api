package domain

import "encoding/json"

// Project represents an infrastructure project defined in the Terragrunt repository.
// Projects are defined in config/project_*.yaml files and contain role definitions and configurations.
//
// This uses a pure dynamic architecture where all schema-driven data is stored as maps.
// This allows the schema to change dynamically without requiring code changes or redeployment.
type Project struct {
	// Metadata fields (not in schema, extracted from filename/path)
	ID       string `json:"id"`        // Project ID extracted from filename (e.g., "ja" from "project_ja.yaml")
	Name     string `json:"name"`      // Display name (e.g., "Ja")
	Group    string `json:"group"`     // Group for categorization (e.g., "ja")
	FilePath string `json:"file_path"` // Path to YAML file in repository (e.g., "config/project_ja.yaml")

	// Schema-driven data (dynamic - adapts to any schema)
	// This map contains all fields defined in the JSON schema (roles, infisical, artifactory, etc.)
	// The structure is validated against the schema at runtime
	// Note: The json tag is "-" because we handle serialization with MarshalJSON
	Data map[string]interface{} `json:"-" yaml:",inline"`
}

// MarshalJSON implements custom JSON marshaling that flattens the Data field
// This maintains API compatibility by putting schema fields at the top level.
func (p Project) MarshalJSON() ([]byte, error) {
	// Create a map with metadata fields
	result := map[string]interface{}{
		"id":        p.ID,
		"name":      p.Name,
		"group":     p.Group,
		"file_path": p.FilePath,
	}

	// Merge in all dynamic data fields at the top level
	for key, value := range p.Data {
		result[key] = value
	}

	return json.Marshal(result)
}

// InfisicalSlug returns the Infisical workspace slug declared under the
// project's `infisical.slug` YAML key, or "" if absent. The slug may differ
// from p.ID (which is derived from the YAML filename) when an Infisical
// workspace was created with a suffix such as `advancetechie1-1` or when the filename
// itself contains a hyphen. Used as an alias during secret-side auth lookup
// so that callers referencing a project by its Infisical slug still resolve
// to the correct RBAC policy entry.
func (p *Project) InfisicalSlug() string {
	if p == nil || p.Data == nil {
		return ""
	}
	infi, ok := p.Data["infisical"].(map[string]interface{})
	if !ok {
		return ""
	}
	slug, _ := infi["slug"].(string)
	return slug
}

// UnmarshalJSON implements custom JSON unmarshaling.
func (p *Project) UnmarshalJSON(data []byte) error {
	// First unmarshal into a generic map
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	// Extract metadata fields
	if id, ok := raw["id"].(string); ok {
		p.ID = id
		delete(raw, "id")
	}
	if name, ok := raw["name"].(string); ok {
		p.Name = name
		delete(raw, "name")
	}
	if group, ok := raw["group"].(string); ok {
		p.Group = group
		delete(raw, "group")
	}
	if filePath, ok := raw["file_path"].(string); ok {
		p.FilePath = filePath
		delete(raw, "file_path")
	}

	// Everything else goes into Data
	p.Data = raw

	return nil
}
