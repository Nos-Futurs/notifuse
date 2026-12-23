package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/service"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestDemoSends(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, e := f.CreateWorkspace()
	require.NoError(t, e)
	db, e := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, e)
	b, e := f.CreateBroadcast(ws.ID)
	require.NoError(t, e)
	winner := time.Now().UTC().Add(-48 * time.Hour)
	_, e = db.Exec("UPDATE broadcasts SET winner_sent_at=$1 WHERE id=$2", winner, b.ID)
	require.NoError(t, e)
	tpl, e := f.CreateTemplate(ws.ID)
	require.NoError(t, e)
	var ids []string
	for _, minutes := range []int{-45, -30, 10, 20, 30} {
		c, e := f.CreateContact(ws.ID)
		require.NoError(t, e)
		m, e := f.CreateMessageHistory(ws.ID, testutil.WithMessageHistoryContactEmail(c.Email), testutil.WithMessageTemplate(tpl.ID), func(m *domain.MessageHistory) {
			m.BroadcastID = &b.ID
			m.SentAt = winner.Add(time.Duration(minutes) * time.Minute)
		})
		require.NoError(t, e)
		ids = append(ids, m.ID)
	}
	for range 2 {
		require.NoError(t, service.FinishDemoSends(t.Context(), db, ids))
	}
	var sample, remaining, aligned int
	require.NoError(t, db.QueryRow("SELECT test_phase_recipient_count,winner_phase_recipient_count FROM broadcasts WHERE id=$1", b.ID).Scan(&sample, &remaining))
	require.Equal(t, 2, sample)
	require.Equal(t, 3, remaining)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM contact_timeline t JOIN message_history m ON t.entity_id=m.id WHERE t.kind='email.sent' AND t.created_at=m.sent_at AND m.broadcast_id=$1", b.ID).Scan(&aligned))
	require.Equal(t, 5, aligned)
}
