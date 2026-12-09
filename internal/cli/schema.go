package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// A semantic version has three parts.
const semverParts = 3

// MaxSchemaVersion is the highest schema envelope version this CLI understands.
// Bump only when the CLI learns to handle new schema format features.
const MaxSchemaVersion = "2.0.0"

// SchemaEnvelope is the versioned response from /api/v1/infra/schemas/all.
type SchemaEnvelope struct {
	SchemaVersion string                          `json:"schema_version"`
	Groups        map[string]GroupMeta            `json:"groups"`
	Schemas       map[string]json.RawMessage      `json:"schemas"`
	Completions   map[string]*CompletionDirective `json:"completions,omitempty"`
}

// GroupMeta holds metadata for a CLI command group.
type GroupMeta struct {
	Description string `json:"description"`
}

// IsValid returns true if the envelope has the minimum required fields.
func (e *SchemaEnvelope) IsValid() bool {
	return e.SchemaVersion != "" && len(e.Schemas) > 0
}

// APISchema is a JSON-decodable schema record describing one API endpoint / CLI command.
type APISchema struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	CLI         struct {
		Path string `json:"path"`
	} `json:"cli"`
	Parameters *SchemaParams   `json:"parameters,omitempty"`
	Properties json.RawMessage `json:"properties,omitempty"`
	Required   []string        `json:"required,omitempty"`
}

// SchemaParams holds path and query parameter groups.
type SchemaParams struct {
	Path  *ParamGroup `json:"path,omitempty"`
	Query *ParamGroup `json:"query,omitempty"`
}

// ParamGroup is a group of parameters with a required list and properties map.
type ParamGroup struct {
	Required   []string            `json:"required,omitempty"`
	Properties map[string]Property `json:"properties"`
}

// Property describes a single parameter or body field.
type Property struct {
	Type         string               `json:"type"`
	Description  string               `json:"description"`
	Enum         []string             `json:"enum,omitempty"`
	Default      interface{}          `json:"default,omitempty"`
	Items        *Property            `json:"items,omitempty"`
	CLIArrayMode string               `json:"cli_array_mode,omitempty"`
	CLIShorthand string               `json:"cli_shorthand,omitempty"`
	Examples     []string             `json:"examples,omitempty"`
	Completion   *CompletionDirective `json:"completion,omitempty"`
}

// CompletionDirective tells the CLI how to fetch dynamic completion values from the API.
type CompletionDirective struct {
	Endpoint string            `json:"endpoint"`
	Path     string            `json:"path"`              // dot-separated path to navigate JSON response
	Field    string            `json:"field,omitempty"`   // array mode: field to extract from each item
	MapKey   string            `json:"map_key,omitempty"` // map mode: flag name whose value selects the map key
	Params   map[string]string `json:"params,omitempty"`  // query param name → flag name to forward
}

// ParseVersion splits a "major.minor.patch" string into ints.
func ParseVersion(s string) (major, minor, patch int, err error) {
	if s == "" {
		return 0, 0, 0, errors.New("empty version string")
	}
	parts := strings.Split(s, ".")
	if len(parts) != semverParts {
		return 0, 0, 0, fmt.Errorf("invalid version format: %q", s)
	}
	major, err = strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, 0, fmt.Errorf("invalid major version: %w", err)
	}
	minor, err = strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, 0, fmt.Errorf("invalid minor version: %w", err)
	}
	patch, err = strconv.Atoi(parts[2])
	if err != nil {
		return 0, 0, 0, fmt.Errorf("invalid patch version: %w", err)
	}
	return major, minor, patch, nil
}

// CheckSchemaVersion compares the remote schema version against the local max.
// Returns (error, warned). Error is non-nil for major mismatch or empty version.
// warned is true if a minor mismatch warning was produced.
func CheckSchemaVersion(remote, local string) (error, bool) {
	if remote == "" {
		return errors.New("schema cache has no version — run 'jas login' to refresh"), false
	}

	rMajor, rMinor, _, err := ParseVersion(remote)
	if err != nil {
		return fmt.Errorf("invalid remote schema version %q: %w", remote, err), false
	}

	lMajor, lMinor, _, err := ParseVersion(local)
	if err != nil {
		return fmt.Errorf("invalid local schema version %q: %w", local, err), false
	}

	if rMajor > lMajor {
		return fmt.Errorf(
			"your CLI (schema v%d.x) is too old for this API (schema v%d.x) — please upgrade: brew upgrade jas",
			lMajor, rMajor,
		), false
	}

	if rMajor == lMajor && rMinor > lMinor {
		return nil, true
	}

	return nil, false
}
