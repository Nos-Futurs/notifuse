package service

import (
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
	"github.com/stretchr/testify/require"
	"net/url"
	"testing"
)

func TestPreviewLinks(t *testing.T) {
	data := notifuse_mjml.MapOfAny{"workspace": domain.MapOfAny{"base_url": "https://news.example.org/"}, "contact": map[string]any{"email": "a+b@example.org"}, "list": map[string]any{"id": "news", "name": "A&B"}, "unsubscribe_url": "https://old.example.org/notification-center?email=old&email_hmac=abc123", "confirm_subscription_url": "https://custom.example.org"}
	previewLinks(domain.CompileTemplateRequest{WorkspaceID: "test", TemplateData: data})
	for _, k := range []string{"notification_center_url", "tracking_preferences_url", "tracking_optout_url", "unsubscribe_url"} {
		u, e := url.Parse(data[k].(string))
		require.NoError(t, e)
		require.Equal(t, "news.example.org", u.Host)
		require.Equal(t, "a+b@example.org", u.Query().Get("email"))
		require.Equal(t, "preview", u.Query().Get("mid"))
		if k == "unsubscribe_url" {
			require.Equal(t, "A&B", u.Query().Get("lname"))
		}
	}
	require.Equal(t, "https://custom.example.org", data["confirm_subscription_url"])
}
