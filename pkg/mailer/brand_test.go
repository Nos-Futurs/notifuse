package mailer

import (
	"fmt"
	"strings"
	"testing"
)

func TestBrandStrings(t *testing.T) {
	m := NewSMTPMailer(&Config{BrandName: "100% <Studio>", BrandLogo: "https://cdn.example.org/logo.png"})
	for lang := range systemEmailTranslations {
		t.Run(lang, func(t *testing.T) {
			plain := m.translations(lang, false)
			rich := m.translations(lang, true)
			if strings.Contains(fmt.Sprintf(plain.Invitation.Subject, "Test"), "%!") || strings.Contains(rich.Common.TeamName, "<Studio>") || strings.Contains(plain.MagicCode.Subject, "Notifuse") {
				t.Fatal(plain)
			}
			if !strings.Contains(m.withLogo("<body>"), m.config.BrandLogo) {
				t.Fatal("missing logo")
			}
		})
	}
}
