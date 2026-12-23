package http

import (
	"fmt"
	"github.com/Notifuse/notifuse/internal/domain"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvalidEmailStatus(t *testing.T) {
	w := httptest.NewRecorder()
	err := fmt.Errorf("private provider context: %w", domain.RenderFailure("invalid integer"))
	if !writeServiceError(w, err, "denied") || w.Code != 422 || !strings.Contains(w.Body.String(), "invalid integer") || strings.Contains(w.Body.String(), "private provider") {
		t.Fatalf("render refusal %d %s", w.Code, w.Body.String())
	}
}
