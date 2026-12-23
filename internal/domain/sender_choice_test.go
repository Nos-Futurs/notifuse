package domain

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestSenderChoice(t *testing.T) {
	p := &EmailProvider{Senders: []EmailSender{{ID: "a", IsDefault: true}, {ID: "b"}}}
	s, e := p.SenderFor("b", "a")
	require.NoError(t, e)
	require.Equal(t, "b", s.ID)
	s, e = p.SenderFor("removed", "a")
	require.ErrorIs(t, e, ErrSenderUnavailable)
	require.Nil(t, s)
	b := Broadcast{TestSettings: BroadcastTestSettings{Variations: []BroadcastVariation{{TemplateID: "first", SenderID: "b"}, {TemplateID: "second", SenderID: "removed"}}}}
	require.ErrorIs(t, b.CheckSenders(p, false), ErrSenderUnavailable)
	winner := "first"
	b.WinningTemplate = &winner
	require.NoError(t, b.CheckSenders(p, true))
	p.Senders = p.Senders[:1]
	require.ErrorIs(t, b.CheckSenders(p, true), ErrSenderUnavailable)
	now := time.Now()
	b.CompletedAt = &now
	require.NoError(t, b.CheckSenders(p, true))
	require.False(t, EmailOptions{SenderID: "b"}.IsEmpty())
}
func TestDescriptionPatch(t *testing.T) {
	for body, want := range map[string]bool{`{}`: false, `{"description":null}`: false, `{"description":""}`: true, `{"description":"yes"}`: true} {
		var patch TransactionalNotificationUpdateParams
		require.NoError(t, json.Unmarshal([]byte(body), &patch))
		require.Equal(t, want, patch.DescriptionSpecified())
	}
}
