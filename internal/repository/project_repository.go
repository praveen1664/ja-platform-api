package repository

import (
	"sync"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/schema"
)

// ProjectRepository stores the in-memory cache of projects from the infrastructure repository.
// It provides thread-safe access to project data with copy-on-read semantics.
type ProjectRepository struct {
	mu       sync.RWMutex
	headSHA  string                     // SHA of the HEAD commit we're tracking
	projects map[string]*domain.Project // Projects indexed by ID
}

// NewProjectRepository creates a new project repository.
func NewProjectRepository() *ProjectRepository {
	return &ProjectRepository{
		projects: make(map[string]*domain.Project),
	}
}

// GetHeadSHA returns the current HEAD SHA being tracked.
func (r *ProjectRepository) GetHeadSHA() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.headSHA
}

// IsEmpty returns true if the cache has no projects.
func (r *ProjectRepository) IsEmpty() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.projects) == 0
}

// SetHeadSHA updates the HEAD SHA being tracked.
func (r *ProjectRepository) SetHeadSHA(sha string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.headSHA = sha
}

// GetAll returns all cached projects.
func (r *ProjectRepository) GetAll() []domain.Project {
	r.mu.RLock()
	defer r.mu.RUnlock()

	projects := make([]domain.Project, 0, len(r.projects))
	for _, p := range r.projects {
		projects = append(projects, r.copyProject(p))
	}
	return projects
}

// GetByID returns a specific project by ID.
func (r *ProjectRepository) GetByID(id string) (*domain.Project, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	p, exists := r.projects[id]
	if !exists {
		return nil, false
	}

	projCopy := r.copyProject(p)
	return &projCopy, true
}

// GetByGroup returns all projects belonging to a specific group.
func (r *ProjectRepository) GetByGroup(group string) []domain.Project {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var projects []domain.Project
	for _, p := range r.projects {
		if p.Group == group {
			projects = append(projects, r.copyProject(p))
		}
	}
	return projects
}

// SetAll replaces all cached projects.
func (r *ProjectRepository) SetAll(projects []domain.Project) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.projects = make(map[string]*domain.Project, len(projects))
	for i := range projects {
		p := projects[i]
		r.projects[p.ID] = &p
	}
}

// Clear removes all cached data.
func (r *ProjectRepository) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.headSHA = ""
	r.projects = make(map[string]*domain.Project)
}

// copyProject creates a deep copy of a project to prevent race conditions
// Uses pure dynamic map copying - no field-specific logic needed.
func (r *ProjectRepository) copyProject(p *domain.Project) domain.Project {
	// Copy metadata (shallow copy is fine for primitive types)
	projectCopy := domain.Project{
		ID:       p.ID,
		Name:     p.Name,
		Group:    p.Group,
		FilePath: p.FilePath,
	}

	// Deep copy dynamic data using schema-agnostic map copier
	projectCopy.Data = schema.DeepCopyMap(p.Data)

	return projectCopy
}
