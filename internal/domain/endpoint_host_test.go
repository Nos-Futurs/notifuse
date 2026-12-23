package domain

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestEndpointHost(t *testing.T) {
	for endpoint, want := range map[string]string{
		"https://BOOKS.Example.org.:9443/a?b=c": "books.example.org",
		"http://bücher.example":                 "xn--bcher-kva.example",
		"https://[::1]:8080":                    "::1",
	} {
		host, err := EndpointHost(endpoint)
		require.NoError(t, err)
		require.Equal(t, want, host)
	}
	for _, raw := range []string{"https://", "https://user@a.example", "ftp://test", "https://a.example:65536", "https://a..example", "https://a.example:", "http://.", "https://a.example.."} {
		_, err := EndpointHost(raw)
		require.Error(t, err, raw)
	}
}
