package middleware

import (
	"log/slog"
	"net/http"

	"adewah-portfolio/backend/handlers"
)

func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recover() != nil {
					logger.Error("recovered from HTTP handler panic", "path", r.URL.Path)
					handlers.WriteError(w, http.StatusInternalServerError, "internal_error", "An unexpected server error occurred.")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
