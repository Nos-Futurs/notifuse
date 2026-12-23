package domain

import (
	"github.com/google/uuid"
	"testing"
	"time"
)

func TestWebActionStorage(t *testing.T) {
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	goal := WebTrackAction{Type: WebActionTypeGoal, Name: "sale", Timestamp: now.UnixMilli(), PageNumber: 1, Value: 49.9}
	tiny, broken, page := goal, goal, goal
	tiny.Value = 1e-100
	broken.Properties = map[string]string{"label": "\x00"}
	page.Type = WebActionTypePageview
	page.Path = "/\x00"
	p := WebTrackPayload{WorkspaceID: "test", SessionID: id.String(), UpdatedAt: now.UnixMilli(), Actions: []WebTrackAction{tiny, page, broken, goal}}
	if err := p.Validate(now); err != nil || len(p.Actions) != 1 || p.Actions[0].Value != 49.9 {
		t.Fatalf("%v %#v", err, p.Actions)
	}
}
