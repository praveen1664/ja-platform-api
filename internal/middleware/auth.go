// Package middleware provides authentication, authorization, request IDs, logging
// and panic recovery for the API.
package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
	"github.com/justadvancetechnology/ja-platform-api/internal/config"
	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

// AuthMiddleware holds OIDC verifier instances and optional service auth.
type AuthMiddleware struct {
	providers   []oidcProviderVerifier
	serviceAuth *ServiceAuth
}

type oidcProviderVerifier struct {
	name           string
	issuer         string
	accessVerifier *oidc.IDTokenVerifier
	idVerifier     *oidc.IDTokenVerifier
}

// NewAuthMiddleware creates a new authentication middleware with one or more OIDC provider configs.
// serviceAuth is optional — pass nil to disable service-to-service auth.
func NewAuthMiddleware(providerConfigs []config.OIDCProviderConfig, serviceAuth *ServiceAuth) (*AuthMiddleware, error) {
	if len(providerConfigs) == 0 {
		return nil, errors.New("at least one OIDC provider config is required")
	}

	providers := make([]oidcProviderVerifier, 0, len(providerConfigs))
	for _, providerCfg := range providerConfigs {
		provider, err := oidc.NewProvider(context.Background(), providerCfg.Issuer)
		if err != nil {
			return nil, fmt.Errorf("discovering OIDC provider %q: %w", providerCfg.Name, err)
		}
		providers = append(providers, oidcProviderVerifier{
			name:   providerCfg.Name,
			issuer: providerCfg.Issuer,
			// Access tokens are audience/provider specific; skip aud check but still enforce signature/issuer/exp.
			accessVerifier: provider.Verifier(&oidc.Config{SkipClientIDCheck: true}),
			idVerifier:     provider.Verifier(&oidc.Config{ClientID: providerCfg.ClientID}),
		})
	}

	return &AuthMiddleware{providers: providers, serviceAuth: serviceAuth}, nil
}

// Auth returns an HTTP middleware that validates Okta tokens or service API keys.
func (m *AuthMiddleware) Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract bearer token from Authorization header
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			writeAuthError(w, "missing authorization header")
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			writeAuthError(w, "invalid token format")
			return
		}
		token := parts[1]

		// Try service auth first (if configured)
		if m.serviceAuth != nil && m.serviceAuth.IsServiceToken(token) {
			m.handleServiceAuth(w, r, next, token)
			return
		}

		// Fall through to JWT auth
		m.handleJWTAuth(w, r, next, token)
	})
}

// handleServiceAuth authenticates a service API key and impersonates the target user.
func (m *AuthMiddleware) handleServiceAuth(w http.ResponseWriter, r *http.Request, next http.Handler, token string) {
	onBehalfOf := r.Header.Get("X-On-Behalf-Of")

	user, serviceName, err := m.serviceAuth.Authenticate(token, onBehalfOf)
	if err != nil {
		log.Warn().Err(err).Str("service", serviceName).Str("on_behalf_of", onBehalfOf).Msg("Service auth failed")
		writeAuthError(w, "service authentication failed")
		return
	}

	// Apply admin headers (service-impersonated users can use admin mode if they are admins)
	if err := applyAdminHeaders(r, user); err != nil {
		writeForbiddenError(w, err.Error())
		return
	}

	log.Info().
		Str("service", serviceName).
		Str("on_behalf_of", user.Email).
		Str("subject", user.Subject).
		Strs("groups", user.Groups).
		Msg("Service authenticated (impersonation)")

	ctx := authctx.WithUser(r.Context(), user)
	next.ServeHTTP(w, r.WithContext(ctx))
}

// handleJWTAuth validates an OIDC JWT access token and ID token.
func (m *AuthMiddleware) handleJWTAuth(w http.ResponseWriter, r *http.Request, next http.Handler, accessToken string) {
	// Extract ID token from X-ID-Token header
	idToken := r.Header.Get("X-Id-Token")
	if idToken == "" {
		writeAuthError(w, "missing id token header")
		return
	}

	var (
		accessClaims map[string]interface{}
		idClaims     map[string]interface{}
		providerName string
	)

	validated := false
	for _, provider := range m.providers {
		accessTok, err := provider.accessVerifier.Verify(r.Context(), accessToken)
		if err != nil {
			continue
		}
		idTok, err := provider.idVerifier.Verify(r.Context(), idToken)
		if err != nil {
			continue
		}

		accessClaims = map[string]interface{}{}
		if err := accessTok.Claims(&accessClaims); err != nil {
			continue
		}
		idClaims = map[string]interface{}{}
		if err := idTok.Claims(&idClaims); err != nil {
			continue
		}

		providerName = provider.name
		validated = true
		break
	}

	if !validated {
		log.Debug().Msg("OIDC token validation failed for all configured providers")
		writeAuthError(w, "token validation failed")
		return
	}

	// Extract user information
	user := &User{
		Subject: getStringClaim(accessClaims, "sub"),
		Email:   getStringClaim(idClaims, "email"),
		Name:    getStringClaim(idClaims, "name"),
		Groups:  getStringSliceClaim(idClaims, "groups"),
	}

	// Fallback: derive name from email if not in token
	if user.Name == "" && user.Email != "" {
		user.Name = nameFromEmail(user.Email)
	}

	// Apply RBAC mode headers and validate admin privileges
	if err := applyAdminHeaders(r, user); err != nil {
		writeForbiddenError(w, err.Error())
		return
	}

	log.Debug().
		Str("provider", providerName).
		Str("subject", user.Subject).
		Str("email", user.Email).
		Str("name", user.Name).
		Strs("groups", user.Groups).
		Msg("User authenticated")

	// Add user to context
	ctx := authctx.WithUser(r.Context(), user)
	next.ServeHTTP(w, r.WithContext(ctx))
}

