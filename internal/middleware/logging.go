package middleware

import (
	"net/http"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
)

// responseWriter wraps http.ResponseWriter to capture the status code.
type responseWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (rw *responseWriter) WriteHeader(status int) {
	if !rw.wrote {
		rw.status = status
		rw.wrote = true
		rw.ResponseWriter.WriteHeader(status)
	}
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	if !rw.wrote {
		rw.WriteHeader(http.StatusOK)
	}
	return rw.ResponseWriter.Write(b)
}

// Flush implements http.Flusher so SSE streaming works through the logging middleware.
func (rw *responseWriter) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Logging logs HTTP requests with method, path, status code, and duration using zerolog.
// After the request completes it also writes: client_type, user (if authenticated),
// cluster, project_id, and provider from query params.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		rw := &responseWriter{
			ResponseWriter: w,
			status:         http.StatusOK,
		}

		// Install a user holder so we can record the authenticated user even
		// though the inner Auth middleware sets it via r.WithContext, whose
		// child context never propagates back up to this outer frame. The
		// holder is a shared pointer, so its mutation is visible after next.
		ctx, userHolder := authctx.WithUserHolder(r.Context())
		r = r.WithContext(ctx)

		next.ServeHTTP(rw, r)

		duration := time.Since(start)

		// Health checks are noisy — log at debug level
		event := log.Info()
		if r.URL.Path == "/health" {
			event = log.Debug()
		}

		if requestID := GetRequestID(r.Context()); requestID != "" { //nolint:contextcheck // reads the request's own context; contextcheck misreads the accessor as a new context
			event = event.Str("request_id", requestID)
		}

		event = event.Str("client_type", clientTypeFromRequest(r))

		user := userHolder.User()
		if user == nil {
			// Fallback for a user already present on the request context when
			// Logging ran (e.g. tests). In the live chain Auth is inner, so the
			// holder is the source of truth for authenticated requests.
			user = GetUserFromContext(r.Context()) //nolint:contextcheck // reads the request's own context; contextcheck misreads the accessor as a new context
		}
		if user != nil && user.Email != "" {
			event = event.Str("user", user.Email)
		}

		event = event.
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Str("remote_addr", r.RemoteAddr).
			Int("status", rw.status).
			Dur("duration", duration).
			Str("cluster", r.URL.Query().Get("cluster")).
			Str("project_id", r.URL.Query().Get("project_id")).
			Str("environment", r.URL.Query().Get("environment")).
			Str("secret_path", r.URL.Query().Get("secret_path")).
			Str("secret_name", r.URL.Query().Get("name")).
			Str("provider", r.URL.Query().Get("provider"))

		msg := "HTTP request"
		if user != nil {
			// admin_tier is the tier actually in force (after any credential cap).
			// When a cap lowered it, record the identity's own tier too so an
			// auditor can see the cap took effect.
			effectiveTier := user.MaxEffectiveAdminTier()
			identityTier := rbac.MaxAdminTier(user.Groups)
			event = event.
				Bool("admin_mode", user.AdminMode).
				Str("admin_tier", effectiveTier.String())
			if effectiveTier != identityTier {
				event = event.Str("identity_admin_tier", identityTier.String())
			}
			if user.AssumeRole != "" {
				event = event.Str("assume_role", user.AssumeRole)
			}
			if user.ImpersonatedBy != "" {
				event = event.Str("impersonated_by", user.ImpersonatedBy)
			}
			if user.AdminMode {
				event = event.Bool("audit", true)
				msg = "admin mode request"
			}
		}

		event.Msg(msg)
	})
}
