package service

import (
	"net/http"
	"testing"
	"time"

	"github.com/Notifuse/notifuse/pkg/safehttpclient"
	"github.com/stretchr/testify/require"
)

func TestWebhookDestinations(t *testing.T) {
	for _, raw := range []string{"http://localhost./", "https://10.2.3.4", "https://[::1]/", "http://169.254.169.254", "http://[::ffff:127.0.0.1]", "http://app.internal", "https://name:password@example.org"} {
		require.Error(t, validateURL(raw))
	}
	require.NoError(t, validateURL("https://example.org/hook?key=x"))
	c := NewWebhookClient(time.Second)
	_, err := c.Get("http://127.0.0.1/")
	require.ErrorIs(t, err, safehttpclient.ErrPrivateIP)
	require.Error(t, c.CheckRedirect(&http.Request{}, nil))
}
