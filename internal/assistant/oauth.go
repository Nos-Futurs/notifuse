package assistant

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"github.com/lib/pq"
	"golang.org/x/time/rate"
)

func randomID() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func digest(value string) string {
	s := sha256.Sum256([]byte(value))
	return base64.RawURLEncoding.EncodeToString(s[:])
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func bad(w http.ResponseWriter, reason string) { respond(w, 400, object{"error": reason}) }

var chatCallback = regexp.MustCompile("^https://chatgpt[.]com/connector/oauth/[a-zA-Z0-9_-]{1,160}$")
var verifier = regexp.MustCompile("^[A-Za-z0-9._~-]{43,128}$")
var challenge = regexp.MustCompile("^[A-Za-z0-9_-]{43}$")

func allowed(uri string) bool {
	if uri == "https://claude.ai/api/mcp/auth_callback" || uri == "https://chatgpt.com/connector_platform_oauth_redirect" || chatCallback.MatchString(uri) {
		return true
	}
	u, err := url.Parse(uri)
	if err != nil || u.Host == "" || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return false
	}
	for _, v := range strings.Split(os.Getenv("MCP_REDIRECT_URIS"), ",") {
		if strings.TrimSpace(v) == uri {
			return true
		}
	}
	return false
}
func (g Gateway) oauth(mux *http.ServeMux) {
	auth := middleware.NewAuthMiddleware(g.Secret).RequireAuth()
	mux.Handle("GET /api/oauth.listWorkspaceGrants", auth(http.HandlerFunc(g.grants)))
	mux.Handle("POST /api/oauth.revokeGrant", auth(http.HandlerFunc(g.grants)))
	if g.Endpoint == "" {
		return
	}
	issuer := g.Endpoint
	resource := func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, object{"resource": issuer + "/mcp", "authorization_servers": []string{issuer}, "scopes_supported": []string{"mcp"}, "bearer_methods_supported": []string{"header"}})
	}
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", resource)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", resource)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, object{"issuer": issuer, "authorization_endpoint": issuer + "/oauth/authorize", "registration_endpoint": issuer + "/oauth/register", "token_endpoint": issuer + "/oauth/token", "revocation_endpoint": issuer + "/oauth/revoke", "token_endpoint_auth_methods_supported": []string{"none"}, "code_challenge_methods_supported": []string{"S256"}, "response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"}, "scopes_supported": []string{"mcp", "offline_access"}})
	})
	for route, handle := range map[string]http.HandlerFunc{"POST /oauth/register": g.register, "GET /oauth/authorize": g.authorize, "POST /oauth/authorize": g.approve, "POST /oauth/token": g.exchange, "POST /oauth/revoke": g.revoke} {
		limit := rate.NewLimiter(3, 60)
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
			if !limit.Allow() {
				w.WriteHeader(429)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 16384)
			handle(w, r)
		})
	}
}
func (g Gateway) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URIs   []string `json:"redirect_uris"`
		Method string   `json:"token_endpoint_auth_method"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.URIs) == 0 || len(in.URIs) > 8 || in.Method != "" && in.Method != "none" {
		bad(w, "invalid_client_metadata")
		return
	}
	for _, v := range in.URIs {
		if !allowed(v) {
			bad(w, "invalid_redirect_uri")
			return
		}
	}
	id := randomID()
	_, err := g.DB.ExecContext(r.Context(), "INSERT INTO assistant_clients(id,callbacks) VALUES($1,$2)", id, pq.Array(in.URIs))
	if err != nil {
		w.WriteHeader(500)
		return
	}
	respond(w, 201, object{"client_id": id, "redirect_uris": in.URIs, "token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}})
}

var page = template.Must(template.New("connect").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Connect to Notifuse</title>
<style>*{box-sizing:border-box}body{margin:0 auto;padding:10vh 24px;max-width:510px;color:#262334;font:16px/1.55 system-ui;background:#faf9fd}h1{font-size:26px;line-height:1.2}p{overflow-wrap:anywhere}label{font-weight:600;display:block;margin-top:22px}input{display:block;width:100%;margin:6px 0 16px;padding:12px;border:1px solid #a8a4b7;border-radius:7px;font:inherit}button{border:none;background:#6244dc;color:white;border-radius:7px;padding:11px 20px;font:inherit;cursor:pointer}button+button{background:transparent;color:#484058}small{color:#645f77}</style>
<main><strong>Notifuse</strong><h1>Connect {{.Host}}</h1>
<p>This client will be able to read and change workspace data with the permissions of your API key. A key with sending permissions can send email.</p>
<form action="/oauth/authorize" method="post"><input type="hidden" name="request" value="{{.ID}}">
<label>Workspace ID (optional for a single workspace)<input name="workspace_id" maxlength="20" autocomplete="off"></label>
<label>API key<input name="key" type="password" required autocomplete="off"></label>
<p><small>The key stays with Notifuse. You can revoke this connection in workspace settings.</small></p>
<button name="decision" value="allow">Connect</button><button name="decision" value="deny" formnovalidate>Cancel</button></form></main></html>`))

