package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/repository"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestTimelineAccess(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	ws, err := suite.DataFactory.CreateWorkspace()
	require.NoError(t, err)
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	const email = "history@example.org"
	_, err = db.Exec(`INSERT INTO contact_timeline(email,operation,entity_type,changes,created_at)
 SELECT $1,'insert',kind,'{}',now()+n*interval '1 second'
 FROM unnest(ARRAY['contact','web_page','message_history','web_session','inbound_webhook_event']) WITH ORDINALITY AS e(kind,n)`, email)
	require.NoError(t, err)
	repo := repository.NewContactTimelineRepository(suite.ServerManager.GetApp().GetWorkspaceRepository())
	for _, tc := range []struct {
		access domain.TimelineAccess
		want   []string
	}{
		{domain.TimelineAccess{}, []string{"contact"}},
		{domain.TimelineAccess{Web: true}, []string{"web_session", "web_page", "contact"}},
		{domain.TimelineAccess{Messages: true}, []string{"inbound_webhook_event", "message_history", "contact"}},
		{domain.TimelineAccess{Messages: true, Web: true}, []string{"inbound_webhook_event", "web_session", "message_history", "web_page", "contact"}},
	} {
		var cursor *string
		for _, kind := range tc.want {
			entries, next, err := repo.ListVisible(t.Context(), ws.ID, email, 1, cursor, tc.access)
			require.NoError(t, err)
			require.Len(t, entries, 1)
			require.Equal(t, kind, entries[0].EntityType)
			cursor = next
		}
		require.Nil(t, cursor)
	}

	for _, address := range []string{email, "x" + email} {
		_, err = suite.DataFactory.CreateContact(ws.ID, func(c *domain.Contact) { c.Email = address })
		require.NoError(t, err)
	}
	contacts, err := suite.ServerManager.GetApp().GetContactRepository().GetContacts(t.Context(), &domain.GetContactsRequest{WorkspaceID: ws.ID, ExactEmail: email, Limit: 1})
	require.NoError(t, err)
	require.Len(t, contacts.Contacts, 1)
	require.Equal(t, email, contacts.Contacts[0].Email)
	message, err := suite.DataFactory.CreateMessageHistory(ws.ID, testutil.WithMessageContact(email), testutil.WithMessageTemplate("history"))
	require.NoError(t, err)
	var encrypted bool
	require.NoError(t, db.QueryRow("SELECT (message_data->'data') ? '_encrypted' FROM message_history WHERE id=$1", message.ID).Scan(&encrypted))
	require.True(t, encrypted)
	entries, _, err := repo.ListVisible(t.Context(), ws.ID, email, 50, nil, domain.TimelineAccess{Messages: true})
	require.NoError(t, err)
	found := false
	for _, entry := range entries {
		if entry.EntityData["id"] != message.ID {
			continue
		}
		envelope := entry.EntityData["message_data"].(map[string]any)
		require.Equal(t, message.MessageData.Data, envelope["data"])
		require.Equal(t, message.MessageData.Metadata, envelope["metadata"])
		found = true
	}
	require.True(t, found)
}
