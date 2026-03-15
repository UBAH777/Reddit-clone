package middleware

import (
	"context"
	"net/http"
	"redditclone/internal/logger"
)

func LoggerMiddleware(log logger.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := r.Header.Get("X-Request-ID")
			reqLogger := log.With("request_id", requestID)
			ctx := context.WithValue(r.Context(), "logger", reqLogger)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
