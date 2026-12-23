package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTemplateSize(t *testing.T) {
	h := &TemplateHandler{}
	for _, handle := range []http.HandlerFunc{h.handleCreate, h.handleCompile, h.handleUpdate, h.handleDelete} {
		for _, tc := range []struct {
			body string
			code int
		}{{"{}" + strings.Repeat(" ", 1<<20), 413}, {"{}{}", 400}, {"{" + strings.Repeat(" ", (1<<20)-1), 400}} {
			r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			r.ContentLength = -1
			w := httptest.NewRecorder()
			handle(w, r)
			if w.Code != tc.code {
				t.Fatalf("expected %d, received %d", tc.code, w.Code)
			}
		}
	}
}
