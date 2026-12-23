package integration

import (
	"encoding/json"
	"github.com/google/uuid"

	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestPendingInvitations(t *testing.T) {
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
	other, err := f.CreateWorkspace()
	require.NoError(t, err)
	require.NoError(t, f.AddUserToWorkspace(u.ID, ws.ID, "owner"))
	client := suite.APIClient
	require.NoError(t, client.Login(u.Email, "password"))

	db := suite.DBManager.GetDB()
	id := uuid.NewString()
	wrong := uuid.NewString()
	for token, addr := range map[string]string{id: u.Email, wrong: "other@example.net"} {
		_, err = db.Exec(`INSERT INTO workspace_invitations(id, workspace_id, inviter_id, email, permissions, expires_at, created_at, updated_at) VALUES($1,$2,$3,upper($4),'{"contacts":{"read":true}}',now()+interval '1 hour',now(),now())`, token, other.ID, u.ID, addr)
		require.NoError(t, err)
	}
	res, err := client.Get("/api/workspaces.pendingInvitations", nil)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
	var response struct {
		Invitations []map[string]string `json:"invitations"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&response))
	list := response.Invitations
	require.Len(t, list, 1)
	require.Equal(t, id, list[0]["id"])
	require.Equal(t, other.Name, list[0]["workspace_name"])
	require.NotEmpty(t, list[0]["expires_at"])
	for i, token := range []string{wrong, id, id} {
		r, err := client.Post("/api/workspaces.joinInvitation", map[string]string{"invitation_id": token})
		require.NoError(t, err)
		r.Body.Close()
		require.Equal(t, []int{404, 200, 404}[i], r.StatusCode)
	}
	var role string
	var read bool
	require.NoError(t, db.QueryRow(`SELECT role,permissions->'contacts'->>'read' FROM user_workspaces WHERE user_id=$1 AND workspace_id=$2`, u.ID, other.ID).Scan(&role, &read))
	require.Equal(t, "member", role)
	require.True(t, read)
}
