package middleware

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

// UserResolverInterface resolves a user email to their identity and group memberships.
// Implementations exist for Okta (JWT client assertion + Admin API) and
// Authentik (API token + Core API).
type UserResolverInterface interface {
	Resolve(email string) (ResolvedUser, error)
}

// serviceKeyPolicy is the resolved policy for a single service API key.
// It bounds what the key may do, independently of the identity it impersonates.
type serviceKeyPolicy struct {
	// name is the service identity (the secret's name, e.g. "jas-agent").
	name string
	// adminCap is the highest admin tier this key may wield, even when
	// impersonating a user who holds a higher tier.
	adminCap rbac.AdminCap
	// allowedSubjects restricts which identities this key may impersonate,
	// stored lowercased. Only consulted when subjectsRestricted is set.
	allowedSubjects map[string]struct{}
	// subjectsRestricted records that an allowlist was declared. It is tracked
	// separately from the map so that an EMPTY allowlist denies everything rather
	// than falling back to allow-all — which matters when intersecting two
	// policies whose lists do not overlap.
	subjectsRestricted bool
	// declaredInline records that the secret VALUE itself carried a policy (the
	// JSON form). It distinguishes a ceiling the key actually declared from the
	// none-by-default applied to a bare token: a sidecar policy is authoritative
	// for the latter, but may only tighten the former.
	declaredInline bool
}

// allowsSubject reports whether this key may impersonate the given email.
func (p serviceKeyPolicy) allowsSubject(email string) bool {
	if !p.subjectsRestricted {
		return true
	}
	_, ok := p.allowedSubjects[normalizeSubject(email)]
	return ok
}

// normalizeSubject canonicalizes an email for allowlist comparison.
func normalizeSubject(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// stricterPolicy resolves two policies claiming the same token down to the
// combination that permits least. Two secrets should never share a token, but if
// they do the outcome must be deterministic and safe rather than decided by map
// iteration order (which Go randomizes, and which the key store re-runs on every
// poll). Commutative in both fields, so the visit order cannot matter.
func stricterPolicy(a, b serviceKeyPolicy) serviceKeyPolicy {
	out := serviceKeyPolicy{
		name:     a.name,
		adminCap: a.adminCap.Stricter(b.adminCap),
	}
	// Stable name regardless of visit order.
	if b.name < out.name {
		out.name = b.name
	}

	switch {
	case a.subjectsRestricted && b.subjectsRestricted:
		// Intersect. An empty result denies every subject, which is why
		// subjectsRestricted is tracked separately from the map.
		out.subjectsRestricted = true
		out.allowedSubjects = make(map[string]struct{})
		for s := range a.allowedSubjects {
			if _, ok := b.allowedSubjects[s]; ok {
				out.allowedSubjects[s] = struct{}{}
			}
		}
	case a.subjectsRestricted:
		out.subjectsRestricted = true
		out.allowedSubjects = a.allowedSubjects
	case b.subjectsRestricted:
		out.subjectsRestricted = true
		out.allowedSubjects = b.allowedSubjects
	}
	return out
}

// servicePolicyDoc is the JSON representation of a service key secret value.
// A secret value that is not JSON is treated as a bare legacy token.
type servicePolicyDoc struct {
	Key             string   `json:"key"`
	MaxAdminTier    string   `json:"maxAdminTier"`
	AllowedSubjects []string `json:"allowedSubjects"`
}

// parseSidecarPolicy reads a policy stored alongside a key, keyed by service
// name, in a secret path separate from the token itself. The document is the
// same shape minus "key" (the token lives in the other path).
//
// Fails closed: anything unparseable yields a cap of none rather than an
// uncapped policy, so a broken sidecar can only ever restrict.
func parseSidecarPolicy(name, value string) serviceKeyPolicy {
	denied := serviceKeyPolicy{name: name, adminCap: rbac.CapAt(rbac.AdminTierNone)}

	var doc servicePolicyDoc
	if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(value), "\uFEFF"))), &doc); err != nil {
		log.Error().Err(err).Str("service", name).
			Msg("Sidecar service key policy is not valid JSON; key granted no admin")
		return denied
	}
	if doc.Key != "" {
		log.Warn().Str("service", name).
			Msg("Sidecar service key policy contains a \"key\" field; ignored (the token lives at the service-keys path)")
	}

	out := serviceKeyPolicy{name: name, adminCap: rbac.CapAt(rbac.AdminTierNone)}
	if doc.MaxAdminTier != "" {
		tier, err := rbac.ParseAdminTier(doc.MaxAdminTier)
		if err != nil {
			log.Warn().Err(err).Str("service", name).Str("max_admin_tier", doc.MaxAdminTier).
				Msg("Unrecognized maxAdminTier in sidecar policy; key granted no admin")
		} else {
			out.adminCap = rbac.CapAt(tier)
		}
	}
	if len(doc.AllowedSubjects) > 0 {
		out.subjectsRestricted = true
		out.allowedSubjects = make(map[string]struct{}, len(doc.AllowedSubjects))
		for _, s := range doc.AllowedSubjects {
			if s = normalizeSubject(s); s != "" {
				out.allowedSubjects[s] = struct{}{}
			}
		}
	}
	return out
}

