package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"io"
	"testing"
)

func TestPublicCaptcha(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	u, err := f.CreateUser()
	require.NoError(t, err)
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	require.NoError(t, f.AddUserToWorkspace(u.ID, ws.ID, "owner"))
	client := suite.APIClient
	require.NoError(t, client.Login(u.Email, "password"))
	client.SetWorkspaceID(ws.ID)
	res, err := client.Post("/api/workspaces.update", map[string]any{"id": ws.ID, "name": ws.Name, "settings": map[string]any{"timezone": "UTC", "languages": []string{"en"}, "default_language": "en", "captcha_update": map[string]any{"enabled": true, "site_key": "public-test", "secret": "private-test"}}})
	require.NoError(t, err)
	raw, err := io.ReadAll(res.Body)
	res.Body.Close()
	require.NoError(t, err)
	require.Equal(t, 200, res.StatusCode, string(raw))
	require.NotContains(t, string(raw), "private-test")
	require.NotContains(t, string(raw), "captcha_ciphertext")
	stored, err := suite.ServerManager.GetApp().GetWorkspaceRepository().GetByID(t.Context(), ws.ID)
	require.NoError(t, err)
	require.NotEmpty(t, stored.Settings.CaptchaCiphertext)
	require.NotContains(t, stored.Settings.CaptchaCiphertext, "private-test")
	data := map[string]any{"workspace_id": ws.ID, "contact": map[string]string{"email": "testing@example.org"}, "list_ids": []string{"none"}}
	res, err = client.Post("/subscribe", data)
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, 400, res.StatusCode)
	data["honeypot"] = "filled"
	res, err = client.Post("/subscribe", data)
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
}
