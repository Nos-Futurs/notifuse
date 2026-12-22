package middleware

import (
	"net/http"
	"os"
	"strings"
)

// CORSMiddleware handles CORS headers for all requests
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed := strings.TrimSpace(os.Getenv("CORS_ALLOW_ORIGIN"))
		if allowed == "" || allowed == "*" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		} else {
			w.Header().Add("Vary", "Origin")
			origin := r.Header.Get("Origin")
			for _, item := range strings.Split(allowed, ",") {
				value := strings.TrimSpace(item)
				if value == "" || value == "*" {
					continue
				}
				if value == origin || (origin == "" && value == allowed) {
					w.Header().Set("Access-Control-Allow-Origin", value)
					break
				}
			}
		}

		// Allow specific HTTP methods
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")

		// Allow specific headers
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Content-Type, Content-Length, Accept-Encoding, Authorization, X-Request-ID")

		w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")

		// Allow credentials
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		// Handle preflight requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
