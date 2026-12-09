// Package repository holds the in-memory caches of GitOps state, refreshed from the
// configuration repository.
package repository

import (
	"sync"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
)

// K8sConfigurationRepository stores the in-memory cache of K8s configurations from the GitOps repository.
// It provides thread-safe access to configuration data with copy-on-read semantics.
type K8sConfigurationRepository struct {
	mu             sync.RWMutex
	headSHA        string                              // SHA of the HEAD commit we're tracking
	configurations map[string]*domain.K8sConfiguration // Configurations indexed by ID (format: "group-name")
}

// NewK8sConfigurationRepository creates a new K8s configuration repository.
func NewK8sConfigurationRepository() *K8sConfigurationRepository {
	return &K8sConfigurationRepository{
		configurations: make(map[string]*domain.K8sConfiguration),
	}
}

// GetHeadSHA returns the current HEAD SHA being tracked.
func (r *K8sConfigurationRepository) GetHeadSHA() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.headSHA
}

// IsEmpty returns true if the cache has no configurations.
func (r *K8sConfigurationRepository) IsEmpty() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.configurations) == 0
}

// SetHeadSHA updates the HEAD SHA being tracked.
func (r *K8sConfigurationRepository) SetHeadSHA(sha string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.headSHA = sha
}

// GetAll returns all cached configurations.
func (r *K8sConfigurationRepository) GetAll() []domain.K8sConfiguration {
	r.mu.RLock()
	defer r.mu.RUnlock()

	configurations := make([]domain.K8sConfiguration, 0, len(r.configurations))
	for _, c := range r.configurations {
		configurations = append(configurations, r.copyConfiguration(c))
	}
	return configurations
}

// GetByID returns a specific configuration by ID (format: "group-name").
func (r *K8sConfigurationRepository) GetByID(id string) (*domain.K8sConfiguration, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	c, exists := r.configurations[id]
	if !exists {
		return nil, false
	}

	cfgCopy := r.copyConfiguration(c)
	return &cfgCopy, true
}

// GetByName returns a specific configuration by name (searches all groups, returns first match).
//
// Deprecated: Use GetByID for unique identification.
func (r *K8sConfigurationRepository) GetByName(name string) (*domain.K8sConfiguration, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, c := range r.configurations {
		if c.Name == name {
			cfgCopy := r.copyConfiguration(c)
			return &cfgCopy, true
		}
	}
	return nil, false
}

// GetByGroup returns all configurations belonging to a specific group.
func (r *K8sConfigurationRepository) GetByGroup(group string) []domain.K8sConfiguration {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var configurations []domain.K8sConfiguration
	for _, c := range r.configurations {
		if c.Group == group {
			configurations = append(configurations, r.copyConfiguration(c))
		}
	}
	return configurations
}

// SetAll replaces all cached configurations.
func (r *K8sConfigurationRepository) SetAll(configurations []domain.K8sConfiguration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.configurations = make(map[string]*domain.K8sConfiguration, len(configurations))
	for i := range configurations {
		c := configurations[i]
		r.configurations[c.ID] = &c
	}
}

// Clear removes all cached data.
func (r *K8sConfigurationRepository) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.headSHA = ""
	r.configurations = make(map[string]*domain.K8sConfiguration)
}

// copyConfiguration creates a deep copy of a configuration to prevent race conditions.
func (r *K8sConfigurationRepository) copyConfiguration(c *domain.K8sConfiguration) domain.K8sConfiguration {
	configCopy := *c
	configCopy.Apps = make([]domain.K8sApp, len(c.Apps))
	copy(configCopy.Apps, c.Apps)
	return configCopy
}
