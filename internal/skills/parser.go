// Package skills parses and serves platform skill files — Markdown+YAML
// procedural playbooks that the AI agent uses to handle domain-specific
// requests.
package skills

import (
	"bytes"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Skill is a parsed skill file.
type Skill struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Triggers    []string               `json:"triggers"`
	Frontmatter map[string]interface{} `json:"frontmatter,omitempty"`
	Body        string                 `json:"body"`
}

// ParseSkill parses a skill file's raw bytes, given its filename (used to
// validate the `name:` frontmatter field matches).
func ParseSkill(filename string, raw []byte) (*Skill, error) {
	trimmed := bytes.TrimPrefix(raw, []byte("---\n"))
	if len(trimmed) == len(raw) {
		trimmed = bytes.TrimPrefix(raw, []byte("---\r\n"))
		if len(trimmed) == len(raw) {
			return nil, fmt.Errorf("skill file %q missing YAML frontmatter", filename)
		}
	}

	end := bytes.Index(trimmed, []byte("\n---\n"))
	if end < 0 {
		end = bytes.Index(trimmed, []byte("\n---\r\n"))
	}
	if end < 0 {
		return nil, fmt.Errorf("skill file %q missing closing --- of frontmatter", filename)
	}

	fmBytes := trimmed[:end]
	body := trimmed[end:]
	body = bytes.TrimPrefix(body, []byte("\n---\n"))
	body = bytes.TrimPrefix(body, []byte("\n---\r\n"))
	body = bytes.TrimLeft(body, "\r\n")

	var fm map[string]interface{}
	if err := yaml.Unmarshal(fmBytes, &fm); err != nil {
		return nil, fmt.Errorf("skill file %q: invalid YAML frontmatter: %w", filename, err)
	}

	name, _ := fm["name"].(string)
	desc, _ := fm["description"].(string)

	var triggers []string
	if raw, ok := fm["triggers"].([]interface{}); ok {
		for _, t := range raw {
			if s, ok := t.(string); ok {
				triggers = append(triggers, s)
			}
		}
	}

	if name == "" {
		return nil, fmt.Errorf("skill file %q: missing required field 'name'", filename)
	}
	if desc == "" {
		return nil, fmt.Errorf("skill file %q: missing required field 'description'", filename)
	}
	if len(triggers) == 0 {
		return nil, fmt.Errorf("skill file %q: 'triggers' must be a non-empty list", filename)
	}

	expectedFilename := name + ".md"
	if filename != expectedFilename {
		return nil, fmt.Errorf(
			"skill file %q: name %q does not match filename (expected %q)",
			filename, name, expectedFilename,
		)
	}

	// Remove the required fields from the frontmatter map so the remainder
	// is skill-specific data.
	delete(fm, "name")
	delete(fm, "description")
	delete(fm, "triggers")

	return &Skill{
		Name:        name,
		Description: desc,
		Triggers:    triggers,
		Frontmatter: fm,
		Body:        strings.TrimRight(string(body), "\n") + "\n",
	}, nil
}
