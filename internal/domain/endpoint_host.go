package domain

import (
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

// EndpointHost returns the routing key. URL paths, ports and the DNS root
// marker do not make a domain available to a second tenant.
func EndpointHost(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	invalid := InvalidInput{Cause: fmt.Errorf("invalid custom endpoint URL")}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") {
		return "", invalid
	}
	if port := u.Port(); port != "" {
		n, e := strconv.ParseUint(port, 10, 16)
		if e != nil || n == 0 {
			return "", invalid
		}
	}
	host := u.Hostname()
	if addr, e := netip.ParseAddr(host); e == nil && addr.Zone() == "" {
		return addr.Unmap().String(), nil
	}
	ascii, e := idna.Lookup.ToASCII(host)
	ascii = strings.TrimSuffix(strings.ToLower(ascii), ".")
	if e != nil || ascii == "" || strings.HasPrefix(ascii, ".") || strings.HasSuffix(ascii, ".") || strings.Contains(ascii, "..") || len(ascii) > 253 {
		return "", invalid
	}
	return ascii, nil
}
func (s WorkspaceSettings) RoutingHost() (string, error) {
	if s.CustomEndpointURL == nil {
		return "", nil
	}
	return EndpointHost(*s.CustomEndpointURL)
}