// ServiceAuth validates service API keys and performs user impersonation.
// The key map is stored behind an atomic pointer so it can be refreshed
// without blocking in-flight requests.
type ServiceAuth struct {
	keys     atomic.Pointer[map[string]serviceKeyPolicy] // API key → policy
	resolver UserResolverInterface
}

// NewServiceAuth creates a ServiceAuth from a name→secret-value map and a
// UserResolver. Each value is either a bare token (legacy) or a JSON policy.
func NewServiceAuth(nameToValue map[string]string, resolver UserResolverInterface) *ServiceAuth {
	sa := &ServiceAuth{
		resolver: resolver,
	}
	sa.storeKeys(nameToValue, nil)
	return sa
}

// Refresh replaces the service API keys atomically, with no sidecar policies.
// Called by ServiceKeyStore when keys are reloaded from Infisical.
func (s *ServiceAuth) Refresh(nameToValue map[string]string) {
	s.RefreshWithPolicies(nameToValue, nil)
}

// RefreshWithPolicies replaces the service API keys atomically, attaching
// sidecar policies by service name.
//
// The distinction matters operationally. The secret VALUE at the service-keys
// path is consumed verbatim as the bearer token by the bots, the MCP server and
// the frontend (Infisical -> k8s Secret -> secretKeyRef -> env var ->
// `Bearer <value>`), so in any environment feeding those consumers the value must
// remain a bare token. nameToPolicy carries the policy for that key from a
// separate secret path, letting a key be capped or subject-restricted without
// touching what the clients read — i.e. with no pod restart and no risk of a
// client sending a policy document as its credential.
func (s *ServiceAuth) RefreshWithPolicies(nameToValue, nameToPolicy map[string]string) {
	n := s.storeKeys(nameToValue, nameToPolicy)
	log.Info().Int("service_count", n).Int("policy_count", len(nameToPolicy)).
		Msg("Service API keys refreshed")
}

// storeKeys parses each secret value into a policy and stores the resulting
// token→policy map atomically. Returns the number of usable keys loaded.
func (s *ServiceAuth) storeKeys(nameToValue, nameToPolicy map[string]string) int {
	keyToPolicy := make(map[string]serviceKeyPolicy, len(nameToValue))
	for name, value := range nameToValue {
		token, policy, ok := parseServiceKey(name, value)
		if !ok {
			continue
		}
		if sidecarJSON, has := nameToPolicy[name]; has {
			sidecar := parseSidecarPolicy(name, sidecarJSON)
			if policy.declaredInline {
				// The value declared its own ceiling; a sidecar may only tighten it.
				policy = stricterPolicy(policy, sidecar)
			} else {
				// Bare token: its none-cap is a default, not a declaration, so the
				// sidecar is the only real policy and is authoritative. This is the
				// path that lets a production key stay a bare token for its clients
				// while still being capped server-side.
				sidecar.name = policy.name
				policy = sidecar
			}
		}
		if prev, dup := keyToPolicy[token]; dup {
			// Two secrets share a token. Resolve to the strictest combination so
			// the effective privilege cannot flip between refreshes.
			policy = stricterPolicy(prev, policy)
			log.Error().
				Bool("audit", true).
				Str("service", policy.name).
				Str("other_service", name).
				Msg("Two service key secrets share the same token; applying the strictest policy of the two")
		}
		keyToPolicy[token] = policy
	}
	s.keys.Store(&keyToPolicy)
	return len(keyToPolicy)
}

