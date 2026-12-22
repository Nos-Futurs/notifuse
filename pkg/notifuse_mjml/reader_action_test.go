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
