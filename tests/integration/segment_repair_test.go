package integration

import (
	"context"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/service"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSegmentRepair(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	ws, err := suite.DataFactory.CreateWorkspace()
	require.NoError(t, err)
	db := suite.DBManager.GetDB()
	ctx := context.Background()
	tenant, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	contacts := suite.ServerManager.GetApp().GetContactRepository()
	_, err = tenant.Exec(`INSERT INTO contacts(email) VALUES ('a@example.org'),('b@example.org'),('c@example.org');
 INSERT INTO segments (id,name,color,tree,timezone,version,status) VALUES ('recent','Recent','blue','{}','UTC',2,'active')`)
	require.NoError(t, err)
	page, err := contacts.GetBatchForSegment(ctx, ws.ID, "", 2)
	require.NoError(t, err)
	require.Equal(t, []string{"a@example.org", "b@example.org"}, page)
	cursor := page[1]
	state := &domain.BuildSegmentState{SegmentID: "recent", Version: 2}
	match := func(pattern string) {
		require.NoError(t, service.ApplySegmentBatch(ctx, tenant, "SELECT email FROM contacts WHERE email LIKE $1", []any{pattern}, page, state))
	}
	match("%")
	require.Equal(t, 2, state.MatchedCount)
	match("never")
	var remaining int
	require.NoError(t, tenant.QueryRow("SELECT count(*) FROM contact_segments WHERE segment_id='recent'").Scan(&remaining))
	require.Zero(t, remaining)
	_, err = tenant.Exec("DELETE FROM contacts WHERE email='a@example.org'")
	require.NoError(t, err)
	page, err = contacts.GetBatchForSegment(ctx, ws.ID, cursor, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"c@example.org"}, page)
	repo := suite.ServerManager.GetApp().GetTaskRepository()
	repair := repo.(interface{ RepairSegmentTasks(context.Context) error })
	require.NoError(t, repair.RepairSegmentTasks(ctx))
	_, err = db.Exec("DELETE FROM tasks WHERE workspace_id=$1 AND type='process_contact_segment_queue'", ws.ID)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE tasks SET status='failed',retry_count=4 WHERE workspace_id=$1 AND type='check_segment_recompute'", ws.ID)
	require.NoError(t, err)
	done := make(chan error, 6)
	for range 6 {
		go func() { done <- repair.RepairSegmentTasks(ctx) }()
	}
	for range 6 {
		require.NoError(t, <-done)
	}
	for _, kind := range []string{"process_contact_segment_queue", "check_segment_recompute"} {
		var id string
		var count int
		require.NoError(t, db.QueryRow("SELECT min(id::text), count(*) FROM tasks WHERE workspace_id=$1 AND type=$2 AND status='pending'", ws.ID, kind).Scan(&id, &count))
		require.Equal(t, 1, count)
		for range 6 {
			require.NoError(t, repo.MarkAsFailed(ctx, ws.ID, id, "transient"))
		}
		task, err := repo.Get(ctx, ws.ID, id)
		require.NoError(t, err)
		require.Equal(t, "pending", string(task.Status))
		require.NotNil(t, task.NextRunAfter)
		require.Equal(t, 6, task.RetryCount)
	}
}
