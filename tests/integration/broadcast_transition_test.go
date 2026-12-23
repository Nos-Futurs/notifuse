package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestBroadcastTransitions(t *testing.T) {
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
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	system := suite.DBManager.GetDB()
	bc, err := f.CreateBroadcast(ws.ID, func(b *domain.Broadcast) {
		b.TrackingMode = "no_tracking"
		b.Status = domain.BroadcastStatusScheduled
		b.Schedule = domain.ScheduleSettings{IsScheduled: true, ScheduledDate: "2030-10-12", ScheduledTime: "10:30", Timezone: "Europe/Paris"}
	})
	require.NoError(t, err)
	repo := suite.ServerManager.GetApp().GetBroadcastRepository()
	stored, err := repo.GetBroadcast(t.Context(), ws.ID, bc.ID)
	require.NoError(t, err)
	require.Equal(t, "no_tracking", stored.TrackingMode)
	require.NoError(t, repo.UpdateBroadcast(t.Context(), stored))
	stored, err = repo.GetBroadcast(t.Context(), ws.ID, bc.ID)
	require.NoError(t, err)
	require.Equal(t, "no_tracking", stored.TrackingMode)
	post := func(op string, code int) {
		t.Helper()
		res, err := client.Post("/api/broadcasts."+op, map[string]string{"workspace_id": ws.ID, "id": bc.ID})
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, code, res.StatusCode, op)
	}
	_, err = system.Exec(`INSERT INTO tasks (id,workspace_id,broadcast_id,type,status,created_at,updated_at) VALUES(gen_random_uuid(),$1,$2,'send_broadcast','running',now(),now())`, ws.ID, bc.ID)
	require.NoError(t, err)
	post("delete", 409)
	post("unschedule", 409)
	_, err = system.Exec("UPDATE tasks SET status='pending' WHERE workspace_id=$1 AND broadcast_id=$2", ws.ID, bc.ID)
	require.NoError(t, err)
	post("unschedule", 200)
	var n int
	require.NoError(t, system.QueryRow("SELECT count(*) FROM tasks WHERE workspace_id=$1 AND broadcast_id=$2", ws.ID, bc.ID).Scan(&n))
	require.Zero(t, n)
	var status string
	var schedule domain.ScheduleSettings
	require.NoError(t, db.QueryRow("SELECT status,schedule FROM broadcasts WHERE id=$1", bc.ID).Scan(&status, &schedule))
	require.Equal(t, "draft", status)
	require.False(t, schedule.IsScheduled)
	require.Equal(t, bc.Schedule.ScheduledDate, schedule.ScheduledDate)
	require.Equal(t, bc.Schedule.ScheduledTime, schedule.ScheduledTime)
	post("unschedule", 409)
	for _, state := range []string{"paused", "testing", "test_completed", "winner_selected", "processing"} {
		_, err = db.Exec("UPDATE broadcasts SET status=$2 WHERE id=$1", bc.ID, state)
		require.NoError(t, err)
		post("delete", 409)
	}
	results := make(chan int, 2)
	for range 2 {
		go func() {
			res, e := client.Post("/api/broadcasts.cancel", map[string]string{"workspace_id": ws.ID, "id": bc.ID})
			if e != nil {
				results <- 0
				return
			}
			res.Body.Close()
			results <- res.StatusCode
		}()
	}
	require.ElementsMatch(t, []int{200, 409}, []int{<-results, <-results})
	_, err = db.Exec(`INSERT INTO email_queue(id,status,source_type,source_id,integration_id,provider_kind,contact_email,message_id,template_id,payload) VALUES ('q','processing','broadcast',$1,'i','smtp','test@example.org','m','t','{}')`, bc.ID)
	require.NoError(t, err)
	post("delete", 409)
	_, err = db.Exec("DELETE FROM email_queue WHERE id='q'")
	require.NoError(t, err)
	contact, err := f.CreateContact(ws.ID)
	require.NoError(t, err)
	template, err := f.CreateTemplate(ws.ID)
	require.NoError(t, err)
	msg, err := f.CreateMessageHistory(ws.ID, testutil.WithMessageBroadcast(bc.ID), testutil.WithMessageTemplate(template.ID), testutil.WithMessageHistoryContactEmail(contact.Email))
	require.NoError(t, err)
	post("delete", 200)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM message_history WHERE id=$1", msg.ID).Scan(&n))
	require.Equal(t, 1, n)
	post("delete", 404)
}

func TestProviderPressure(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	api := suite.ServerManager.GetApp()
	q := api.GetEmailQueueRepository()
	ctx := t.Context()
	var entries []*domain.EmailQueueEntry
	for _, provider := range []string{"a", "a", "b"} {
		bc, err := f.CreateBroadcast(ws.ID, func(b *domain.Broadcast) { b.Status = domain.BroadcastStatusProcessing })
		require.NoError(t, err)
		entries = append(entries, testutil.CreateTestEmailQueueEntry(provider, "pressure@example.com", bc.ID, domain.EmailQueueSourceBroadcast))
	}
	entries[0].Attempts = 1
	require.NoError(t, q.Enqueue(ctx, ws.ID, entries))
	retry := time.Now().Add(time.Minute)
	require.NoError(t, q.MarkAsProcessing(ctx, ws.ID, entries[0].ID))
	require.NoError(t, q.DeferLimited(ctx, ws.ID, entries[0].ID, retry, ""))
	require.Error(t, q.MarkAsProcessing(ctx, ws.ID, entries[0].ID))
	current, err := q.GetBySourceID(ctx, ws.ID, domain.EmailQueueSourceBroadcast, entries[0].SourceID)
	require.NoError(t, err)
	require.Len(t, current, 1)
	require.Equal(t, 1, current[0].Attempts)
	require.Equal(t, domain.EmailQueueStatusPending, current[0].Status)
	require.NoError(t, q.MarkAsProcessing(ctx, ws.ID, entries[1].ID))
	require.NoError(t, q.DeferLimited(ctx, ws.ID, entries[1].ID, retry, "quota"))
	for _, entry := range entries {
		bc, err := api.GetBroadcastRepository().GetBroadcast(ctx, ws.ID, entry.SourceID)
		require.NoError(t, err)
		rows, err := q.GetBySourceID(ctx, ws.ID, entry.SourceType, entry.SourceID)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		require.Equal(t, entry.Attempts, rows[0].Attempts)
		if entry.IntegrationID == "a" {
			require.Equal(t, domain.BroadcastStatusPaused, bc.Status)
			require.Equal(t, domain.EmailQueueStatusPaused, rows[0].Status)
		} else {
			require.Equal(t, domain.BroadcastStatusProcessing, bc.Status)
			require.Equal(t, domain.EmailQueueStatusPending, rows[0].Status)
		}
	}
}
