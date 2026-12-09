package skills_test

import (
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/skills"
)

func TestParseSkill_ValidFile(t *testing.T) {
	content := `---
name: grant-repo-access
description: Grant team access to a GitHub repo
triggers:
  - "grant access to repo"
  - "add repo X to team Y"
access_conventions:
  developer: push
  devops: maintain
---

# Grant Repo Access

## When to use this skill
When a user wants to grant a team access to a repo.

## Procedure
1. Parse the request.
2. Find the repo.
`

	skill, err := skills.ParseSkill("grant-repo-access.md", []byte(content))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if skill.Name != "grant-repo-access" {
		t.Errorf("Name = %q, want grant-repo-access", skill.Name)
	}
	if skill.Description != "Grant team access to a GitHub repo" {
		t.Errorf("Description = %q", skill.Description)
	}
	if len(skill.Triggers) != 2 {
		t.Errorf("Triggers count = %d, want 2", len(skill.Triggers))
	}
	if skill.Frontmatter["access_conventions"] == nil {
		t.Errorf("expected access_conventions in frontmatter")
	}
	if !strings.Contains(skill.Body, "# Grant Repo Access") {
		t.Errorf("body missing heading")
	}
}

func TestParseSkill_MissingFrontmatter(t *testing.T) {
	content := `# Just a heading
no frontmatter here
`
	_, err := skills.ParseSkill("bad.md", []byte(content))
	if err == nil {
		t.Fatal("expected error for missing frontmatter, got nil")
	}
}

func TestParseSkill_MissingRequiredFields(t *testing.T) {
	content := `---
description: missing name
---

body`
	_, err := skills.ParseSkill("bad.md", []byte(content))
	if err == nil {
		t.Fatal("expected error for missing name, got nil")
	}
}

func TestParseSkill_NameMismatchFilename(t *testing.T) {
	content := `---
name: wrong-name
description: test
triggers: ["x"]
---

# Test
## When to use this skill
x
## Procedure
x
`
	_, err := skills.ParseSkill("grant-repo-access.md", []byte(content))
	if err == nil {
		t.Fatal("expected error for filename/name mismatch, got nil")
	}
}

func TestParseSkill_EmptyTriggers(t *testing.T) {
	content := `---
name: test
description: test
triggers: []
---

body`
	_, err := skills.ParseSkill("test.md", []byte(content))
	if err == nil {
		t.Fatal("expected error for empty triggers, got nil")
	}
}
