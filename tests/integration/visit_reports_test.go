//go:build integration

package integration

import (
	"encoding/json"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"net/url"
	"testing"
)

func TestContactVisitReports(t *testing.T) {
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	u, e := f.CreateUser()
	require.NoError(t, e)
	w, e := f.CreateWorkspace(func(w *domain.Workspace) {
		w.Settings.WebAnalytics = &domain.WebAnalyticsSettings{Enabled: true, Filters: domain.DefaultWebFilters()}
	})
	require.NoError(t, e)
	require.NoError(t, f.AddUserToWorkspace(u.ID, w.ID, "owner"))
	c := suite.APIClient
	require.NoError(t, c.Login(u.Email, "password"))
	c.SetWorkspaceID(w.ID)
	db, e := suite.DBManager.GetWorkspaceDB(w.ID)
	require.NoError(t, e)
	_, e = db.Exec(`INSERT INTO web_sessions(session_date,id,created_at,updated_at,contact_email,channel_group,duration_ms,goal_count) SELECT current_date,('00000000-0000-4000-8000-00000000000'||i)::uuid,now(),now(),'test@example.org',CASE WHEN i=1 THEN 'email' ELSE 'direct' END,i*100,i-1 FROM generate_series(1,2) i;
INSERT INTO web_pages(session_date,session_id,entered_at,exited_at,contact_email,page_number,path) SELECT current_date,id,now(),now(),contact_email,n,'/docs' FROM web_sessions CROSS JOIN generate_series(1,201) n WHERE goal_count=1;
INSERT INTO web_goals(session_date,session_id,goal_name,client_ts_ms,goal_at,contact_email) SELECT current_date,id,'trial',123,now(),contact_email FROM web_sessions WHERE goal_count=1`)
	require.NoError(t, e)
	var date string
	require.NoError(t, db.QueryRow("select to_char(current_date,'YYYY-MM-DD')").Scan(&date))
	read := func(path string, status int) map[string]any {
		r, e := c.Get("/api/webAnalytics." + path + "&workspace_id=" + w.ID)
		require.NoError(t, e)
		defer r.Body.Close()
		require.Equal(t, status, r.StatusCode, path)
		var obj map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&obj))
		return obj
	}
	list := "contactVisits?email=test@example.org&limit=1"
	first := read(list, 200)
	require.Len(t, first["sessions"], 1)
	summary := first["summary"].(map[string]any)
	require.EqualValues(t, 2, summary["sessions"])
	require.EqualValues(t, 1, summary["email_sessions"])
	require.Len(t, summary["top_pages"], 1)
	require.Len(t, summary["goals"], 1)
	second := read(list+"&cursor="+url.QueryEscape(first["next_cursor"].(string)), 200)
	require.NotContains(t, second, "summary")
	require.Len(t, second["sessions"], 1)
	require.NotEqual(t, second["sessions"], first["sessions"])
	for _, filter := range []string{"goal", "email"} {
		one := read(list+"&filter="+filter, 200)
		require.Len(t, one["sessions"], 1)
		require.NotContains(t, one, "next_cursor")
		require.Equal(t, summary, one["summary"])
	}
	details := "contactSessionPages?session_id=00000000-0000-4000-8000-000000000002&session_date=" + date + "&email="
	view := read(details+"test@example.org", 200)
	require.Len(t, view["pages"], 200)
	require.Equal(t, true, view["pages_truncated"])
	require.Len(t, view["goals"], 1)
	hidden := read(details+"other@example.org", 200)
	require.Empty(t, hidden["pages"])
	require.Empty(t, hidden["goals"])
	read(list+"&cursor=invalid", 400)
}
