package domain

import (
	"context"
	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
)

type EmailTrackingSettings struct {
	OpensEnabled   bool   `json:"opens_enabled"`
	ClicksEnabled  bool   `json:"clicks_enabled"`
	UnknownConsent string `json:"unknown_consent"`
}

type mailPolicyKey struct{}

func (p *EmailTrackingSettings) ForBatch(ctx context.Context) context.Context {
	if p == nil {
		return ctx
	}
	return context.WithValue(ctx, mailPolicyKey{}, p)
}
func BatchTracking(ctx context.Context) *EmailTrackingSettings {
	p, _ := ctx.Value(mailPolicyKey{}).(*EmailTrackingSettings)
	return p
}

// Restrict never turns on tracking that the caller has already suppressed.

func (p *EmailTrackingSettings) Restrict(t *notifuse_mjml.TrackingSettings) {
	p.ApplyChoices(t, "", "")
}
func (p *EmailTrackingSettings) ForContact(t *notifuse_mjml.TrackingSettings, c *Contact) {
	if c == nil {
		p.Restrict(t)
		return
	}
	p.ApplyChoices(t, NullableStringValue(c.TrackingOpensConsent), NullableStringValue(c.TrackingClicksConsent))
}
func (p *EmailTrackingSettings) ForRecipient(t *notifuse_mjml.TrackingSettings, data map[string]interface{}) {
	var fields map[string]interface{}
	switch c := data["contact"].(type) {
	case MapOfAny:
		fields = c
	case map[string]interface{}:
		fields = c
	}
	opens, _ := fields["tracking_opens_consent"].(string)
	clicks, _ := fields["tracking_clicks_consent"].(string)
	p.ApplyChoices(t, opens, clicks)
}
func (p *EmailTrackingSettings) ApplyChoices(t *notifuse_mjml.TrackingSettings, opens, clicks string) {
	deny := func(choice string) bool {
		return choice == "denied" || choice != "granted" && p != nil && p.UnknownConsent == "no_track"
	}
	t.SuppressOpen = t.SuppressOpen || deny(opens) || p != nil && !p.OpensEnabled
	t.SuppressClick = t.SuppressClick || deny(clicks) || p != nil && !p.ClicksEnabled
	if t.SuppressClick {
		t.IdentifyToken = ""
	}
}

// TrackingCoverage captures the send-time decision. Legacy queue entries and
// history rows predate per-channel preferences and count towards both rates.
type TrackingCoverage struct {
	Opens  bool `json:"opens"`
	Clicks bool `json:"clicks"`
}

func Coverage(t notifuse_mjml.TrackingSettings) *TrackingCoverage {
	enabled := t.EnableTracking && t.TrackingMode != notifuse_mjml.TrackingModeCampaign && t.TrackingMode != notifuse_mjml.TrackingModeDisabled
	return &TrackingCoverage{Opens: enabled && !t.SuppressOpen, Clicks: enabled && !t.SuppressClick}
}
func (m *MessageHistoryStatusSum) Rates() (opens, clicks float64) {
	if m.TrackedOpens > 0 {
		opens = float64(m.TotalOpened) / float64(m.TrackedOpens)
	}
	if m.TrackedClicks > 0 {
		clicks = float64(m.TotalClicked) / float64(m.TrackedClicks)
	}
	return
}
