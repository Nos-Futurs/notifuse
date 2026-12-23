package http

import (
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestReportableLink(t *testing.T) {
	h := &EmailHandler{apiEndpoint: "https://[::1]:4000"}
	r := httptest.NewRequest("GET", "http://backend:80/", nil)
	r.Header.Set("X-Forwarded-Host", "public.example:443, proxy")
	r.Header.Set("Forwarded", `for=192.0.2.1; Host="legacy.example:8080"`)
	for _, host := range []string{"backend", "[0:0:0:0:0:0:0:1]", "PUBLIC.example.", "legacy.example:1234"} {
		require.Empty(t, h.reportableLink(r, nil, "https://"+host+"/notification-center?email=test@example.com"))
	}
	outside := "https://legacy.example.org/post"
	require.Equal(t, outside, h.reportableLink(r, nil, outside))
	for _, tc := range []struct {
		base, target string
		status       int
	}{{"https://public.example", "https://public.example./page", 303}, {"https://[::1]", "https://[0:0:0:0:0:0:0:1]/", 303}, {"https://api.example", "https://legacy.example/page", 200}} {
		h.apiEndpoint = tc.base
		w := httptest.NewRecorder()
		h.followLink(w, r, tc.target, false, nil)
		require.Equal(t, tc.status, w.Code)
	}
}