// GetUserFromContext retrieves the authenticated user from the request context
// Returns nil if no user is found in the context.
func GetUserFromContext(ctx context.Context) *User {
	return authctx.FromContext(ctx)
}

// applyAdminHeaders reads X-Admin-Mode and X-Assume-Role headers from the request,
// applies them to the user struct, and validates that only admin users can use them.
// Returns an error if a non-admin user attempts to use admin headers.
func applyAdminHeaders(r *http.Request, user *User) error {
	if r.Header.Get("X-Admin-Mode") == "true" {
		user.AdminMode = true
	}
	if assumeRole := r.Header.Get("X-Assume-Role"); assumeRole != "" {
		user.AssumeRole = assumeRole
	}

	// MaxEffectiveAdminTier folds in the credential cap, so a service key capped
	// at "none" is refused admin mode even when the impersonated identity holds a
	// genuine admin role.
	if (user.AdminMode || user.AssumeRole != "") && user.MaxEffectiveAdminTier() == rbac.AdminTierNone {
		log.Warn().
			Bool("audit", true).
			Bool("admin_mode_denied", true).
			Str("user", user.Email).
			Str("impersonated_by", user.ImpersonatedBy).
			Str("path", r.URL.Path).
			Msg("admin mode denied: caller lacks admin role or credential forbids it")
		return errors.New("admin mode and assume-role require admin privileges")
	}

	// A caller may only assume a role whose admin tier does not exceed their
	// own real capability. Without this, X-Assume-Role would let a lower-tier
	// admin (e.g. read-tier role_ja_platform_devops) assume a higher-tier
	// role (role_ja_admin) and, in admin mode, recover the full
	// cross-project access the tier split removed. The tier is a property of
	// the real identity; assume-role only narrows scope, it must never widen it.
	//
	// The bound is the CAPPED tier: otherwise a capped service key could assume a
	// full-tier role and recover exactly the privilege the cap removed.
	if user.AssumeRole != "" && rbac.AdminTierOf(user.AssumeRole) > user.MaxEffectiveAdminTier() {
		log.Warn().
			Bool("audit", true).
			Bool("admin_mode_denied", true).
			Str("user", user.Email).
			Str("assume_role", user.AssumeRole).
			Str("path", r.URL.Path).
			Msg("assume-role denied: assumed role exceeds caller admin tier")
		return errors.New("assumed role exceeds caller's admin tier")
	}

	// The tier bound above is not sufficient on its own: AdminTierOf is None for
	// every ordinary project role, so any such role clears it. Because the
	// authorization layer substitutes the assumed role wholesale
	// (AuthorizationService.resolveRoles), assuming a role the caller does not
	// hold would hand over that role's write/secrets access — a widening, which
	// assume-role must never be.
	//
	// Full-tier callers are exempt: in admin mode they already hold every
	// cross-project permission, so assuming any role is a narrowing for them and
	// the "inspect as this role" capability is preserved.
	if user.AssumeRole != "" && user.MaxEffectiveAdminTier() < rbac.AdminTierFull &&
		!slices.Contains(user.Groups, user.AssumeRole) {
		log.Warn().
			Bool("audit", true).
			Bool("admin_mode_denied", true).
			Str("user", user.Email).
			Str("impersonated_by", user.ImpersonatedBy).
			Str("assume_role", user.AssumeRole).
			Str("path", r.URL.Path).
			Msg("assume-role denied: caller does not hold the assumed role")
		return errors.New("assumed role must be one the caller holds")
	}
	return nil
}

// writeForbiddenError writes a JSON error response for authorization failures with HTTP 403 Forbidden status.
func writeForbiddenError(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":   "forbidden",
		"message": message,
	})
}

// writeAuthError writes a JSON error response for authentication failures with HTTP 401 Unauthorized status.
func writeAuthError(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":   "unauthorized",
		"message": message,
	})
}

// getStringClaim safely extracts a string claim from the claims map.
func getStringClaim(claims map[string]interface{}, key string) string {
	if val, ok := claims[key]; ok {
		if str, ok := val.(string); ok {
			return str
		}
	}
	return ""
}

// getStringSliceClaim safely extracts a string slice claim from the claims map.
func getStringSliceClaim(claims map[string]interface{}, key string) []string {
	if val, ok := claims[key]; ok {
		switch v := val.(type) {
		case []string:
			return v
		case []interface{}:
			result := make([]string, 0, len(v))
			for _, item := range v {
				if str, ok := item.(string); ok {
					result = append(result, str)
				}
			}
			return result
		}
	}
	return nil
}

// nameFromEmail derives a display name from an email address.
// This is a best-effort fallback when the provider "name" claim is absent.
// Examples: "advancetechie@justadvancetechnology.io" -> "Advancetechie", "jdoe@justadvancetechnology.io" -> "Jdoe".
func nameFromEmail(email string) string {
	// Extract local part
	local, _, found := strings.Cut(email, "@")
	if !found {
		return email
	}

	// Strip + aliases
	local, _, _ = strings.Cut(local, "+")

	// Split on . or _
	var parts []string
	for _, sep := range []string{".", "_"} {
		if strings.Contains(local, sep) {
			parts = strings.Split(local, sep)
			break
		}
	}
	if parts == nil {
		parts = []string{local}
	}

	// Title case each part
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}

	return strings.Join(parts, " ")
}
