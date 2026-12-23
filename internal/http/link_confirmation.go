package http

import (
	"github.com/Notifuse/notifuse/internal/domain"
	"html/template"
	"net/http"
	"net/url"
	"strings"
)

func (h *EmailHandler) ConfigureLinks(workspaces domain.WorkspaceRepository, endpoint string) {
	h.workspaces = workspaces
	h.apiEndpoint = endpoint
}

var confirmDestination = template.Must(template.New("destination").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Confirm destination</title>
<style>body{margin:0;background:#f6f7fa;color:#17233a;font:17px/1.6 system-ui,sans-serif}
main{max-width:30rem;margin:10vh auto;padding:2rem}h1{font-size:1.55rem;line-height:1.25}
strong{display:block;font-size:1.2rem;overflow-wrap:anywhere;unicode-bidi:isolate}
a{display:inline-block;background:#174bb8;color:white;border-radius:.5rem;text-decoration:none;padding:.75rem 1.4rem;margin-top:1rem}
a:focus-visible{outline:3px solid #123;outline-offset:4px}</style>
<main><h1>Confirm destination</h1><p>We couldn’t verify the original email link. Continue only if you recognize this website.</p>
<strong dir="ltr">{{.Host}}</strong><a rel="noopener noreferrer" href="{{.URL}}">Continue to website</a></main></html>`))

func (h *EmailHandler) followLink(w http.ResponseWriter, r *http.Request, target string, verified bool, workspace *domain.Workspace) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(target, "\\\r\n") {
		http.Error(w, "Invalid destination", http.StatusBadRequest)
		return
	}
	internal := func(endpoint string) bool {
		base, err := url.Parse(endpoint)
		return err == nil && strings.EqualFold(u.Host, base.Host) && base.Scheme == u.Scheme
	}
	direct := verified || internal(h.apiEndpoint)
	if workspace != nil {
		direct = direct || internal(workspace.Settings.ResolveEndpoint(h.apiEndpoint))
	}
	if direct {
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = confirmDestination.Execute(w, struct{ Host, URL string }{u.Host, u.String()})
}
