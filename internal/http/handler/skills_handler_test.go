package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/http/handler"
	"github.com/justadvancetechnology/ja-platform-api/internal/skills"
)

const testSkill = `---
name: test-skill
description: A test skill
triggers:
  - "test me"
---

# Test Skill

## When to use this skill
Testing.

## Procedure
1. Test.
`

func setupCatalog(t *testing.T) *skills.Catalog {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test-skill.md"), []byte(testSkill), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := skills.LoadSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func TestSkillsHandler_List(t *testing.T) {
	cat := setupCatalog(t)
	h := handler.NewSkillsHandler(cat)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/skills", http.NoBody)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != 200 {
		t.Fatalf("status = %d", rr.Code)
	}
	var body struct {
		Skills []struct {
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Triggers    []string `json:"triggers"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Skills) != 1 || body.Skills[0].Name != "test-skill" {
		t.Errorf("unexpected response: %+v", body)
	}
	// List response MUST NOT include body
	raw := rr.Body.String()
	if strings.Contains(raw, "## Procedure") {
		t.Error("list response should not include skill body")
	}
}

func TestSkillsHandler_GetExisting(t *testing.T) {
	cat := setupCatalog(t)
	h := handler.NewSkillsHandler(cat)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/skills/test-skill", http.NoBody)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != 200 {
		t.Fatalf("status = %d", rr.Code)
	}
	var body map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	if body["name"] != "test-skill" {
		t.Errorf("name = %v", body["name"])
	}
	if body["body"] == nil || !strings.Contains(body["body"].(string), "## Procedure") {
		t.Error("body missing procedure")
	}
}

func TestSkillsHandler_GetNotFound(t *testing.T) {
	cat := setupCatalog(t)
	h := handler.NewSkillsHandler(cat)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/skills/missing", http.NoBody)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != 404 {
		t.Fatalf("status = %d, want 404", rr.Code)
	}
}
