package middleware

import (
	"net/http"
	"runtime/debug"

	"github.com/rs/zerolog/log"
)

// Recovery recovers from panics and returns a 500 Internal Server Error.
func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { //nolint:contextcheck // panic recovery in a defer, after the handler that owned the context has unwound
			if err := recover(); err != nil {
				// Log panic with structured fields
				event := log.Error()

				// Add request ID if available
				if requestID := GetRequestID(r.Context()); requestID != "" {
					event = event.Str("request_id", requestID)
				}

				event.
					Interface("panic", err).
					Str("stack", string(debug.Stack())).
					Msg("Panic recovered")

				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
