package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestBrowserCopy(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	tpl, err := f.CreateTemplate(ws.ID)
	require.NoError(t, err)
	source := `<mjml><mj-body><mj-section><mj-column><mj-text>Hola {{ name }} <a href="{{ view_in_browser_url }}">Web</a> <a href="https://example.org/stories">Story</a></mj-text></mj-column></mj-section></mj-body></mjml>`
	data := notifuse_mjml.MapOfAny{"name": "Sara"}
	endpoint := "https://news.example.org"
	req := notifuse_mjml.CompileTemplateRequest{Channel: "email", MjmlSource: &source, WorkspaceID: ws.ID, MessageID: "delivery", TemplateData: data, TrackingSettings: notifuse_mjml.TrackingSettings{EnableTracking: true, Endpoint: endpoint, UTMSource: "newsletter", WorkspaceID: ws.ID, MessageID: "delivery"}}
	result, err := domain.CompileMarketingEmail(req, ws.Settings.SecretKey)
	require.NoError(t, err)
	require.True(t, result.Success)
	href, ok := data["view_in_browser_url"].(string)
	require.True(t, ok)
	require.Contains(t, *result.HTML, href)
	require.Contains(t, *result.HTML, "/r/")
	_, err = f.CreateMessageHistory(ws.ID, func(m *domain.MessageHistory) {
		m.ID = "delivery"
		m.TemplateID = tpl.ID
		m.TemplateVersion = tpl.Version
		id := "broadcast"
		m.BroadcastID = &id
		m.MessageData.Data = data
	})
	require.NoError(t, err)
	read := func(url, host string, code int) string {
		r, err := http.NewRequest("GET", suite.ServerManager.GetURL()+strings.TrimPrefix(url, endpoint), nil)
		require.NoError(t, err)
		r.Header.Set("X-Forwarded-Host", host)
		res, err := http.DefaultClient.Do(r)
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, code, res.StatusCode)
		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return string(body)
	}
	body := read(href, "news.example.org", 200)
	require.Contains(t, body, "Hola Sara")
	require.Contains(t, body, "utm_source=newsletter")
	require.NotContains(t, body, endpoint+"/r/")
	require.NotContains(t, body, endpoint+"/t/")
	read(href, "other.example.org", 404)
	read(href, "NEWS.EXAMPLE.ORG", 200)
	read(href+"x", "news.example.org", 404)
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE templates SET deleted_at=now() WHERE id=$1", tpl.ID)
	require.NoError(t, err)
	read(href, "news.example.org", 404)
	_, err = db.Exec("UPDATE templates SET deleted_at=NULL WHERE id=$1", tpl.ID)
	require.NoError(t, err)
	read(href, "news.example.org", 200)
	_, err = db.Exec("UPDATE message_history SET contact_email='DELETED_EMAIL',message_data='{}' WHERE id='delivery'")
	require.NoError(t, err)
	read(href, "news.example.org", 404)
	source = strings.ReplaceAll(source, "{{ view_in_browser_url }}", "https://example.org/no-copy")
	compiled, err := domain.CompileMarketingEmail(req, ws.Settings.SecretKey)
	require.NoError(t, err)
	require.True(t, compiled.Success)
	require.NotContains(t, data, domain.BrowserCopyKey)
	require.NotContains(t, data, "view_in_browser_url")
}
