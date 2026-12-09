// Package rbac computes the role policy from the terragrunt project config and
// answers the access questions the handlers ask.
package rbac

import "fmt"

// AdminCap bounds the admin tier a *credential* may wield, independently of the
// admin roles the identity itself holds.
//
// Motivation: service API keys can impersonate a real user via X-On-Behalf-Of
// and inherit that user's admin groups. A leaked bot key must therefore not be
// able to reach full cross-project admin just by naming an admin's email. The
// cap is a property of the credential (the key), applied on top of the tier the
// impersonated identity would otherwise grant.
//
// The zero value is deliberately *uncapped* so ordinary interactive user
// credentials (OIDC JWT) are unaffected — they remain bounded only by their own
// roles.
type AdminCap struct {
	tier   AdminTier
	capped bool
}

// Uncapped returns a cap that imposes no limit. Equivalent to the zero value;
// provided for explicitness at call sites.
func Uncapped() AdminCap {
	return AdminCap{}
}

// CapAt returns a cap limiting the wielded admin tier to at most t.
// CapAt(AdminTierNone) forbids admin mode entirely for the credential.
func CapAt(t AdminTier) AdminCap {
	return AdminCap{tier: t, capped: true}
}

// Apply returns the effective tier: min(t, cap). A cap only ever lowers a tier,
// never raises it, so applying a cap can never be an escalation.
func (c AdminCap) Apply(t AdminTier) AdminTier {
	if c.capped && t > c.tier {
		return c.tier
	}
	return t
}

// Ceiling reports the cap's ceiling tier and whether a cap is set at all.
// Intended for audit logging and tests.
func (c AdminCap) Ceiling() (AdminTier, bool) {
	return c.tier, c.capped
}

// Stricter returns whichever of the two caps permits less. An uncapped value
// permits the most, so it always loses. The operation is commutative, which
// matters when resolving two policies that claim the same credential: the result
// must not depend on the order they happen to be visited in.
func (c AdminCap) Stricter(other AdminCap) AdminCap {
	if !c.capped {
		return other
	}
	if !other.capped {
		return c
	}
	if other.tier < c.tier {
		return other
	}
	return c
}

// ParseAdminTier converts the wire/secret-store representation of a tier
// ("none", "read", "full") into an AdminTier. It is the inverse of
// AdminTier.String() and is intentionally case-sensitive so the stored form and
// the API surface cannot drift apart.
func ParseAdminTier(s string) (AdminTier, error) {
	switch s {
	case AdminTierNone.String():
		return AdminTierNone, nil
	case AdminTierRead.String():
		return AdminTierRead, nil
	case AdminTierFull.String():
		return AdminTierFull, nil
	default:
		return AdminTierNone, fmt.Errorf("unknown admin tier %q (want none, read or full)", s)
	}
}
