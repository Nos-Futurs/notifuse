package service

import (
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"testing"
)

type captchaTransport func(*http.Request) (*http.Response, error)

func (f captchaTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCaptchaValidation(t *testing.T) {
	ws := domain.Workspace{ID: "test", Settings: domain.WorkspaceSettings{SecretKey: strings.Repeat("x", 32)}}
	require.Equal(t, "<body></body>", protectSignup("<body></body>", &ws))
	input := &domain.CaptchaInput{CaptchaConfig: domain.CaptchaConfig{Enabled: true, SiteKey: "site"}}
	require.Error(t, ws.Settings.SetCaptcha(input))
	input.Secret = "private-test"
	require.NoError(t, ws.Settings.SetCaptcha(input))
	input.Secret = ""
	require.NoError(t, ws.Settings.SetCaptcha(input))
	require.Contains(t, protectSignup("<body></body>", &ws), `data-sitekey="site"`)
	require.NotContains(t, protectSignup("<body></body>", &ws), "private-test")
	for _, tt := range []struct {
		body   string
		status int
		ok     bool
	}{
		{`{"success":true,"action":"subscribe"}`, 200, true},
		{`{"success":true,"action":"login"}`, 200, false},
		{`{"success":false,"action":"subscribe"}`, 200, false},
		{`{"success":true,"action":"subscribe"}`, 500, false},
		{"invalid", 200, false},
	} {
		client := &http.Client{Transport: captchaTransport(func(req *http.Request) (*http.Response, error) {
			require.Equal(t, "https://challenges.cloudflare.com/turnstile/v0/siteverify", req.URL.String())
			require.Equal(t, "private-test", req.FormValue("secret"))
			require.Equal(t, "test-token", req.FormValue("response"))
			return &http.Response{StatusCode: tt.status, Body: io.NopCloser(strings.NewReader(tt.body))}, nil
		})}
		require.Equal(t, tt.ok, captchaVerified(t.Context(), ws.Settings, "test-token", client))
	}
}