// parseServiceKey resolves a secret value into its token and policy.
//
// Two forms are accepted:
//
//	"raw-token"                          legacy: valid token, NO admin capability
//	{"key":"raw-token","maxAdminTier":"read","allowedSubjects":["a@b.io"]}
//
// Failures are fail-closed by design: an unparseable policy drops the key
// entirely rather than loading it unrestricted, and an unrecognized tier leaves
// the key usable but with no admin capability (a typo should not silently grant
// privilege, nor take a bot completely offline).
func parseServiceKey(name, value string) (string, serviceKeyPolicy, bool) {
	// A UTF-8 BOM is not whitespace, so TrimSpace leaves it in place and a
	// BOM-prefixed policy would be mistaken for a bare token equal to the whole
	// JSON document. Strip it before deciding which form this is.
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(value), "\uFEFF"))
	if trimmed == "" {
		return "", serviceKeyPolicy{}, false
	}

	// Legacy bare token: no declared tier, so no admin capability.
	if !strings.HasPrefix(trimmed, "{") {
		return trimmed, serviceKeyPolicy{
			name:     name,
			adminCap: rbac.CapAt(rbac.AdminTierNone),
		}, true
	}

	var doc servicePolicyDoc
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		log.Error().Err(err).Str("service", name).
			Msg("Service key policy is not valid JSON; key dropped")
		return "", serviceKeyPolicy{}, false
	}
	if strings.TrimSpace(doc.Key) == "" {
		log.Error().Str("service", name).
			Msg("Service key policy has no \"key\" field; key dropped")
		return "", serviceKeyPolicy{}, false
	}

	// Default deny: a policy that does not declare a tier grants no admin.
	adminCap := rbac.CapAt(rbac.AdminTierNone)
	if doc.MaxAdminTier != "" {
		tier, err := rbac.ParseAdminTier(doc.MaxAdminTier)
		if err != nil {
			log.Warn().Err(err).Str("service", name).Str("max_admin_tier", doc.MaxAdminTier).
				Msg("Unrecognized maxAdminTier in service key policy; key granted no admin")
		} else {
			adminCap = rbac.CapAt(tier)
		}
	}

	var subjects map[string]struct{}
	restricted := len(doc.AllowedSubjects) > 0
	if restricted {
		subjects = make(map[string]struct{}, len(doc.AllowedSubjects))
		for _, s := range doc.AllowedSubjects {
			if s = normalizeSubject(s); s != "" {
				subjects[s] = struct{}{}
			}
		}
	}

	tierName, _ := adminCap.Ceiling()
	log.Info().
		Str("service", name).
		Str("max_admin_tier", tierName.String()).
		Int("allowed_subjects", len(subjects)).
		Msg("Loaded service key policy")

	return strings.TrimSpace(doc.Key), serviceKeyPolicy{
		name:               name,
		adminCap:           adminCap,
		allowedSubjects:    subjects,
		subjectsRestricted: restricted,
		declaredInline:     true,
	}, true
}

// loadKeys returns the current key→policy map.
func (s *ServiceAuth) loadKeys() map[string]serviceKeyPolicy {
	p := s.keys.Load()
	if p == nil {
		return nil
	}
	return *p
}

// IsServiceToken returns true if the given token matches a registered service API key.
func (s *ServiceAuth) IsServiceToken(token string) bool {
	keys := s.loadKeys()
	_, ok := keys[token]
	return ok
}

// Authenticate validates a service API key and optionally resolves the impersonated user.
// If onBehalfOf is empty, returns a service-only identity (no user impersonation).
// If onBehalfOf is set, resolves the user's groups and returns a full impersonated identity.
//
// The key's policy travels with the resulting identity as AdminCap, so a key may
// never wield more admin privilege than it was issued, whoever it impersonates.
func (s *ServiceAuth) Authenticate(token, onBehalfOf string) (*authctx.User, string, error) {
	keys := s.loadKeys()
	policy, ok := keys[token]
	if !ok {
		return nil, "", errors.New("invalid service API key")
	}
	serviceName := policy.name

	// Service-only auth (no impersonation) — for internal config endpoints
	if onBehalfOf == "" {
		user := &authctx.User{
			Subject:        "service:" + serviceName,
			ImpersonatedBy: serviceName,
			AdminCap:       policy.adminCap,
		}
		return user, serviceName, nil
	}

	// Enforce the impersonation allowlist before touching the IdP, so a rejected
	// subject costs no lookup and the resolver cannot be used to probe which
	// emails exist.
	if !policy.allowsSubject(onBehalfOf) {
		log.Warn().
			Bool("audit", true).
			Str("service", serviceName).
			Str("on_behalf_of", onBehalfOf).
			Msg("impersonation denied: subject not in service key allowlist")
		return nil, serviceName, fmt.Errorf("service %q may not impersonate %q", serviceName, onBehalfOf)
	}

	// Full impersonation — resolve user's groups for RBAC
	resolved, err := s.resolver.Resolve(onBehalfOf)
	if err != nil {
		return nil, serviceName, fmt.Errorf("resolving user %q: %w", onBehalfOf, err)
	}

	user := &authctx.User{
		Subject:        "service:" + serviceName + ":" + resolved.Email,
		Email:          resolved.Email,
		Name:           resolved.Name,
		Groups:         resolved.Groups,
		ImpersonatedBy: serviceName,
		AdminCap:       policy.adminCap,
	}

	return user, serviceName, nil
}
