// Package commit formats conventional commit messages for the pull requests this
// service opens.
package commit

import "fmt"

// Message builds a conventional commit message: type(scope): description.
// If scope is empty, the format is: type: description.
// Callers are responsible for keeping inputs short enough to stay under 72 characters.
func Message(typ, scope, description string) string {
	if scope == "" {
		return fmt.Sprintf("%s: %s", typ, description)
	}
	return fmt.Sprintf("%s(%s): %s", typ, scope, description)
}
