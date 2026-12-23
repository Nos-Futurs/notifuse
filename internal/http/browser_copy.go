package http

import (
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/crypto"
	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
	"maps"
	"net/http"
	"net/url"
	"strings"
)

func readerHost(r *http.Request) string {
	if f := r.Header.Get("Forwarded"); f != "" {
		first, _, _ := strings.Cut(f, ",")
		for _, part := range strings.Split(first, ";") {
			key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
			if strings.EqualFold(key, "host") {
				return strings.Trim(value, "\"")
			}
		}
	}
	if x := r.Header.Get("X-Forwarded-Host"); x != "" {
		host, _, _ := strings.Cut(x, ",")
		return strings.TrimSpace(host)
	}
	return r.Host
}

func BrowserCopy(api string, workspaces domain.WorkspaceRepository, templates domain.TemplateRepository, history domain.MessageHistoryRepository) http.HandlerFunc {
	endpoint, _ := url.Parse(api)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Content-Security-Policy", "sandbox allow-popups allow-popups-to-escape-sandbox; default-src 'none'; img-src https: data:; style-src 'unsafe-inline' https:; font-src https: data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		miss := func() { http.NotFound(w, r) }
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			miss()
			return
		}
		token := strings.TrimPrefix(r.URL.Path, "/v/")
		link, currentFormat := domain.ParseBrowserLink(token)
		var prior []string
		if !currentFormat {
			if len(token) > 1536 {
				miss()
				return
			}
			decoded, err := crypto.DecryptTrackingToken(token)
			prior = strings.SplitN(decoded, "\n", 4)
			if err != nil || len(prior) != 4 || prior[0] == "" || prior[1] == "" || len(prior[1]) > 20 || prior[3] == "" {
				miss()
				return
			}
			link = domain.BrowserLink{Message: prior[0], Workspace: prior[1], Host: strings.ToLower(prior[3])}
		}
		host := strings.ToLower(readerHost(r))
		apiHost := endpoint != nil && host != "" && strings.EqualFold(host, endpoint.Host)
		if !apiHost && host != link.Host {
			miss()
			return
		}
		ctx := r.Context()
		ws, err := workspaces.GetByID(ctx, link.Workspace)
		if err != nil || ws == nil || ws.ID != link.Workspace {
			miss()
			return
		}
		valid := link.Valid(token, ws.Settings.SecretKey)
		if !currentFormat {
			valid = crypto.VerifyDeliveredLink(ws.Settings.SecretKey, "v", prior)
		}
		if !valid {
			miss()
			return
		}
		if !apiHost {
			current, _ := url.Parse(ws.Settings.ResolveEndpoint(api))
			if current == nil || !strings.EqualFold(current.Host, host) {
				owner, err := workspaces.GetWorkspaceByCustomDomain(ctx, host)
				if err != nil || owner != nil && owner.ID != ws.ID {
					miss()
					return
				}
			}
		}
		rows, _, err := history.ListMessages(ctx, ws.ID, ws.Settings.SecretKey, domain.MessageListParams{ID: link.Message, Limit: 1})
		if err != nil || len(rows) != 1 {
			miss()
			return
		}
		msg := rows[0]
		html, _ := msg.MessageData.Data[domain.BrowserCopyKey].(string)
		if msg.ID != link.Message || msg.FailedAt != nil || (currentFormat && html == "") || msg.ContactEmail == "DELETED_EMAIL" || (msg.BroadcastID == nil && msg.AutomationID == nil) {
			miss()
			return
		}
		tpl, err := templates.GetTemplateByID(ctx, ws.ID, msg.TemplateID, 0)
		if err != nil || tpl == nil || tpl.DeletedAt != nil {
			miss()
			return
		}
		if !currentFormat {
			if msg.TemplateVersion <= 0 {
				miss()
				return
			}
			original, err := templates.GetTemplateByID(ctx, ws.ID, msg.TemplateID, msg.TemplateVersion)
			if err != nil || original == nil || original.DeletedAt != nil || original.Version != msg.TemplateVersion {
				miss()
				return
			}
			html = deliveredPage(msg, original, ws, api, token)
			if html == "" {
				miss()
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(html))
		}
	}
}

// Messages sent before snapshots were stored can be rendered only with the
// recorded link, original template revision and retained personalization.
func deliveredPage(m *domain.MessageHistory, tpl *domain.Template, ws *domain.Workspace, api, token string) string {
	data := maps.Clone(m.MessageData.Data)
	href, _ := data["view_in_browser_url"].(string)
	u, err := url.Parse(href)
	if err != nil || u.Host == "" || u.Path != "/v/"+token {
		return ""
	}
	data["tracking_opens_url"] = ""
	lang, recorded := m.MessageData.Metadata["rendered_language"].(string)
	fallback := ""
	if !recorded {
		contact, _ := data["contact"].(map[string]any)
		lang, _ = contact["language"].(string)
		fallback = ws.Settings.DefaultLanguage
	}
	content := tpl.ResolveEmailContent(lang, fallback)
	if content == nil {
		return ""
	}
	req := notifuse_mjml.CompileTemplateRequest{Channel: "email", MessageID: m.ID, WorkspaceID: ws.ID, TemplateData: data}
	req.TrackingSettings.Endpoint = ws.Settings.ResolveEndpoint(api)
	content.ApplyToCompileRequest(&req, nil)
	req.Text = nil
	out, err := notifuse_mjml.CompileTemplate(req)
	if err != nil || out == nil || !out.Success || out.HTML == nil || !strings.Contains(*out.HTML, href) {
		return ""
	}
	return *out.HTML
}
