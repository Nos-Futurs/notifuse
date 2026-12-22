package middleware

import (
	"net/http"

	"github.com/google/uuid"
)

// WithRequestID runs before tracing, preflight and error handlers so the
// caller and the server can correlate even an unsuccessful request.
func WithRequestID(next http.Handler) http.Handler {
	const key = "X-Request-ID"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.Header.Values(key)
		id := ""
		if len(values) == 1 && len(values[0]) <= 128 {
			id = values[0]
			for i := 0; i < len(id); i++ {
				if id[i] < 33 || id[i] > 126 || id[i] == ',' {
					id = ""
					break
				}
			}
		}
		if id == "" {
			id = uuid.NewString()
			r.Header.Set(key, id)
		}
		w.Header().Set(key, id)
		next.ServeHTTP(w, r)
	})
}
