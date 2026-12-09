// Package authctx carries the authenticated user and their admin tier through the
// request context.
package authctx

import (
	"context"
	"sync/atomic"

	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

type contextKey string

const (
	userKey       contextKey = "user"
	userHolderKey contextKey = "user_holder"
)

// User represents an authenticated user for commit attribution.
type User struct {
	// Subject is the unique identifier for the user (sub claim)
	Subject string
	// Email is the user's email address
	Email string
	// Name is the user's display name (from Okta "name" claim)
	Name string
	// Groups contains the list of groups the user belongs to
	Groups []string
	// AdminMode indicates the user explicitly opted into admin mode via X-Admin-Mode header.
	AdminMode bool
	// AssumeRole is the role to evaluate instead of the user's own roles (from X-Assume-Role header).
	AssumeRole string
	// ImpersonatedBy is the service identity that made this request on behalf of the user.
	// Empty for direct user requests. Used for audit logging.
	ImpersonatedBy string
	// AdminCap bounds the admin tier this *credential* may wield, regardless of
	// the admin roles the identity holds. Set from the service API key's policy
	// so a leaked bot key cannot reach full admin by impersonating an admin.
	// The zero value is uncapped, so interactive (JWT) users are unaffected.
	AdminCap rbac.AdminCap
}

// EffectiveAdminTier returns the admin tier this user actually wields for the
// given role: the tier the role grants, lowered by the credential cap, and only
// while admin mode is active.
//
// This is the single chokepoint for admin-mode privilege decisions — callers
// must use it rather than combining AdminMode with rbac.AdminTierOf themselves,
// so the credential cap can never be accidentally bypassed by a new call site.
func (u *User) EffectiveAdminTier(role string) rbac.AdminTier {
	if u == nil || !u.AdminMode {
		return rbac.AdminTierNone
	}
	return u.AdminCap.Apply(rbac.AdminTierOf(role))
}

// MaxEffectiveAdminTier returns the highest admin tier this credential could
// wield across the user's own roles, after the credential cap.
//
// Unlike EffectiveAdminTier this ignores AdminMode: it describes capability
// rather than current use, which is what the /me surface reports and what bounds
// how far X-Assume-Role may reach.
func (u *User) MaxEffectiveAdminTier() rbac.AdminTier {
	if u == nil {
		return rbac.AdminTierNone
	}
	return u.AdminCap.Apply(rbac.MaxAdminTier(u.Groups))
}

// UserHolder is a mutable, concurrency-safe container for the authenticated
// user. Context values are immutable and only propagate inward via
// r.WithContext, so a user set by an inner middleware is invisible to the outer
// frame that spawned it. An outer middleware installs a holder up front; the
// value stored through the shared pointer is visible after the inner chain
// returns. The value is held behind an atomic pointer so this exported helper
// stays safe even if a caller sets or reads the user from another goroutine.
// See WithUserHolder.
type UserHolder struct {
	user atomic.Pointer[User]
}

// User returns the user recorded in the holder, or nil if none was set.
func (h *UserHolder) User() *User {
	return h.user.Load()
}

// WithUserHolder installs an empty UserHolder in the context and returns it.
// Call it from an outer middleware, then read holder.User() once the inner
// chain has run. WithUser records the user in the holder when one is present.
func WithUserHolder(ctx context.Context) (context.Context, *UserHolder) {
	h := &UserHolder{}
	return context.WithValue(ctx, userHolderKey, h), h
}

// WithUser stores a User in the context. If an ancestor installed a UserHolder,
// the user is also recorded there so outer middleware (e.g. request logging)
// can observe it despite context immutability.
func WithUser(ctx context.Context, u *User) context.Context {
	if h, ok := ctx.Value(userHolderKey).(*UserHolder); ok && h != nil {
		h.user.Store(u)
	}
	return context.WithValue(ctx, userKey, u)
}

// FromContext retrieves the User from context. Returns nil if absent.
func FromContext(ctx context.Context) *User {
	u, _ := ctx.Value(userKey).(*User)
	return u
}