func (g Gateway) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	client, uri, proof := q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge")
	if !allowed(uri) || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || !challenge.MatchString(proof) || !g.validResource(q) || len(q.Get("state")) > 2048 {
		bad(w, "invalid_request")
		return
	}
	for _, s := range strings.Fields(q.Get("scope")) {
		if s != "mcp" && s != "offline_access" {
			bad(w, "invalid_scope")
			return
		}
	}
	id := randomID()
	cookie := randomID()
	_, err := g.DB.ExecContext(r.Context(), `DELETE FROM assistant_requests WHERE expires_at<now();
 DELETE FROM assistant_grants WHERE valid_until<now() OR (valid_until IS NULL AND created_at<now()-interval '2 minutes');
 DELETE FROM assistant_clients c WHERE created_at<now()-interval '90 days' AND NOT EXISTS(SELECT FROM assistant_grants WHERE client=c.id) AND NOT EXISTS(SELECT FROM assistant_requests WHERE client=c.id)`)
	if err != nil {
		w.WriteHeader(500)
		return
	}
	res, err := g.DB.ExecContext(r.Context(), `INSERT INTO assistant_requests(id,browser,client,callback,state,challenge)
 SELECT $1,$2,id,$4,$5,$6 FROM assistant_clients WHERE id=$3 AND $4=ANY(callbacks)`, digest(id), digest(cookie), client, uri, q.Get("state"), proof)
	if err != nil {
		w.WriteHeader(500)
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		bad(w, "invalid_client")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "__Host-nf_connect", Value: cookie, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600})
	u, _ := url.Parse(uri)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	page.Execute(w, object{"Host": u.Host, "ID": id})
}
func (g Gateway) validResource(q url.Values) bool {
	return len(q["resource"]) == 0 || len(q["resource"]) == 1 && q.Get("resource") == g.Endpoint+"/mcp"
}
func (g Gateway) approve(w http.ResponseWriter, r *http.Request) {
	cookie, e := r.Cookie("__Host-nf_connect")
	if e != nil || r.Header.Get("Origin") != g.Endpoint || r.ParseForm() != nil {
		bad(w, "invalid_request")
		return
	}
	ctx := r.Context()
	tx, err := g.DB.BeginTx(ctx, nil)
	if err != nil {
		w.WriteHeader(500)
		return
	}
	defer tx.Rollback()
	var client, uri, state, proof string
	err = tx.QueryRowContext(ctx, `DELETE FROM assistant_requests WHERE id=$1 AND browser=$2 AND expires_at>now() RETURNING client,callback,state,challenge`, digest(r.PostForm.Get("request")), digest(cookie.Value)).Scan(&client, &uri, &state, &proof)
	if err != nil || !allowed(uri) {
		bad(w, "invalid_request")
		return
	}
	dest, _ := url.Parse(uri)
	q := dest.Query()
	q.Set("iss", g.Endpoint)
	if state != "" {
		q.Set("state", state)
	}
	if r.PostForm.Get("decision") == "allow" {
		ws := r.PostForm.Get("workspace_id")
		key := strings.TrimSpace(r.PostForm.Get("key"))
		var uid string
		check := middleware.NewAuthMiddleware(g.Secret).RequireAuth()(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
			if ws == "" {
				user, err := g.Auth.AuthenticateUserFromContext(req.Context())
				if err != nil || user == nil || user.Type != domain.UserTypeAPIKey {
					return
				}
				if err = tx.QueryRowContext(ctx, "SELECT min(workspace_id) FROM user_workspaces WHERE user_id=$1 HAVING count(*)=1", user.ID).Scan(&ws); err != nil {
					return
				}
			}
			_, user, m, e := g.Auth.AuthenticateUserForWorkspace(req.Context(), ws)
			if e == nil && m != nil && user != nil && user.Type == domain.UserTypeAPIKey {
				uid = user.ID
			}
		}))
		req := r.Clone(ctx)
		req.Header.Set("Authorization", "Bearer "+key)
		check.ServeHTTP(httptest.NewRecorder(), req)
		if uid == "" {
			http.Error(w, "Check the workspace ID and API key, then go back and try again.", 403)
			return
		}
		code := randomID()
		res, e := tx.ExecContext(ctx, `INSERT INTO assistant_grants(id,workspace_id,key_id,client,callback,challenge,code)
 SELECT $1,$2::varchar,$3,$4,$5,$6,$7 WHERE NOT EXISTS(SELECT FROM assistant_controls WHERE workspace_id=$2 AND disabled)`, randomID(), ws, uid, client, uri, proof, digest(code))
		if e != nil {
			w.WriteHeader(500)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			http.Error(w, "MCP disabled", 403)
			return
		}
		q.Set("code", code)
	} else {
		q.Set("error", "access_denied")
	}
	if tx.Commit() != nil {
		w.WriteHeader(500)
		return
	}
	dest.RawQuery = q.Encode()
	http.Redirect(w, r, dest.String(), 303)
}
func (g Gateway) exchange(w http.ResponseWriter, r *http.Request) {
	if r.ParseForm() != nil || !g.validResource(r.PostForm) {
		bad(w, "invalid_request")
		return
	}
	p := r.PostForm
	client := p.Get("client_id")
	tx, err := g.DB.BeginTx(r.Context(), nil)
	if err != nil {
		w.WriteHeader(500)
		return
	}
	defer tx.Rollback()
	var grant string
	switch p.Get("grant_type") {
	case "authorization_code":
		if !verifier.MatchString(p.Get("code_verifier")) || !allowed(p.Get("redirect_uri")) {
			bad(w, "invalid_grant")
			return
		}
		err = tx.QueryRowContext(r.Context(), `SELECT id FROM assistant_grants WHERE client=$1 AND code=$2 AND callback=$3 AND challenge=$4 AND created_at>now()-interval '2 minutes' FOR UPDATE`, client, digest(p.Get("code")), p.Get("redirect_uri"), digest(p.Get("code_verifier"))).Scan(&grant)
	case "refresh_token":
		ref := digest(p.Get("refresh_token"))
		err = tx.QueryRowContext(r.Context(), `SELECT id FROM assistant_grants WHERE client=$1 AND refresh_hash=$2 AND valid_until>now() FOR UPDATE`, client, ref).Scan(&grant)
		if err == sql.ErrNoRows {
			_, e := tx.ExecContext(r.Context(), `DELETE FROM assistant_grants WHERE client=$1 AND id IN(SELECT grant_id FROM assistant_spent WHERE hash=$2)`, client, ref)
			if e == nil {
				tx.Commit()
			}
			bad(w, "invalid_grant")
			return
		}
		if err == nil {
			_, err = tx.ExecContext(r.Context(), "INSERT INTO assistant_spent VALUES($1,$2)", ref, grant)
		}
	default:
		bad(w, "unsupported_grant_type")
		return
	}
	if err != nil {
		bad(w, "invalid_grant")
		return
	}
	access, refresh := "nf_access_"+randomID(), "nf_refresh_"+randomID()
	_, err = tx.ExecContext(r.Context(), `UPDATE assistant_grants SET code=NULL,access_hash=$1,refresh_hash=$2,expires_at=now()+interval '1 hour',valid_until=now()+interval '30 days' WHERE id=$3`, digest(access), digest(refresh), grant)
	if err != nil || tx.Commit() != nil {
		w.WriteHeader(500)
		return
	}
	respond(w, 200, object{"access_token": access, "refresh_token": refresh, "token_type": "Bearer", "expires_in": 3600, "scope": "mcp"})
}
func (g Gateway) revoke(w http.ResponseWriter, r *http.Request) {
	if r.ParseForm() != nil {
		bad(w, "invalid_request")
		return
	}
	_, err := g.DB.ExecContext(r.Context(), "DELETE FROM assistant_grants WHERE access_hash=$1 OR refresh_hash=$1", digest(r.PostForm.Get("token")))
	if err != nil {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(200)
}
func (g Gateway) delegated(ctx context.Context, token string) (principal, bool) {
	var p principal
	err := g.DB.QueryRowContext(ctx, `SELECT key_id,workspace_id FROM assistant_grants WHERE access_hash=$1 AND expires_at>now()`, digest(token)).Scan(&p.ID, &p.scope)
	if err != nil {
		return p, false
	}
	user, e := g.Users.GetUserByID(ctx, p.ID)
	if e != nil || user == nil || user.Type != domain.UserTypeAPIKey {
		return p, false
	}
	jwt := g.Auth.GenerateAPIAuthToken(user)
	p.token = "Bearer " + jwt
	return p, jwt != ""
}
func (g Gateway) grants(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID    string `json:"workspace_id"`
		Grant string `json:"grant_id"`
	}
	if r.Method == "POST" {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
			bad(w, "invalid_request")
			return
		}
	} else {
		in.ID = r.URL.Query().Get("workspace_id")
	}
	ctx, user, m, e := g.Auth.AuthenticateUserForWorkspace(r.Context(), in.ID)
	if ownerLookupFailed(w, e) {
		return
	}
	if user == nil || user.Type != domain.UserTypeUser || m == nil || m.Role != "owner" {
		w.WriteHeader(403)
		return
	}
	if r.Method == "POST" {
		_, e = g.DB.ExecContext(ctx, "DELETE FROM assistant_grants WHERE workspace_id=$1 AND id=$2", in.ID, in.Grant)
		if e != nil {
			w.WriteHeader(500)
			return
		}
		respond(w, 200, object{"success": true})
		return
	}
	rows, e := g.DB.QueryContext(ctx, "SELECT g.id,g.callback,g.created_at,coalesce(u.name,'') FROM assistant_grants g JOIN users u ON g.key_id=u.id WHERE workspace_id=$1 AND valid_until>now() ORDER BY g.created_at DESC", in.ID)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	defer rows.Close()
	items := []object{}
	for rows.Next() {
		var id, uri, key string
		var at time.Time
		if rows.Scan(&id, &uri, &at, &key) != nil {
			w.WriteHeader(500)
			return
		}
		dest, e := url.Parse(uri)
		if e != nil {
			continue
		}
		items = append(items, object{"id": id, "client_name": dest.Host, "api_key_name": key, "created_at": at})
	}
	if rows.Err() != nil {
		w.WriteHeader(500)
		return
	}
	respond(w, 200, object{"grants": items})
}
