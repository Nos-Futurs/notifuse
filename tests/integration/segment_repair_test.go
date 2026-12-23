package integration

import (
	"context"
	"encoding/json"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/database/schema"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/migrations"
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
	t.Run("silent cleanup", func(t *testing.T) {
		tx, e := tenant.Begin()
		require.NoError(t, e)
		defer tx.Rollback()
		_, e = tx.Exec(`INSERT INTO contact_segments(email,segment_id,version,matched_at) VALUES ('missing@example.org','recent',2,now()),('a@example.org','recent',2,now());
 ALTER TABLE contact_segments DISABLE TRIGGER webhook_contact_segments;`)
		require.NoError(t, e)
		var before, after, count int
		require.NoError(t, tx.QueryRow("SELECT count(*) FROM contact_timeline").Scan(&before))
		for range 2 {
			_, e = tx.Exec(schema.RemoveStaleMemberships)
			require.NoError(t, e)
		}
		require.NoError(t, tx.QueryRow("SELECT count(*) FROM contact_timeline").Scan(&after))
		require.Equal(t, before, after)
		var email string
		require.NoError(t, tx.QueryRow("SELECT count(*),min(email) FROM contact_segments WHERE segment_id='recent'").Scan(&count, &email))
		require.Equal(t, 1, count)
		require.Equal(t, "a@example.org", email)
		require.NoError(t, tx.QueryRow("SELECT count(*) FROM pg_trigger WHERE tgrelid='contact_segments'::regclass AND ((tgname='webhook_contact_segments' AND tgenabled='D') OR (tgname='contact_segment_changes_trigger' AND tgenabled='O'))").Scan(&count))
		require.Equal(t, 2, count)
	})
	_, err = tenant.Exec("DELETE FROM contacts WHERE email='a@example.org'")
	require.NoError(t, err)
	page, err = contacts.GetBatchForSegment(ctx, ws.ID, cursor, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"c@example.org"}, page)
	_, err = tenant.Exec(`UPDATE contacts SET custom_json_1=CASE WHEN email='b@example.org' THEN '{"tier":"gold","score":"42","date":"2026-02-28"}'::jsonb ELSE '{"tier":"silver","score":"1e999999999","date":"2026-02-30"}'::jsonb END`)
	require.NoError(t, err)
	qb := service.NewQueryBuilder()
	for _, filter := range []*domain.DimensionFilter{
		{FieldName: "custom_json_1", FieldType: "string", Operator: "equals", JSONPath: []string{"tier"}, StringValues: []string{"gold"}},
		{FieldName: "custom_json_1", FieldType: "number", Operator: "gt", JSONPath: []string{"score"}, NumberValues: []float64{40}},
		{FieldName: "custom_json_1", FieldType: "time", Operator: "after_date", JSONPath: []string{"date"}, StringValues: []string{"2026-01-01"}},
	} {
		tree := &domain.TreeNode{Kind: "leaf", Leaf: &domain.TreeNodeLeaf{Source: "contacts", Contact: &domain.ContactCondition{Filters: []*domain.DimensionFilter{filter}}}}
		query, args, e := qb.BuildMembershipSQL(tree)
		require.NoError(t, e)
		var found string
		require.NoError(t, tenant.QueryRow("SELECT string_agg(email,',') FROM ("+query+") q", args...).Scan(&found))
		require.Equal(t, "b@example.org", found)
		if filter.FieldType == "time" {
			issue := qb.ContactValueError(ctx, tenant, tree)
			require.ErrorContains(t, issue, "c@example.org")
			require.ErrorContains(t, issue, "2026-02-30")
			require.ErrorContains(t, issue, "custom_json_1.date")
		}
		raw, e := json.Marshal(tree)
		require.NoError(t, e)
		_, err = tenant.Exec("UPDATE segments SET tree=$1 WHERE id='recent'", string(raw))
		require.NoError(t, err)
		for range 2 {
			require.NoError(t, migrations.RefreshSegmentFilters(ctx, tenant))
		}
	}
	var version int
	require.NoError(t, tenant.QueryRow("SELECT version FROM segments WHERE id='recent' AND recompute_after<=now()").Scan(&version))
	require.Equal(t, 5, version)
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
