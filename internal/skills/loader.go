package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Catalog is a loaded collection of skills keyed by name.
type Catalog struct {
	mu     sync.RWMutex
	skills map[string]*Skill
}

// LoadSkills reads every *.md file in dir and parses each as a skill.
// Returns an error on the first invalid file.
func LoadSkills(dir string) (*Catalog, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read skills dir %q: %w", dir, err)
	}

	out := &Catalog{skills: make(map[string]*Skill)}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		if entry.Name() == "README.md" {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(path) //nolint:gosec // G304: entries come from os.ReadDir of the configured skills dir; names are not caller input
		if err != nil {
			return nil, fmt.Errorf("read skill %q: %w", path, err)
		}

		skill, err := ParseSkill(entry.Name(), raw)
		if err != nil {
			return nil, err
		}

		if _, exists := out.skills[skill.Name]; exists {
			return nil, fmt.Errorf("duplicate skill name %q", skill.Name)
		}
		out.skills[skill.Name] = skill
	}

	return out, nil
}

// EmptyCatalog returns a Catalog with no skills. Used when the skills
// directory is missing or empty — keeps the API functional.
func EmptyCatalog() *Catalog {
	return &Catalog{skills: make(map[string]*Skill)}
}

// List returns all skills sorted by name.
func (c *Catalog) List() []*Skill {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]*Skill, 0, len(c.skills))
	for _, s := range c.skills {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Get returns a skill by name, or an error if not found.
func (c *Catalog) Get(name string) (*Skill, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.skills[name]
	if !ok {
		return nil, fmt.Errorf("skill %q not found", name)
	}
	return s, nil
}
