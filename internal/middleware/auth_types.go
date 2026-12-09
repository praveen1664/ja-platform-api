package middleware

import (
	"context"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
)

// User is a backward-compatible alias for authctx.User.
// All existing code referencing middleware.User continues to work.
type User = authctx.User

// SetUserInContext adds a user to the context. This is primarily for testing purposes.
func SetUserInContext(ctx context.Context, user *User) context.Context {
	return authctx.WithUser(ctx, user)
}
