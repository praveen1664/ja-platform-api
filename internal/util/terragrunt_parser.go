package util

import (
	"fmt"
	"strings"
)

// ProjectInfo contains extracted information from a project filename.
type ProjectInfo struct {
	ID       string // Project ID (e.g., "ja" from "project_ja.yaml")
	Group    string // Group prefix (e.g., "ja")
	Name     string // Display name (e.g., "Ja" or "Ja Platform")
	FilePath string // Full file path (e.g., "config/project_ja.yaml")
}

// ExtractProjectInfo extracts project information from a filename.
// Examples:
//   - "project_ja.yaml" -> ID: "ja", Group: "ja", Name: "Ja"
//   - "project_ja_platform.yaml" -> ID: "ja_platform", Group: "ja", Name: "Ja Platform"
//   - "config/project_test_project.yaml" -> ID: "test_project", Group: "test", Name: "Test Project"
func ExtractProjectInfo(filePath string) (*ProjectInfo, error) {
	// Extract filename from path
	parts := strings.Split(filePath, "/")
	filename := parts[len(parts)-1]

	// Check if it matches the project file pattern
	if !strings.HasPrefix(filename, "project_") || !strings.HasSuffix(filename, ".yaml") {
		return nil, fmt.Errorf("invalid project filename format: %s (expected project_*.yaml)", filename)
	}

	// Remove "project_" prefix and ".yaml" suffix
	nameWithUnderscores := strings.TrimPrefix(filename, "project_")
	nameWithUnderscores = strings.TrimSuffix(nameWithUnderscores, ".yaml")

	if nameWithUnderscores == "" {
		return nil, fmt.Errorf("empty project name in filename: %s", filename)
	}

	// Split by underscore to get components
	components := strings.Split(nameWithUnderscores, "_")

	// The ID is the full name with underscores
	id := nameWithUnderscores

	// The group is the first component
	group := components[0]

	// The display name capitalizes each component and joins with spaces
	var nameComponents []string
	for _, comp := range components {
		nameComponents = append(nameComponents, capitalizeFirst(comp))
	}
	name := strings.Join(nameComponents, " ")

	return &ProjectInfo{
		ID:       id,
		Group:    group,
		Name:     name,
		FilePath: filePath,
	}, nil
}

// capitalizeFirst capitalizes the first letter of a string.
func capitalizeFirst(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
