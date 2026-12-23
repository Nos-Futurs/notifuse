package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"io"
	"testing"
)

func TestStorageGrants(t *testing.T) {
	testutil.SkipIfShort(t)
	t.Setenv("FILE_STORAGE_ALLOW_PRIVATE_HOSTS", "true")
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	ws.Settings.FileManager = domain.FileManagerSettings{Bucket: "assets", Endpoint: "https://127.0.0.1", AccessKey: "key-id", SecretKey: "secret-credential", ForcePathStyle: true}
	repo := suite.ServerManager.GetApp().GetWorkspaceRepository()
	require.NoError(t, repo.Update(t.Context(), ws))
	for _, tc := range []struct {
		resource domain.PermissionResource
		write    bool
		code     int
	}{
		{domain.PermissionResourceBlog, true, 200}, {domain.PermissionResourceTemplates, true, 200}, {domain.PermissionResourceTemplates, false, 403}, {domain.PermissionResourceContacts, true, 403},
	} {
		u, err := f.CreateUser()
		require.NoError(t, err)
		require.NoError(t, f.AddUserToWorkspaceWithPermissions(u.ID, ws.ID, "member", domain.UserPermissions{tc.resource: {Read: true, Write: tc.write}}))
		client := suite.APIClient
		require.NoError(t, client.Login(u.Email, "password"))
		client.SetWorkspaceID(ws.ID)
		res, err := client.Get("/api/user.me")
		require.NoError(t, err)
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		require.NoError(t, err)
		require.Equal(t, 200, res.StatusCode)
		require.NotContains(t, string(body), "secret-credential")
		require.Contains(t, string(body), "has_secret_key")
		req := map[string]any{"workspace_id": ws.ID, "key": "images/news.png", "content_type": "image/png"}
		res, err = client.Post("/api/files.presignUpload", req)
		require.NoError(t, err)
		body, err = io.ReadAll(res.Body)
		res.Body.Close()
		require.NoError(t, err)
		require.Equal(t, tc.code, res.StatusCode, string(body))
		require.NotContains(t, string(body), "secret-credential")
		if tc.write && tc.code == 200 {
			require.Contains(t, string(body), "X-Amz-Signature")
		}
		res, err = client.Post("/api/workspaces.testFileManager", req)
		require.NoError(t, err)
		res.Body.Close()
		require.Equal(t, 403, res.StatusCode)
	}
}
