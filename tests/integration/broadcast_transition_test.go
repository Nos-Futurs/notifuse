package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"testing"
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
	_, err = db.Exec("UPDATE broadcasts SET status='cancelled' WHERE id=$1", bc.ID)
	require.NoError(t, err)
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
