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
	"time"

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
	ws, err := f.CreateWorkspace(func(w *domain.Workspace) {
		w.Settings.WebAnalytics = &domain.WebAnalyticsSettings{Enabled: true, Filters: domain.DefaultWebFilters()}
	})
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
	limited := rpc(readOnly, "", "tools/list", obj{}, 200)
	require.Contains(t, limited, "search_contacts")
	require.NotContains(t, limited, "upsert_contact")
	require.NotContains(t, limited, "send_transactional")
	require.NotContains(t, limited, "get_workspace_overview")
	var inventory struct {
		Result struct{ Tools []struct{ Name string } }
	}
	require.NoError(t, json.Unmarshal([]byte(list), &inventory))
	t.Logf("Tool inventory %d", len(inventory.Result.Tools))
	require.GreaterOrEqual(t, len(inventory.Result.Tools), 66)
	covered := map[string]bool{}
	defer func() {
		for _, tool := range inventory.Result.Tools {
			require.True(t, covered[tool.Name], "missing successful call to %s", tool.Name)
		}
	}()
	call := func(token, tool string, args obj) string {
		response := rpc(token, "", "tools/call", obj{"name": tool, "arguments": args}, 200)
		if !strings.Contains(response, `"isError":true`) {
			covered[tool] = true
		}
		return response
	}
	exerciseAssistantWrites(t, call, access, readOnly, ws.ID, f)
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
	issue := func(deny ...bool) string {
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
		if len(deny) > 0 && deny[0] {
			form.Set("decision", "deny")
			form.Del("key")
		}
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
		require.Equal(t, "https://issuer.example", dest.Query().Get("iss"))
		if len(deny) > 0 && deny[0] {
			require.Equal(t, "access_denied", dest.Query().Get("error"))
		}
		return dest.Query().Get("code")
	}
	require.Empty(t, issue(true))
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

