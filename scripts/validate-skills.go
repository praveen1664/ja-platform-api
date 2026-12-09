//go:build ignore
// +build ignore

// validate-skills is a CI tool that loads every skill in config/skills/
// and fails if any skill has invalid structure, missing required sections,
// or suspicious content (secrets, tokens).
package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/justadvancetechnology/ja-platform-api/internal/skills"
)

// Patterns that should never appear in skill bodies.
var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`xox[bap]-[A-Za-z0-9-]+`),                                // Slack tokens
	regexp.MustCompile(`xapp-[A-Za-z0-9-]+`),                                    // Slack app tokens
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),                                      // AWS access keys
	regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),                    // PEM private keys
	regexp.MustCompile(`eyJ[a-zA-Z0-9_=]+\.[a-zA-Z0-9_=]+\.[a-zA-Z0-9_\-+/=]+`), // JWTs
}

var requiredHeadings = []string{
	"## When to use this skill",
	"## Procedure",
}

func main() {
	dir := "config/skills"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}

	cat, err := skills.LoadSkills(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load skills: %v\n", err)
		os.Exit(1)
	}

	failures := 0
	for _, s := range cat.List() {
		for _, h := range requiredHeadings {
			if !strings.Contains(s.Body, h) {
				fmt.Fprintf(os.Stderr, "[%s] missing required heading: %q\n", s.Name, h)
				failures++
			}
		}
		for _, pat := range secretPatterns {
			if pat.MatchString(s.Body) {
				fmt.Fprintf(os.Stderr, "[%s] body matches suspicious pattern: %s\n", s.Name, pat.String())
				failures++
			}
		}
	}

	if failures > 0 {
		fmt.Fprintf(os.Stderr, "\n%d skill validation failures\n", failures)
		os.Exit(1)
	}
	fmt.Printf("OK: %d skill(s) validated\n", len(cat.List()))
}
