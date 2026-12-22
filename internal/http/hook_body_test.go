package http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHookBudget(t *testing.T) {
	for _, size := range []int{0, 7, 8, 9, 4096} {
		for _, stream := range []bool{true, false} {
			raw := strings.Repeat("x", size)
			r := httptest.NewRequest("POST", "/", strings.NewReader(raw))
			if stream {
				r.ContentLength = -1
			}
			got, err := receiveHook(httptest.NewRecorder(), r, 8)
			var excess *http.MaxBytesError
			if size > 8 {
				if !errors.As(err, &excess) || excess.Limit != 8 {
					t.Fatalf("expected size rejection for %d bytes: %v", size, err)
				}
			} else if err != nil || string(got) != raw {
				t.Fatalf("unexpected read for %d bytes: %v", size, err)
			}
		}
	}
}
func TestOversizeWebhookStatus(t *testing.T) {
	for _, size := range []int64{1 << 20, 10 << 20} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(""))
		r.ContentLength = size + 1
		w := httptest.NewRecorder()
		if _, ok := acceptHook(w, r, size, nil); ok || w.Code != 413 {
			t.Fatalf("expected 413, got %d", w.Code)
		}
	}
}
