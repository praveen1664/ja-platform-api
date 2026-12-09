// Package types defines the error types shared across layers, so handlers can map
// a service failure to an HTTP status without string matching.
package types

import "errors"

// Domain-specific errors for the API

var (
	// ErrNotFound is returned when a requested resource does not exist.
	ErrNotFound = errors.New("not found")

	// ErrRepoNotAllowed is returned when a repository is not in the allowed list.
	ErrRepoNotAllowed = errors.New("repository not allowed")
)

// ValidationError is a user-caused input error (returns 400, not 500).
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// NewValidationError creates a new validation error.
func NewValidationError(msg string) error { return &ValidationError{Message: msg} }

// ArgoAppNotFoundError indicates that no ArgoCD Application matched the
// requested app/cluster (e.g. an app whose Helm releases were removed). It
// carries the human-readable detail and maps to HTTP 404, distinguishing a
// genuinely missing deployment from generic 400 input errors.
type ArgoAppNotFoundError struct {
	Message string
}

func (e *ArgoAppNotFoundError) Error() string { return e.Message }

// NewArgoAppNotFoundError creates a new ArgoCD-app-not-found error.
func NewArgoAppNotFoundError(msg string) error { return &ArgoAppNotFoundError{Message: msg} }

// RepoRef identifies a repository.
type RepoRef struct {
	Owner string
	Repo  string
}
