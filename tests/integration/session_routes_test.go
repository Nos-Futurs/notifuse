package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSessionRoutes(t *testing.T) {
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
	client := suite.APIClient
	require.NoError(t, client.Login(u.Email, "password"))
	workspace := []string{"auditLogs.list", "workspaces.listDKIMDomains", "dataRetention.get", "workspaces.getMCPSettings", "oauth.listWorkspaceGrants", "messages.list", "timeline.list"}
	check := func(routes []string, want int) {
		for _, route := range routes {
			res, e := client.Get("/api/"+route, map[string]string{"workspace_id": ws.ID, "email": "test@example.org"})
			require.NoError(t, e)
			res.Body.Close()
			require.Equal(t, want, res.StatusCode, route)
		}
	}
	check(workspace, 403)
	_, e = suite.DBManager.GetDB().Exec("UPDATE user_sessions SET expires_at=now()-interval '1 hour' WHERE user_id=$1", u.ID)
	require.NoError(t, e)
	check(append(workspace, "workspaces.pendingInvitations", "user.twoFactor.status", "releases.available", "settings.get"), 401)
}
