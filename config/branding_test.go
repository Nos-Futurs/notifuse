package config

import "testing"

func TestBranding(t *testing.T) {
	for _, bad := range []string{"http://test.invalid", "https://user:pass@test.invalid", "javascript:alert(1)", "https://example.org/\"style", "data:text/plain,foo"} {
		b := Branding{Icon: bad}
		if b.Validate() == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	b := readBrand(`{"branding_name":" Example ","branding_logo_url":"https://example.org/logo.png","branding_hide_help_menu":true}`)
	if b.Name != "Example" || b.Logo == "" || !b.HideHelp {
		t.Fatal(b)
	}
}
