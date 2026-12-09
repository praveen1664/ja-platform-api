// Package secrets defines the provider-agnostic interface and types for
// secrets management. Concrete implementations live in sub-packages
// (e.g., infisical/).
package secrets

import (
	"context"
	"errors"
)

// ErrSecretNotFound is returned when a requested secret does not exist.
var ErrSecretNotFound = errors.New("secret not found")

// ErrAuthFailed is returned when upstream authentication fails (e.g. expired machine identity).
var ErrAuthFailed = errors.New("upstream authentication failed")

// Secret represents a single secret entry returned by a SecretStore.
type Secret struct {
	Key       string `json:"key"`
	Value     string `json:"value,omitempty"`
	Comment   string `json:"comment,omitempty"`
	Path      string `json:"path,omitempty"`
	Version   int    `json:"version,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// Project represents an Infisical project/workspace.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// Folder represents a folder (secret path segment) within a project.
type Folder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ReadOptions configures a Get or List call. Populate via ReadOption helpers.
type ReadOptions struct {
	// ExpandReferences asks the backend to resolve secret references
	// (e.g. "${dev.apps.okta.my-app.okta_issuer}") to their target values
	// before returning. When false (default), the raw reference string is
	// returned — intended for admin/edit flows that need to see what is
	// actually stored.
	ExpandReferences bool
}

// ReadOption mutates a ReadOptions. Pass to Get or List.
type ReadOption func(*ReadOptions)

// WithExpandReferences opts into server-side resolution of secret references.
// Use for runtime consumers that need the literal target value; omit for
// admin/edit tooling that should display the raw reference.
func WithExpandReferences() ReadOption {
	return func(o *ReadOptions) { o.ExpandReferences = true }
}

// ApplyReadOptions collapses a variadic option list to a ReadOptions struct.
// Exposed for SecretStore implementations.
func ApplyReadOptions(opts []ReadOption) ReadOptions {
	var o ReadOptions
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// SecretStore is the provider-agnostic interface for secrets management.
// Future backends (AWS Secrets Manager, HashiCorp Vault, etc.) can be added
// by implementing this interface.
type SecretStore interface {
	// ListProjects returns all projects the user's token can access.
	ListProjects(ctx context.Context) ([]Project, error)

	// List returns all secrets at the given path. Pass WithExpandReferences()
	// to resolve any secret references server-side.
	List(ctx context.Context, projectID, environment, secretPath string, opts ...ReadOption) ([]Secret, error)

	// Get retrieves a single secret by name. Pass WithExpandReferences() to
	// resolve any secret reference server-side.
	Get(ctx context.Context, projectID, environment, secretPath, secretName string, opts ...ReadOption) (*Secret, error)

	// Create adds a new secret.
	Create(ctx context.Context, projectID, environment, secretPath, secretName, secretValue string) (*Secret, error)

	// Update modifies an existing secret's value.
	Update(ctx context.Context, projectID, environment, secretPath, secretName, newValue string) (*Secret, error)

	// Delete removes a secret by name.
	Delete(ctx context.Context, projectID, environment, secretPath, secretName string) error

	// ListFolders returns folders at the given path within a project/environment.
	ListFolders(ctx context.Context, projectID, environment, secretPath string) ([]Folder, error)

	// CreateFolder creates a new folder at the given path.
	CreateFolder(ctx context.Context, projectID, environment, secretPath, folderName string) (*Folder, error)

	// DeleteFolder deletes a folder by name at the given path.
	DeleteFolder(ctx context.Context, projectID, environment, secretPath, folderName string) error

	// ResolveProjectID resolves a project slug to its UUID. Returns the input unchanged if already a UUID.
	ResolveProjectID(ctx context.Context, slugOrID string) (string, error)
}
