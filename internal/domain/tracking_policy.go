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
	if p == nil {
		return
	}
	t.SuppressOpen = t.SuppressOpen || !p.OpensEnabled || p.UnknownConsent == "no_track"
	t.SuppressClick = t.SuppressClick || !p.ClicksEnabled || p.UnknownConsent == "no_track"
	if t.SuppressClick {
		t.IdentifyToken = ""
	}
}
