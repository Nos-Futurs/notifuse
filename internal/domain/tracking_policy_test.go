package domain

import (
	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
	"strings"
	"testing"
)

func TestTrackingChannels(t *testing.T) {
	for _, c := range []struct{ opens, clicks, unknown bool }{{true, true, false}, {false, true, false}, {true, false, false}, {false, false, false}, {true, true, true}} {
		p := EmailTrackingSettings{OpensEnabled: c.opens, ClicksEnabled: c.clicks, UnknownConsent: "track"}
		if c.unknown {
			p.UnknownConsent = "no_track"
		}
		cfg := notifuse_mjml.TrackingSettings{EnableTracking: true, Endpoint: "https://mail.example", UTMSource: "email", IdentifyToken: "private", IdentifyAllowedHosts: []string{"shop.example"}}
		BatchTracking(p.ForBatch(t.Context())).Restrict(&cfg)
		html, err := notifuse_mjml.TrackLinks(`<a href="https://shop.example/shop">Shop</a>`, cfg)
		if err != nil || strings.Contains(html, "/t/") != (c.opens && !c.unknown) || strings.Contains(html, "/r/") != (c.clicks && !c.unknown) || strings.Contains(html, "nf_id=private") {
			t.Fatalf("%+v %v %s", c, err, html)
		}
	}
}
