package integration

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestBroadcastSuppression(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	list, err := f.CreateList(ws.ID)
	require.NoError(t, err)
	repo := suite.ServerManager.GetApp().GetContactRepository()
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	for _, status := range []domain.ContactListStatus{"active", "unsubscribed", "bounced", "complained"} {
		c, err := f.CreateContact(ws.ID)
		require.NoError(t, err)
		_, err = f.CreateContactList(ws.ID, func(m *domain.ContactList) { m.ListID = list.ID; m.Email = c.Email; m.Status = status })
		require.NoError(t, err)
		if status == "bounced" || status == "complained" {
			require.NoError(t, f.UpdateContactListStatus(ws.ID, c.Email, list.ID, "unsubscribed"))
			var actual string
			require.NoError(t, db.QueryRow("SELECT status FROM contact_lists WHERE email=$1 AND list_id=$2", c.Email, list.ID).Scan(&actual))
			require.Equal(t, string(status), actual)
		}
	}
	for payload, want := range map[string]int{`{"audience":{}}`: 1, `{"audience":{"exclude_unsubscribed":false}}`: 2} {
		var in domain.CreateBroadcastRequest
		require.NoError(t, json.Unmarshal([]byte(payload), &in))
		in.Audience.List = list.ID
		n, err := repo.CountContactsForBroadcast(context.Background(), ws.ID, in.Audience)
		require.NoError(t, err)
		require.Equal(t, want, n)
		contacts, err := repo.GetContactsForBroadcast(context.Background(), ws.ID, in.Audience, 100, "")
		require.NoError(t, err)
		require.Len(t, contacts, want)
	}
}