// Exercise real JSON-RPC requests and read back persisted state after partial writes.
func exerciseAssistantWrites(t *testing.T, call func(string, string, map[string]any) string, token, viewer, ws string, f *testutil.TestDataFactory) {
	type obj = map[string]any
	run := func(t *testing.T, tool string, args obj) obj {
		t.Helper()
		args["workspace_id"] = ws
		raw := call(token, tool, args)
		var reply struct {
			Result struct {
				IsError           bool
				StructuredContent obj
			}
		}
		require.NoError(t, json.Unmarshal([]byte(raw), &reply))
		require.False(t, reply.Result.IsError, "%s: %.240s", tool, raw)
		return reply.Result.StructuredContent
	}
	for _, op := range strings.Fields("get_workspace_overview list_lists count_contacts list_segments list_broadcasts list_automations search_messages list_templates list_blog_posts list_blog_categories list_transactional_notifications list_analytics_schemas") {
		t.Run(op, func(t *testing.T) { run(t, op, obj{}) })
	}
	t.Run("query_analytics", func(t *testing.T) {
		run(t, "query_analytics", obj{"query": obj{"schema": "web_sessions", "measures": []string{"sessions"}}})
	})
	t.Run("broadcast winner and reporting", func(t *testing.T) {
		one, e := f.CreateTemplate(ws)
		require.NoError(t, e)
		two, e := f.CreateTemplate(ws)
		require.NoError(t, e)
		b, e := f.CreateBroadcast(ws, testutil.WithBroadcastABTesting([]string{one.ID, two.ID}), testutil.WithBroadcastStatus(domain.BroadcastStatusTestCompleted))
		require.NoError(t, e)
		report := run(t, "get_broadcast_report", obj{"broadcast_id": b.ID})
		require.Len(t, report["variations"], 2)
		require.Contains(t, report["totals"], "sent")
		run(t, "select_broadcast_winner", obj{"broadcast_id": b.ID, "template_id": two.ID})
	})
	t.Run("pause and resume broadcast", func(t *testing.T) {
		b, e := f.CreateBroadcast(ws, testutil.WithBroadcastStatus(domain.BroadcastStatusProcessed))
		require.NoError(t, e)
		for _, op := range []string{"pause_broadcast", "resume_broadcast"} {
			run(t, op, obj{"broadcast_id": b.ID})
		}
	})
	t.Run("blog draft keeps its editable document and rejects stale edits", func(t *testing.T) {
		c, e := f.CreateBlogCategory(ws)
		require.NoError(t, e)
		doc := func(text string) obj {
			return obj{"type": "doc", "content": []obj{{"type": "paragraph", "content": []obj{{"type": "text", "text": text}}}}}
		}
		out := run(t, "create_blog_post", obj{"category_id": c.ID, "slug": "fruit-day", "title": "Fruit day", "body": doc("Fruit <day>")})
		post := out["post"].(obj)
		run(t, "get_blog_post", obj{"slug": "fruit-day"})
		id := post["id"]
		ref := post["settings"].(obj)["template"].(obj)
		tpl := run(t, "get_template", obj{"id": ref["template_id"]})["template"].(obj)
		require.Contains(t, tpl["web"].(obj)["html"], "Fruit &lt;day&gt;")
		run(t, "update_blog_post", obj{"id": id, "title": "Field day"})
		next := run(t, "update_blog_post", obj{"id": id, "body": doc("Second draft"), "base_version": 1})
		settings := next["post"].(obj)["settings"].(obj)
		require.Equal(t, "Field day", settings["title"])
		require.EqualValues(t, 2, settings["template"].(obj)["template_version"])
		require.Contains(t, call(token, "update_blog_post", obj{"workspace_id": ws, "id": id, "body": doc("Stale"), "base_version": 1}), `"isError":true`)
		for _, tool := range []string{"publish_blog_post", "unpublish_blog_post", "delete_blog_post"} {
			run(t, tool, obj{"id": id})
		}
	})
	t.Run("contact fields clear selectively", func(t *testing.T) {
		email := "garden@example.org"
		run(t, "upsert_contact", obj{"email": email, "first_name": "Garden", "external_id": "plot-77", "custom_string_1": "remove"})
		run(t, "upsert_contact", obj{"email": email, "clear_fields": []string{"custom_string_1"}})
		saved := run(t, "get_contact", obj{"email": email})["contact"].(obj)
		require.Equal(t, "Garden", saved["first_name"])
		require.Equal(t, email, run(t, "get_contact", obj{"external_id": "plot-77"})["contact"].(obj)["email"])
		require.Empty(t, saved["custom_string_1"])
		l, e := f.CreateList(ws)
		require.NoError(t, e)
		run(t, "subscribe_contact_to_list", obj{"email": email, "list_id": l.ID})
		run(t, "set_contact_list_status", obj{"email": email, "list_id": l.ID, "status": "unsubscribed"})
		require.Contains(t, call(token, "set_contact_list_status", obj{"email": email, "workspace_id": ws, "list_id": l.ID, "status": "active"}), `"isError":true`)
		run(t, "remove_contact_from_list", obj{"email": email, "list_id": l.ID})
		run(t, "get_contact_timeline", obj{"email": email})
		run(t, "delete_contact", obj{"email": email})
	})
	t.Run("list edits retain signup settings", func(t *testing.T) {
		run(t, "create_list", obj{"id": "weekly", "name": "Weekly", "is_public": true, "description": "News"})
		require.Contains(t, call(viewer, "update_list", obj{"workspace_id": ws, "id": "weekly", "name": "Private"}), `"isError":true`)
		run(t, "update_list", obj{"id": "weekly", "name": "Updates"})
		saved := run(t, "get_list", obj{"id": "weekly"})["list"].(obj)
		require.Equal(t, "Updates", saved["name"])
		require.Equal(t, true, saved["is_public"])
		require.Equal(t, "News", saved["description"])
		run(t, "delete_list", obj{"id": "weekly"})
	})
	t.Run("segment keeps selection", func(t *testing.T) {
		s, e := f.CreateSegment(ws)
		require.NoError(t, e)
		run(t, "preview_segment", obj{"tree": s.Tree})
		run(t, "create_segment", obj{"id": "orchard", "name": "Orchard", "color": s.Color, "tree": s.Tree, "timezone": "UTC"})
		run(t, "update_segment", obj{"id": "orchard", "name": "Garden"})
		saved := run(t, "get_segment", obj{"id": "orchard"})["segment"].(obj)
		require.Equal(t, "Garden", saved["name"])
		require.NotEmpty(t, saved["tree"])
		run(t, "delete_segment", obj{"id": "orchard"})
	})
	source := "<mjml><mj-body><mj-section><mj-column><mj-text>Harvest</mj-text></mj-column></mj-section></mj-body></mjml>"
	t.Run("template edits retain body", func(t *testing.T) {
		run(t, "create_template", obj{"id": "orchard", "name": "Fruit", "category": "marketing", "subject": "Autumn", "mjml_source": source})
		run(t, "update_template", obj{"id": "orchard", "name": "Harvest"})
		saved := run(t, "get_template", obj{"id": "orchard"})["template"].(obj)
		require.Equal(t, "Harvest", saved["name"])
		require.Contains(t, saved["email"].(obj)["mjml_source"], "<mj-text>Harvest</mj-text>")
		require.Equal(t, "Autumn", saved["email"].(obj)["subject"])
		run(t, "delete_template", obj{"id": "orchard"})
	})
	t.Run("automation state and permissions", func(t *testing.T) {
		flow, e := f.CreateAutomation(ws, func(a *domain.Automation) {
			a.RootNodeID = "start"
			a.Nodes = []*domain.AutomationNode{{ID: "start", AutomationID: a.ID, Type: domain.NodeTypeTrigger, Config: map[string]any{}}}
		})
		require.NoError(t, e)
		args := obj{"automation_id": flow.ID}
		db, e := f.GetWorkspaceDB(ws)
		require.NoError(t, e)
		_, e = f.CreateContact(ws, testutil.WithContactEmail("journey@example.org"))
		require.NoError(t, e)
		_, e = db.Exec("INSERT INTO contact_automations(id,automation_id,contact_email) VALUES ('garden-trip',$1,'journey@example.org')", flow.ID)
		require.NoError(t, e)
		run(t, "get_automation_journey", obj{"automation_id": flow.ID, "email": "journey@example.org"})
		for _, op := range []string{"activate_automation", "get_automation", "get_automation_stats", "pause_automation", "delete_automation"} {
			run(t, op, args)
		}
	})
	t.Run("custom event replay", func(t *testing.T) {
		run(t, "upsert_contact", obj{"email": "seed@example.org"})
		for range 2 {
			run(t, "track_custom_event", obj{"email": "seed@example.org", "event_name": "seed.planted", "external_id": "plot-17", "properties": obj{"count": 3}})
		}
	})
	t.Run("broadcast scheduling and previews use local SMTP", func(t *testing.T) {
		smtp, e := f.SetupWorkspaceWithSMTPProvider(ws)
		require.NoError(t, e)
		l, e := f.CreateList(ws)
		require.NoError(t, e)
		tpl, e := f.CreateTemplate(ws, testutil.WithCodeModeTemplate(source))
		require.NoError(t, e)
		summary := run(t, "get_workspace_overview", obj{})
		require.NotEmpty(t, summary["lists"])
		require.Equal(t, smtp.ID, summary["email_providers"].(obj)["marketing"].(obj)["integration_id"])
		require.NotContains(t, summary["email_providers"].(obj)["marketing"].(obj), "smtp")
		run(t, "send_template_test", obj{"template_id": tpl.ID, "integration_id": smtp.ID, "sender_id": smtp.EmailProvider.Senders[0].ID, "email": "preview@example.org"})
		_, e = testutil.WaitForMailpitMessageByRecipient(t, "preview@example.org", 5*time.Second)
		require.NoError(t, e)
		newDraft := func() any {
			return run(t, "create_broadcast", obj{"name": "Trial", "list_id": l.ID, "template_id": tpl.ID})["broadcast"].(obj)["id"]
		}
		id := newDraft()
		run(t, "upsert_contact", obj{"email": "apple@example.org"})
		run(t, "subscribe_contact_to_list", obj{"email": "apple@example.org", "list_id": l.ID})
		run(t, "send_broadcast_to_contact", obj{"broadcast_id": id, "email": "apple@example.org"})
		_, e = testutil.WaitForMailpitMessageByRecipient(t, "apple@example.org", 5*time.Second)
		require.NoError(t, e)
		future := time.Now().UTC().AddDate(0, 0, 3)
		schedule := obj{"broadcast_id": id, "scheduled_date": future.Format(time.DateOnly), "scheduled_time": "10:00", "timezone": "UTC"}
		run(t, "schedule_broadcast", schedule)
		run(t, "unschedule_broadcast", obj{"broadcast_id": id})
		run(t, "schedule_broadcast", schedule)
		run(t, "cancel_broadcast", obj{"broadcast_id": id})
	})
	t.Run("broadcast retains audience", func(t *testing.T) {
		l, e := f.CreateList(ws)
		require.NoError(t, e)
		tpl, e := f.CreateTemplate(ws, testutil.WithCodeModeTemplate(source))
		require.NoError(t, e)
		draft := run(t, "create_broadcast", obj{"name": "Harvest", "list_id": l.ID, "template_id": tpl.ID})
		id := draft["broadcast"].(obj)["id"]
		run(t, "update_broadcast", obj{"id": id, "name": "Late harvest"})
		saved := run(t, "get_broadcast", obj{"id": id})["broadcast"].(obj)
		require.Equal(t, "Late harvest", saved["name"])
		require.Equal(t, l.ID, saved["audience"].(obj)["list"])
		report := run(t, "get_broadcast_report", obj{"broadcast_id": id})
		require.EqualValues(t, 0, report["totals"].(obj)["sent"])
		run(t, "delete_broadcast", obj{"id": id})
	})
	t.Run("transactional delivery deduplicates retries", func(t *testing.T) {
		_, e := f.SetupWorkspaceWithSMTPProvider(ws)
		require.NoError(t, e)
		tpl, e := f.CreateTemplate(ws, testutil.WithCodeModeTemplate(source), testutil.WithTemplateCategory("transactional"))
		require.NoError(t, e)
		run(t, "create_transactional_notification", obj{"notification_id": "fruit", "name": "Fruit", "email_template_id": tpl.ID})
		run(t, "update_transactional_notification", obj{"id": "fruit", "name": "Harvest"})
		saved := run(t, "get_transactional_notification", obj{"id": "fruit"})["notification"].(obj)
		require.Equal(t, "Harvest", saved["name"])
		deliver := obj{"id": "fruit", "contact": obj{"email": "pear@example.org"}, "external_id": "order-12", "channels": []string{"email"}}
		first := run(t, "send_transactional", deliver)
		require.NotEmpty(t, first["message_id"])
		second := run(t, "send_transactional", deliver)
		require.Equal(t, first["message_id"], second["message_id"])
		_, e = testutil.WaitForMailpitMessageByRecipient(t, "pear@example.org", 5*time.Second)
		require.NoError(t, e)
		run(t, "delete_transactional_notification", obj{"id": "fruit"})
	})
}
