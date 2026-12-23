package service

import (
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
	"net/url"
	"strings"
)

func previewLinks(req domain.CompileTemplateRequest) {
	d := req.TemplateData
	field := func(section, key string) string {
		var obj map[string]any
		switch v := d[section].(type) {
		case map[string]any:
			obj = v
		case domain.MapOfAny:
			obj = v
		case notifuse_mjml.MapOfAny:
			obj = v
		}
		s, _ := obj[key].(string)
		return s
	}
	email := field("contact", "email")
	if email == "" {
		return
	}
	base := strings.TrimRight(field("workspace", "base_url"), "/")
	if base == "" {
		base = strings.TrimRight(req.TrackingSettings.Endpoint, "/")
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return
	}
	for key, action := range map[string]string{"notification_center_url": "", "tracking_preferences_url": "tracking", "tracking_optout_url": "tracking_optout", "unsubscribe_url": "unsubscribe", "confirm_subscription_url": "confirm"} {
		if prev, _ := d[key].(string); prev != "" {
			// Keep custom links and signed links from historical messages intact.
			old, e := url.Parse(prev)
			if e != nil || old.Path != "/notification-center" || old.Query().Get("email_hmac") != "abc123" {
				continue
			}
		}
		q := url.Values{"email": {email}, "wid": {req.WorkspaceID}, "mid": {"preview"}, "email_hmac": {"abc123"}}
		if action != "" {
			q.Set("action", action)
		}
		if action == "unsubscribe" || action == "confirm" {
			q.Set("lid", field("list", "id"))
			q.Set("lname", field("list", "name"))
		}
		d[key] = u.JoinPath("notification-center").String() + "?" + q.Encode()
	}
}
