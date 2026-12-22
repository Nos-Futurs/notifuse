package notifuse_mjml

import (
	"net/url"
	"strings"
)

// CleanLink removes formatting that browsers discard when following a link.
func CleanLink(raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.ContainsAny(raw, "\n\r\t") {
		return raw
	}
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, raw)
}

// ParseLink tolerates literal percent signs in paths. Never serialize this
// validation copy into the outgoing URL or reporting key.
func ParseLink(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err == nil || !strings.Contains(raw, "%") {
		return parsed, err
	}
	return url.Parse(strings.ReplaceAll(raw, "%", "%25"))
}
