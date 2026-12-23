package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
)

const BrowserCopyKey = "_notifuse_browser_html"

type BrowserLink struct {
	Workspace string `json:"w"`
	Message   string `json:"m"`
	Host      string `json:"h"`
}

func (b BrowserLink) sign(secret string) string {
	raw, _ := json.Marshal(b)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("notifuse/browser-copy/v1\x00"))
	mac.Write(raw)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(raw))
}

func ParseBrowserLink(token string) (BrowserLink, bool) {
	var b BrowserLink
	if len(token) > 1536 {
		return b, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) <= sha256.Size {
		return b, false
	}
	err = json.Unmarshal(raw[:len(raw)-sha256.Size], &b)
	return b, err == nil && b.Workspace != "" && len(b.Workspace) <= 20 && b.Host != "" && b.Message != ""
}

func (b BrowserLink) Valid(token, secret string) bool {
	return secret != "" && hmac.Equal([]byte(token), []byte(b.sign(secret)))
}

// CompileMarketingEmail keeps a copy only when the rendered message
// actually links to it. Message history encrypts the data at rest.
func CompileMarketingEmail(req notifuse_mjml.CompileTemplateRequest, secret string) (*notifuse_mjml.CompileTemplateResponse, error) {
	req.TrackingSettings.ClickSigningKey = secret
	data := req.TemplateData
	delete(data, BrowserCopyKey)
	delete(data, "view_in_browser_url")
	endpoint := strings.TrimRight(req.TrackingSettings.Endpoint, "/")
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || secret == "" || data == nil || req.MessageID == "" || req.WorkspaceID == "" {
		return notifuse_mjml.CompileTemplate(req)
	}
	link := BrowserLink{req.WorkspaceID, req.MessageID, strings.ToLower(u.Host)}
	href := endpoint + "/v/" + link.sign(secret)
	data["view_in_browser_url"] = href
	req.CaptureReaderHTML = func(html string) {
		if strings.Contains(html, href) {
			settings := req.TrackingSettings
			settings.EnableTracking = false
			settings.IdentifyToken = ""
			if copy, err := notifuse_mjml.TrackLinks(html, settings); err == nil {
				data[BrowserCopyKey] = copy
			}
		}
	}
	out, err := notifuse_mjml.CompileTemplate(req)
	if _, ok := data[BrowserCopyKey]; !ok {
		delete(data, "view_in_browser_url")
	}
	return out, err
}
