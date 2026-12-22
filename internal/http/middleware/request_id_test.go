package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestRequestIDs(t *testing.T) {
	for _, method := range []string{"OPTIONS", "POST"} {
		for _, v := range [][]string{nil, {"trace/4:9"}, {"a", "b"}, {"bad\nvalue"}, {strings.Repeat("x", 129)}} {
			req := httptest.NewRequest(method, "/", nil)
			for _, id := range v {
				req.Header.Add("X-Request-ID", id)
			}
			w := httptest.NewRecorder()
			WithRequestID(CORSMiddleware(http.NotFoundHandler())).ServeHTTP(w, req)
			id := w.Header().Get("X-Request-ID")
			require.Equal(t, []string{id}, req.Header.Values("X-Request-ID"))
			if len(v) == 1 && v[0] == "trace/4:9" {
				require.Equal(t, v[0], id)
			} else {
				require.NoError(t, uuid.Validate(id))
			}
			require.Contains(t, w.Header().Get("Access-Control-Expose-Headers"), "X-Request-ID")
		}
	}
}
