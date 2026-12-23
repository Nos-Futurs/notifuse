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
}
