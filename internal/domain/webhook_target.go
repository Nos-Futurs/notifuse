package domain

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/Notifuse/notifuse/pkg/safehttpclient"
)

// CheckWebhookTarget checks literal destinations at save time. The delivery
// client checks resolved IPs again on every new connection.
func CheckWebhookTarget(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("URL must use http or https scheme")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return fmt.Errorf("URL must have a host")
	}
	if u.User != nil || strings.Contains(host, "%") {
		return fmt.Errorf("invalid webhook authority")
	}
	if ip := net.ParseIP(host); ip != nil {
		if safehttpclient.IsPrivateIP(ip) {
			return safehttpclient.ErrPrivateIP
		}
		return nil
	}
	if err := validateHostname(host); err != nil {
		return err
	}
	return validateInternalDomains(host)
}
