package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Branding is public. Do not put credentials in the asset URLs.
type Branding struct {
	Name       string `json:"branding_name"`
	Logo       string `json:"branding_logo_url"`
	Icon       string `json:"branding_icon_url"`
	Background string `json:"branding_background_url"`
	HideHelp   bool   `json:"branding_hide_help_menu"`
}

func (b *Branding) Validate() error {
	b.Name = strings.TrimSpace(b.Name)
	if utf8.RuneCountInString(b.Name) > 80 || strings.IndexFunc(b.Name, unicode.IsControl) >= 0 {
		return fmt.Errorf("use a single line of up to 80 characters for the instance name")
	}
	for _, p := range []*string{&b.Logo, &b.Icon, &b.Background} {
		*p = strings.TrimSpace(*p)
		if *p == "" {
			continue
		}
		u, err := url.Parse(*p)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(*p) > 2048 || strings.ContainsAny(*p, `\"<>`) {
			return fmt.Errorf("branding images require HTTPS URLs without credentials")
		}
		*p = u.String()
	}
	return nil
}
func readBrand(value string) Branding {
	var b Branding
	if json.Unmarshal([]byte(value), &b) != nil || b.Validate() != nil {
		return Branding{}
	}
	return b
}
