package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestResourceRefusals(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	u, e := f.CreateUser()
	require.NoError(t, e)
	ws, e := f.CreateWorkspace()
	require.NoError(t, e)
	require.NoError(t, f.AddUserToWorkspace(u.ID, ws.ID, "owner"))
	client := suite.APIClient
	require.NoError(t, client.Login(u.Email, "password"))
	client.SetWorkspaceID(ws.ID)
	for _, op := range []string{"blogPosts", "broadcasts", "segments", "automations", "transactional"} {
		t.Run(op, func(t *testing.T) {
			r, e := client.Get("/api/" + op + ".get?workspace_id=" + ws.ID + "&id=00000000-0000-4000-8000-000000000001&automation_id=missing&notification_id=missing")
			require.NoError(t, e)
			defer r.Body.Close()
			require.Equal(t, 404, r.StatusCode)
		})
	}
	for _, op := range []string{"blogPosts", "blogCategories"} {
		resp, e := client.Get("/api/" + op + ".get?workspace_id=" + ws.ID + "&id=malformed")
		require.NoError(t, e)
		resp.Body.Close()
		require.Equal(t, 400, resp.StatusCode, op)
	}
	db, e := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, e)
	var post string
	require.NoError(t, db.QueryRow(`INSERT INTO blog_posts(slug,settings,published_at) VALUES('live','{"title":"Already live"}',now()) RETURNING id`).Scan(&post))
	r, e := client.Post("/api/blogPosts.publish?workspace_id="+ws.ID, map[string]string{"id": post})
	require.NoError(t, e)
	defer r.Body.Close()
	require.Equal(t, 409, r.StatusCode)
	r, e = client.Post("/api/segments.create", map[string]string{"workspace_id": ws.ID, "name": "Invalid"})
	require.NoError(t, e)
	defer r.Body.Close()
	require.Equal(t, 400, r.StatusCode)
}
