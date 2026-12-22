package domain

import (
	"errors"
	"github.com/Notifuse/notifuse/pkg/crypto"
	"regexp"
	"strings"
)

type CaptchaConfig struct {
	Enabled bool   `json:"enabled"`
	SiteKey string `json:"site_key"`
}

type CaptchaInput struct {
	CaptchaConfig
	Secret string `json:"secret,omitempty"`
}

var ErrCaptcha = errors.New("please complete the captcha and try again")
var captchaKey = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")

// Changes are explicit so a stale general settings form cannot change protection.
func (s *WorkspaceSettings) SetCaptcha(input *CaptchaInput) error {
	if input == nil {
		return nil
	}
	cfg := input.CaptchaConfig
	cfg.SiteKey = strings.TrimSpace(cfg.SiteKey)
	secret := strings.TrimSpace(input.Secret)
	if cfg.SiteKey != "" && !captchaKey.MatchString(cfg.SiteKey) {
		return errors.New("invalid captcha site key")
	}
	cipher := s.CaptchaCiphertext
	if s.Captcha == nil || cfg.SiteKey != s.Captcha.SiteKey {
		cipher = ""
	}
	if secret != "" {
		if len(secret) > 512 || cfg.SiteKey == "" || s.SecretKey == "" {
			return errors.New("invalid captcha credentials")
		}
		var err error
		cipher, err = crypto.EncryptString(secret, s.SecretKey)
		if err != nil {
			return err
		}
	}
	if cfg.Enabled && (cipher == "" || cfg.SiteKey == "") {
		return errors.New("captcha requires both a site key and a secret")
	}
	s.Captcha = &cfg
	s.CaptchaCiphertext = cipher
	return nil
}
