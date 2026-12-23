package http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
}

func (w *deadlineRecorder) SetReadDeadline(at time.Time) error {
	w.deadlines = append(w.deadlines, at)
	return nil
}
func TestHookDeadline(t *testing.T) {
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	start := time.Now()
	_, err := receiveHook(w, httptest.NewRequest("POST", "/", strings.NewReader("data")), 10)
	if err != nil || len(w.deadlines) != 2 || w.deadlines[0].Before(start.Add(30*time.Second)) || w.deadlines[0].After(time.Now().Add(30*time.Second)) || !w.deadlines[1].IsZero() {
		t.Fatalf("deadlines: %v, %v", w.deadlines, err)
	}
}
