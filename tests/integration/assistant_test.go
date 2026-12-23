package integration

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestAssistant(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface {
		cfg.APIEndpoint = "https://issuer.example"
		return app.NewApp(cfg)
	})
	defer suite.Cleanup()
	f := suite.DataFactory
	owner, err := f.CreateUser()
	require.NoError(t, err)
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	other, err := f.CreateWorkspace()
	require.NoError(t, err)
	require.NoError(t, f.AddUserToWorkspace(owner.ID, ws.ID, "owner"))
	client := suite.APIClient
	require.NoError(t, client.Login(owner.Email, "password"))
	client.SetWorkspaceID(ws.ID)
	auth := suite.ServerManager.GetApp().GetAuthService().(domain.AuthService)
	key, err := f.CreateAPIKey(ws.ID)
	require.NoError(t, err)
	access := auth.GenerateAPIAuthToken(key)
	viewer, err := f.CreateAPIKey(ws.ID, testutil.WithAPIKeyPermissions(domain.UserPermissions{domain.PermissionResourceContacts: {Read: true}}))
	require.NoError(t, err)
	readOnly := auth.GenerateAPIAuthToken(viewer)
	type obj = map[string]any
	rpc := func(token, origin, method string, params obj, code int) string {
		payload, err := json.Marshal(obj{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		require.NoError(t, err)
		req, err := http.NewRequest("POST", suite.ServerManager.GetURL()+"/mcp", bytes.NewReader(payload))
		require.NoError(t, err)
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Equal(t, code, res.StatusCode)
		if code == 200 {
			require.True(t, bytes.Contains(body, []byte(`"result"`)), "RPC failed: %.160s", body)
		}
		return string(body)
	}
	rpc("", "", "tools/list", obj{}, 401)
	rpc(access, "https://outside.example", "tools/list", obj{}, 403)
	init := rpc(access, "", "initialize", obj{"protocolVersion": "2025-11-25", "capabilities": obj{}, "clientInfo": obj{"name": "tests", "version": "1"}}, 200)
	require.Contains(t, init, "serverInfo")
	list := rpc(access, "", "tools/list", obj{}, 200)
	require.True(t, bytes.Contains([]byte(list), []byte("search_contacts")))
	require.NotContains(t, list, access)
	call := func(token, tool string, args obj) string {
		return rpc(token, "", "tools/call", obj{"name": tool, "arguments": args}, 200)
	}
	w := call(access, "list_workspaces", obj{})
	require.Contains(t, w, ws.ID)
	require.NotContains(t, w, other.ID)
	require.Contains(t, call(access, "search_contacts", obj{"workspace_id": other.ID}), "Access denied")
	input := obj{"workspace_id": ws.ID, "contact": obj{"email": "reader@example.org", "first_name": "Oak", "last_name": "Grove"}}
	require.Contains(t, call(readOnly, "upsert_contact", input), `"isError":true`)
	require.NotContains(t, call(access, "upsert_contact", input), `"isError":true`)
	get := obj{"workspace_id": ws.ID, "email": "reader@example.org"}
	require.Contains(t, call(readOnly, "get_contact", get), "Oak")
	search := obj{"workspace_id": ws.ID, "search": "  oAk grOve "}
	require.Contains(t, call(readOnly, "search_contacts", search), "reader@example.org")
	search["email"] = "unrelated"
	require.NotContains(t, call(readOnly, "search_contacts", search), "reader@example.org")
	delete(search, "email")
	for _, term := range []string{"r_ader", "o%k"} {
		search["search"] = term
		require.NotContains(t, call(readOnly, "search_contacts", search), "reader@example.org")
	}
	tmpl, e := f.CreateTemplate(ws.ID, testutil.WithCodeModeTemplate("<mjml><mj-body><mj-section><mj-column><mj-text>Hello {{ name }}</mj-text></mj-column></mj-section></mj-body></mjml>"))
	require.NoError(t, e)
	preview := call(access, "render_template", obj{"workspace_id": ws.ID, "template_id": tmpl.ID, "test_data": obj{"name": "Oak"}})
	require.Contains(t, preview, "Hello Oak")
	base := suite.ServerManager.GetURL()
	callback := "https://claude.ai/api/mcp/auth_callback"
	register := func(uri string, status int) string {
		payload, _ := json.Marshal(obj{"redirect_uris": []string{uri}, "token_endpoint_auth_method": "none"})
		res, e := http.Post(base+"/oauth/register", "application/json", bytes.NewReader(payload))
		require.NoError(t, e)
		defer res.Body.Close()
		require.Equal(t, status, res.StatusCode)
		var reg struct {
			ID string `json:"client_id"`
		}
		require.NoError(t, json.NewDecoder(res.Body).Decode(&reg))
		return reg.ID
	}
	register("https://outside.example/callback", 400)
	appID := register(callback, 201)
	verifier := strings.Repeat("x", 48)
	sum := sha256.Sum256([]byte(verifier))
	proof := base64.RawURLEncoding.EncodeToString(sum[:])
	issue := func() string {
		params := url.Values{"client_id": {appID}, "redirect_uri": {callback}, "response_type": {"code"}, "state": {"opaque"}, "code_challenge": {proof}, "code_challenge_method": {"S256"}, "resource": {"https://issuer.example/mcp"}}
		res, e := http.Get(base + "/oauth/authorize?" + params.Encode())
		require.NoError(t, e)
		defer res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		body, e := io.ReadAll(res.Body)
		require.NoError(t, e)
		found := regexp.MustCompile(`name="request" value="([^"]+)"`).FindSubmatch(body)
		require.Len(t, found, 2)
		require.Len(t, res.Cookies(), 1)
		form := url.Values{"request": {string(found[1])}, "key": {readOnly}, "decision": {"allow"}}
		req, e := http.NewRequest("POST", base+"/oauth/authorize", strings.NewReader(form.Encode()))
		require.NoError(t, e)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "https://issuer.example")
		req.AddCookie(res.Cookies()[0])
		noFollow := http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
		r, e := noFollow.Do(req)
		require.NoError(t, e)
		defer r.Body.Close()
		require.Equal(t, 303, r.StatusCode)
		dest, e := r.Location()
		require.NoError(t, e)
		require.Equal(t, "claude.ai", dest.Host)
		require.Equal(t, "opaque", dest.Query().Get("state"))
		return dest.Query().Get("code")
	}
	type tokens struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	exchange := func(args url.Values, status int) tokens {
		args.Set("client_id", appID)
		r, e := http.PostForm(base+"/oauth/token", args)
		require.NoError(t, e)
		defer r.Body.Close()
		require.Equal(t, status, r.StatusCode)
		var pair tokens
		require.NoError(t, json.NewDecoder(r.Body).Decode(&pair))
		return pair
	}
	params := url.Values{"grant_type": {"authorization_code"}, "redirect_uri": {callback}, "code": {issue()}, "code_verifier": {strings.Repeat("y", 48)}}
	exchange(params, 400)
	params.Set("code_verifier", verifier)
	pair := exchange(params, 200)
	exchange(params, 400)
	require.Contains(t, call(pair.Access, "get_contact", get), "Oak")
	require.Contains(t, call(pair.Access, "upsert_contact", input), `"isError":true`)
	refresh := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {pair.Refresh}}
	renewed := exchange(refresh, 200)
	rpc(pair.Access, "", "tools/list", obj{}, 401)
	require.Contains(t, call(renewed.Access, "get_contact", get), "Oak")
	exchange(refresh, 400)
	rpc(renewed.Access, "", "tools/list", obj{}, 401)
	params.Set("code", issue())
	pair = exchange(params, 200)
	res, e := client.Get("/api/oauth.listWorkspaceGrants", map[string]string{"workspace_id": ws.ID})
	require.NoError(t, e)
	require.Equal(t, 200, res.StatusCode)
	var grants struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"grants"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&grants))
	res.Body.Close()
	require.Len(t, grants.Items, 1)
	res, e = client.Post("/api/oauth.revokeGrant", obj{"workspace_id": ws.ID, "grant_id": grants.Items[0].ID})
	require.NoError(t, e)
	res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
	rpc(pair.Access, "", "tools/list", obj{}, 401)
	for _, off := range []bool{true, false} {
		res, e := client.Post("/api/workspaces.setMCPSettings", obj{"workspace_id": ws.ID, "disabled": off})
		require.NoError(t, e)
		res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		if off {
			require.Contains(t, call(access, "get_contact", get), "Access denied")
			require.NotContains(t, call(access, "list_workspaces", obj{}), ws.ID)
		} else {
			require.Contains(t, call(access, "get_contact", get), "Oak")
		}
	}
	_, err = suite.DBManager.GetDB().Exec("DELETE FROM user_workspaces WHERE user_id=$1", key.ID)
	require.NoError(t, err)
	require.Contains(t, call(access, "get_contact", get), "Access denied")
	_, err = suite.DBManager.GetDB().Exec("DELETE FROM users WHERE id=$1", key.ID)
	require.NoError(t, err)
	rpc(access, "", "tools/list", obj{}, 401)
}
