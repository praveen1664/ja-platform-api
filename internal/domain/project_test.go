package domain

import (
	"encoding/json"
	"testing"
)

func TestProject_MarshalJSON(t *testing.T) {
	project := Project{
		ID:       "ja",
		Name:     "Ja",
		Group:    "ja",
		FilePath: "config/project_ja.yaml",
		Data: map[string]interface{}{
			"roles": map[string]interface{}{
				"admin": map[string]interface{}{
					"aws": map[string]interface{}{
						"organization_units": []interface{}{
							map[string]interface{}{
								"name":           "prod-ou",
								"permission_set": "AdministratorAccess",
							},
						},
					},
				},
			},
			"infisical": map[string]interface{}{
				"name": "My Project",
				"slug": "my-project",
			},
		},
	}

	// Marshal to JSON
	jsonData, err := json.Marshal(project)
	if err != nil {
		t.Fatalf("Failed to marshal: %v", err)
	}

	// Unmarshal back to verify structure
	var result map[string]interface{}
	if err := json.Unmarshal(jsonData, &result); err != nil {
		t.Fatalf("Failed to unmarshal: %v", err)
	}

	// Verify metadata fields are at top level
	if result["id"] != "ja" {
		t.Errorf("id = %v, want 'ja'", result["id"])
	}
	if result["name"] != "Ja" {
		t.Errorf("name = %v, want 'Ja'", result["name"])
	}
	if result["group"] != "ja" {
		t.Errorf("group = %v, want 'ja'", result["group"])
	}
	if result["file_path"] != "config/project_ja.yaml" {
		t.Errorf("file_path = %v, want 'config/project_ja.yaml'", result["file_path"])
	}

	// Verify roles is at top level (not nested in data)
	if result["roles"] == nil {
		t.Error("roles should be at top level, but is missing")
	}

	roles, ok := result["roles"].(map[string]interface{})
	if !ok {
		t.Fatal("roles is not a map")
	}

	// Verify roles content
	admin, ok := roles["admin"].(map[string]interface{})
	if !ok {
		t.Fatal("admin role not found")
	}

	aws, ok := admin["aws"].(map[string]interface{})
	if !ok {
		t.Fatal("aws config not found in admin role")
	}

	if aws["organization_units"] == nil {
		t.Error("organization_units should be present")
	}

	// Verify infisical is at top level
	if result["infisical"] == nil {
		t.Error("infisical should be at top level, but is missing")
	}

	infisical, ok := result["infisical"].(map[string]interface{})
	if !ok {
		t.Fatal("infisical is not a map")
	}

	if infisical["name"] != "My Project" {
		t.Errorf("infisical.name = %v, want 'My Project'", infisical["name"])
	}

	// Verify "data" field is NOT present in JSON output
	if result["data"] != nil {
		t.Error("'data' field should not be in JSON output (fields should be flattened)")
	}
}

func TestProject_InfisicalSlug(t *testing.T) {
	tests := []struct {
		name    string
		project *Project
		want    string
	}{
		{
			name:    "nil project",
			project: nil,
			want:    "",
		},
		{
			name:    "nil Data map",
			project: &Project{ID: "foo"},
			want:    "",
		},
		{
			name: "missing infisical key",
			project: &Project{
				Data: map[string]interface{}{
					"roles": map[string]interface{}{},
				},
			},
			want: "",
		},
		{
			name: "infisical not a map",
			project: &Project{
				Data: map[string]interface{}{
					"infisical": "not-a-map",
				},
			},
			want: "",
		},
		{
			name: "slug missing under infisical",
			project: &Project{
				Data: map[string]interface{}{
					"infisical": map[string]interface{}{
						"name": "Advancetechie1",
					},
				},
			},
			want: "",
		},
		{
			name: "slug not a string",
			project: &Project{
				Data: map[string]interface{}{
					"infisical": map[string]interface{}{
						"slug": 42,
					},
				},
			},
			want: "",
		},
		{
			name: "slug present and matches ID",
			project: &Project{
				ID: "ja_bros",
				Data: map[string]interface{}{
					"infisical": map[string]interface{}{
						"slug": "ja-bros",
					},
				},
			},
			want: "ja-bros",
		},
		{
			name: "slug diverges from filename-derived ID",
			project: &Project{
				ID: "advancetechie1",
				Data: map[string]interface{}{
					"infisical": map[string]interface{}{
						"slug": "advancetechie1-1",
					},
				},
			},
			want: "advancetechie1-1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.project.InfisicalSlug()
			if got != tt.want {
				t.Errorf("InfisicalSlug() = %q, want %q", got, tt.want)
			}
		})
	}
}
