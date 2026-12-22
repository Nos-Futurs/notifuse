package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/crypto"
)

var turnstileClient = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func captchaVerified(ctx context.Context, s domain.WorkspaceSettings, token string, client *http.Client) bool {
	if len(token) > 2048 || strings.TrimSpace(token) == "" || s.CaptchaCiphertext == "" {
		return false
	}
	secret, err := crypto.DecryptFromHexString(s.CaptchaCiphertext, s.SecretKey)
	if err != nil || secret == "" {
		return false
	}
	values := url.Values{"secret": {secret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://challenges.cloudflare.com/turnstile/v0/siteverify", strings.NewReader(values.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return false
	}
	var result struct {
		Success bool
		Action  string
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16385))
	return err == nil && len(raw) <= 16384 && json.Unmarshal(raw, &result) == nil && result.Success && result.Action == "subscribe"
}
