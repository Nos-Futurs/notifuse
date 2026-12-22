package notifuse_mjml

import (
	"strings"
	"testing"
)

func TestReaderActions(t *testing.T) {
	cfg := TrackingSettings{Endpoint: "https://mail.example.org/sub", EnableTracking: true, UTMSource: "campaign", MessageID: "test", WorkspaceID: "team"}
	for path, keep := range map[string]bool{
		"/notification-center?email=test%40example.org&amp;action=confirm": true,
		"/unsubscribe-oneclick?wid=team":                                   true,
		"/v/mQ7_2-Z":                                                       true,
		"/v/a/b":                                                           false,
		"/v/..":                                                            false,
		"/notification-center/news":                                        false,
		"/news?next=/notification-center":                                  false,
		"domain/notification-center":                                       false,
	} {
		testLink := func(href string, want bool) {
			html := `<a href="` + href + `">Read</a>`
			out, err := TrackLinks(html, cfg)
			if err != nil || (strings.HasPrefix(out, html)) != want {
				t.Errorf("%s: kept=%t error=%v", href, strings.HasPrefix(out, html), err)
			}
		}
		testLink(cfg.Endpoint+path, keep)
		testLink("https://external.org/sub"+path, false)
	}
}

func TestCampaignOnly(t *testing.T) {
	cfg := TrackingSettings{EnableTracking: true, Endpoint: "https://mail.example.org", UTMSource: "email", IdentifyToken: "private", IdentifyAllowedHosts: []string{"shop.example.org"}, TrackingMode: TrackingModeCampaign}
	html, err := TrackLinks("<a href=\" https://shop.example.org/50%o\nff  \">Sale</a>", cfg)
	if err != nil || html != `<a href="https://shop.example.org/50%off?utm_source=email">Sale</a>` {
		t.Fatalf("%v %s", err, html)
	}
	cfg.TrackingMode = ""
	if got := cfg.applyIdentityParam("https://shop.example.org/50%off"); !strings.Contains(got, "nf_id=private") {
		t.Fatal(got)
	}
	for _, href := range []string{" mailto:test@example.org", " tel:12345"} {
		out, err := TrackLinks(`<a href="`+href+`">Contact</a>`, cfg)
		if err != nil || strings.Contains(out, "/r/") {
			t.Fatal(out)
		}
	}
}
