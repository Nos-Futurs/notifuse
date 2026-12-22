package http

import (
	"github.com/Notifuse/notifuse/internal/domain"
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
		link, ok := domain.ParseBrowserLink(token)
		if !ok {
			miss()
			return
		}
		host := strings.ToLower(readerHost(r))
		apiHost := endpoint != nil && host != "" && strings.EqualFold(host, endpoint.Host)
		if !apiHost && host != link.Host {
			miss()
			return
		}
		ctx := r.Context()
		ws, err := workspaces.GetByID(ctx, link.Workspace)
		if err != nil || ws == nil || !link.Valid(token, ws.Settings.SecretKey) {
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
		if msg.ID != link.Message || msg.FailedAt != nil || html == "" || msg.ContactEmail == "DELETED_EMAIL" || (msg.BroadcastID == nil && msg.AutomationID == nil) {
			miss()
			return
		}
		tpl, err := templates.GetTemplateByID(ctx, ws.ID, msg.TemplateID, 0)
		if err != nil || tpl == nil || tpl.DeletedAt != nil {
			miss()
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(html))
		}
	}
}
