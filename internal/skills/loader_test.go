package skills_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/skills"
)

func writeSkill(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

const validSkill = `---
name: %s
description: %s
triggers:
  - "trigger one"
---

# %s

## When to use this skill
Example.

## Procedure
1. Step.
`

func TestLoadSkills_Directory(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "alpha.md", fmt.Sprintf(validSkill, "alpha", "Alpha skill", "Alpha"))
	writeSkill(t, dir, "beta.md", fmt.Sprintf(validSkill, "beta", "Beta skill", "Beta"))
	// Non-skill file should be ignored
	writeSkill(t, dir, "README.txt", "ignore me")

	catalog, err := skills.LoadSkills(dir)
	if err != nil {
		t.Fatalf("LoadSkills: %v", err)
	}

	if len(catalog.List()) != 2 {
		t.Errorf("expected 2 skills, got %d", len(catalog.List()))
	}

	if _, err := catalog.Get("alpha"); err != nil {
		t.Errorf("alpha not found: %v", err)
	}
	if _, err := catalog.Get("missing"); err == nil {
		t.Error("expected error for missing skill")
	}
}

func TestLoadSkills_StopsOnFirstError(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "good.md", fmt.Sprintf(validSkill, "good", "good", "Good"))
	writeSkill(t, dir, "bad.md", "no frontmatter here")

	_, err := skills.LoadSkills(dir)
	if err == nil {
		t.Fatal("expected error from invalid skill file")
	}
}
