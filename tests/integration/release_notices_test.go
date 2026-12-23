package integration

import (
	"encoding/json"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
)

func TestReleaseNotices(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	file := t.TempDir() + "/releases.json"
	t.Setenv("NOTIFUSE_RELEASE_FILE", file)
	require.NoError(t, os.WriteFile(file, []byte(`[{"version":"45.1.0-agpl.2","summary":"Repair","security":true},{"version":"45.1.0-agpl.10","summary":"Next"},{"version":"45.1.0-agpl.1","summary":"Installed"},{"version":"broken","summary":"Invalid"}]`), 0600))
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { cfg.CheckForUpdates = true; return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	u, e := f.CreateUser()
	require.NoError(t, e)
	ws, e := f.CreateWorkspace()
	require.NoError(t, e)
	client := suite.APIClient
	require.NoError(t, client.Login(u.Email, "password"))
	get := func() []map[string]any {
		res, e := client.Get("/api/releases.available", nil)
		require.NoError(t, e)
		defer res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		var list []map[string]any
		require.NoError(t, json.NewDecoder(res.Body).Decode(&list))
		return list
	}
	require.Empty(t, get())
	require.NoError(t, f.AddUserToWorkspace(u.ID, ws.ID, "owner"))
	notices := get()
	require.Len(t, notices, 2)
	require.Equal(t, "45.1.0-agpl.10", notices[0]["version"])
	require.Equal(t, true, notices[1]["security"])
	suite.Config.CheckForUpdates = false
	require.Empty(t, get())
}
