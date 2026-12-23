package integration

import (
	"context"
	"encoding/json"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/database/schema"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/migrations"
	"github.com/Notifuse/notifuse/internal/repository"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"net/url"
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
	t.Run("old scheduled sends require completed tasks and delivery", func(t *testing.T) {
		b, e := f.CreateBroadcast(ws.ID, func(b *domain.Broadcast) { b.Status = domain.BroadcastStatusScheduled; b.TestSettings.Enabled = true })
		require.NoError(t, e)
		_, e = system.Exec(`INSERT INTO tasks(id,workspace_id,broadcast_id,type,status,created_at,updated_at) VALUES(gen_random_uuid(),$1,$2,'send_broadcast','completed',now(),now())`, ws.ID, b.ID)
		require.NoError(t, e)
		check := func(expected string) {
			require.NoError(t, migrations.ReconcileCompletedTests(t.Context(), system, db, ws.ID))
			var status string
			require.NoError(t, db.QueryRow("SELECT status FROM broadcasts WHERE id=$1", b.ID).Scan(&status))
			require.Equal(t, expected, status)
		}
		check("scheduled")
		tpl, e := f.CreateTemplate(ws.ID)
		require.NoError(t, e)
		contact, e := f.CreateContact(ws.ID)
		require.NoError(t, e)
		_, e = f.CreateMessageHistory(ws.ID, testutil.WithMessageHistoryContactEmail(contact.Email), testutil.WithMessageTemplate(tpl.ID), func(m *domain.MessageHistory) { m.BroadcastID = &b.ID })
		require.NoError(t, e)
		_, e = system.Exec("UPDATE tasks SET status='running' WHERE broadcast_id=$1", b.ID)
		require.NoError(t, e)
		check("scheduled")
		_, e = system.Exec("UPDATE tasks SET status='completed' WHERE broadcast_id=$1", b.ID)
		require.NoError(t, e)
		check("processed")
		check("processed")
	})
	t.Run("sender must still exist before scheduling or resuming", func(t *testing.T) {
		integration, e := f.SetupWorkspaceWithSMTPProvider(ws.ID)
		require.NoError(t, e)
		require.NotEmpty(t, integration.EmailProvider.Senders)
		id := integration.EmailProvider.Senders[0].ID
		require.NotEmpty(t, id)
		draft, e := f.CreateBroadcast(ws.ID, func(b *domain.Broadcast) { b.Audience.List = "newsletter"; b.ChannelType = "email" })
		require.NoError(t, e)
		call := func(op string, body map[string]any, expected int) {
			t.Helper()
			body["id"] = draft.ID
			body["workspace_id"] = ws.ID
			res, e := client.Post("/api/broadcasts."+op, body)
			require.NoError(t, e)
			defer res.Body.Close()
			require.Equal(t, expected, res.StatusCode, op)
		}
		update := func(sender string, code int) {
			t.Helper()
			call("update", map[string]any{"name": draft.Name, "test_settings": map[string]any{"variations": []map[string]string{{"template_id": "forest", "variation_name": "A", "sender_id": sender}}}}, code)
		}
		update("unknown", 400)
		update(id, 200)
		var saved string
		require.NoError(t, db.QueryRow("SELECT test_settings#>>'{variations,0,sender_id}' FROM broadcasts WHERE id=$1", draft.ID).Scan(&saved))
		require.Equal(t, id, saved)
		_, e = db.Exec(`UPDATE broadcasts SET test_settings=jsonb_set(test_settings,'{variations,0,sender_id}','"removed"') WHERE id=$1`, draft.ID)
		require.NoError(t, e)
		call("schedule", map[string]any{"scheduled_date": "2099-01-08", "scheduled_time": "10:00", "timezone": "UTC"}, 400)
		_, e = db.Exec("UPDATE broadcasts SET status='paused',paused_at=now() WHERE id=$1", draft.ID)
		require.NoError(t, e)
		call("resume", map[string]any{}, 400)
		update(id, 200)
		var state string
		require.NoError(t, db.QueryRow("SELECT status FROM broadcasts WHERE id=$1", draft.ID).Scan(&state))
		require.Equal(t, "paused", state)
	})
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
	for _, phase := range []string{"testing", "test_completed", "winner_selected"} {
		_, err = db.Exec(`UPDATE broadcasts SET status=$2::text,started_at=now(),test_settings=jsonb_set(test_settings,'{enabled}','true'),
 test_sent_at=CASE WHEN $2='testing' THEN NULL ELSE now() END,winning_template=CASE WHEN $2='winner_selected' THEN 'green' ELSE NULL END WHERE id=$1`, bc.ID, phase)
		require.NoError(t, err)
		post("pause", 200)
		if phase == "test_completed" {
			_, err = db.Exec("UPDATE broadcasts SET paused_at=now()-interval '10 minutes',test_sent_at=now()-interval '12 minutes' WHERE id=$1", bc.ID)
			require.NoError(t, err)
		}
		post("resume", 200)
		if phase == "test_completed" {
			var frozen bool
			require.NoError(t, db.QueryRow("SELECT test_sent_at BETWEEN now()-interval '3 minutes' AND now()-interval '1 minute' FROM broadcasts WHERE id=$1", bc.ID).Scan(&frozen))
			require.True(t, frozen)
		}
		require.NoError(t, db.QueryRow("SELECT status FROM broadcasts WHERE id=$1", bc.ID).Scan(&status))
		require.Equal(t, phase, status)
		post("cancel", 200)
	}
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
	for i := 0; i < 4; i++ {
		m, e := f.CreateMessageHistory(ws.ID, testutil.WithMessageBroadcast(bc.ID), testutil.WithMessageTemplate(template.ID), testutil.WithMessageHistoryContactEmail(contact.Email))
		require.NoError(t, e)
		_, e = db.Exec("UPDATE message_history SET opened_at=TIMESTAMPTZ '2026-04-04 01:00:00.123456Z'+$2 * interval '1 second' WHERE id=$1", m.ID, i/2)
		require.NoError(t, e)
	}
	var orders [][]string
	for _, order := range []string{"asc", "desc"} {
		q := url.Values{"workspace_id": {ws.ID}, "broadcast_id": {bc.ID}, "order_by": {"opened_at"}, "order": {order}, "limit": {"1"}}
		var ids []string
		for {
			res, e := client.Get("/api/messages.list?" + q.Encode())
			require.NoError(t, e)
			require.Equal(t, 200, res.StatusCode)
			var page domain.MessageListResult
			e = json.NewDecoder(res.Body).Decode(&page)
			res.Body.Close()
			require.NoError(t, e)
			require.Len(t, page.Messages, 1)
			require.NotNil(t, page.Messages[0].OpenedAt)
			require.NotContains(t, ids, page.Messages[0].ID)
			ids = append(ids, page.Messages[0].ID)
			require.LessOrEqual(t, len(ids), 4)
			if page.NextCursor == "" {
				break
			}
			q.Set("cursor", page.NextCursor)
		}
		require.Len(t, ids, 4)
		orders = append(orders, ids)
		q.Set("order_by", "clicked_at")
		res, e := client.Get("/api/messages.list?" + q.Encode())
		require.NoError(t, e)
		res.Body.Close()
		require.Equal(t, 400, res.StatusCode)
	}
	for i, id := range orders[0] {
		require.Equal(t, id, orders[1][3-i])
	}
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
	events := domain.NewInMemoryEventBus()
	notices := make(chan string, 4)
	events.Subscribe(domain.EventBroadcastCircuitBreaker, func(_ context.Context, e domain.EventPayload) {
		notices <- e.EntityID
	})
	q := repository.NewNotifyingQueue(api.GetWorkspaceRepository(), events)
	ctx := t.Context()
	var entries []*domain.EmailQueueEntry
	for _, provider := range []string{"a", "a", "b"} {
		bc, err := f.CreateBroadcast(ws.ID, func(b *domain.Broadcast) { b.Status = domain.BroadcastStatusProcessing })
		require.NoError(t, err)
		entries = append(entries, testutil.CreateTestEmailQueueEntry(provider, "pressure@example.com", bc.ID, domain.EmailQueueSourceBroadcast))
	}
	entries[0].Attempts = 1
	require.NoError(t, q.Enqueue(ctx, ws.ID, entries))
	isolated, e := q.FetchProvider(ctx, ws.ID, "b", 10)
	require.NoError(t, e)
	require.Len(t, isolated, 1)
	require.Equal(t, entries[2].ID, isolated[0].ID)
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
	var received []string
	for range 2 {
		select {
		case id := <-notices:
			received = append(received, id)
		case <-time.After(2 * time.Second):
			t.Fatal("missing pause notification")
		}
	}
	require.ElementsMatch(t, []string{entries[0].SourceID, entries[1].SourceID}, received)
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

func TestBatchClaims(t *testing.T) {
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

	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	bc, err := f.CreateBroadcast(ws.ID, func(b *domain.Broadcast) {
		b.Status = domain.BroadcastStatusTesting
		b.TestSettings.Enabled = true
		b.TestSettings.Variations = []domain.BroadcastVariation{{TemplateID: "green"}, {TemplateID: "red"}}
	})
	require.NoError(t, err)
	add := func(email, template string) error {
		e := testutil.CreateTestEmailQueueEntry("fake-provider", email, bc.ID, domain.EmailQueueSourceBroadcast)
		e.TemplateID = template
		return q.EnqueueBroadcast(ctx, ws.ID, []*domain.EmailQueueEntry{e})
	}
	changed := testutil.CreateTestEmailQueueEntry("fake-provider", "stale@example.org", bc.ID, domain.EmailQueueSourceBroadcast)
	changed.TemplateID = "green"
	changed.Payload.EmailOptions.SenderID = "previous"
	require.ErrorIs(t, q.EnqueueBroadcast(ctx, ws.ID, []*domain.EmailQueueEntry{changed}), domain.ErrBatchChanged)
	results := make(chan error, 8)
	for range 8 {
		go func() { results <- add("one@example.org", "red") }()
	}
	for range 8 {
		require.NoError(t, <-results)
	}
	var n int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM email_queue WHERE source_id=$1", bc.ID).Scan(&n))
	require.Equal(t, 1, n)
	_, err = db.Exec("DELETE FROM email_queue WHERE source_id=$1", bc.ID)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE broadcasts SET winning_template='green',status='winner_selected' WHERE id=$1", bc.ID)
	require.NoError(t, err)
	require.ErrorIs(t, add("two@example.org", "red"), domain.ErrBatchChanged)
	require.NoError(t, add("one@example.org", "green"))
	require.NoError(t, add("two@example.org", "green"))
	_, err = db.Exec("UPDATE broadcasts SET status='paused' WHERE id=$1", bc.ID)
	require.NoError(t, err)
	require.ErrorIs(t, add("three@example.org", "green"), domain.ErrBatchChanged)
	r := api.GetBroadcastRepository()
	saved, err := r.GetBroadcast(ctx, ws.ID, bc.ID)
	require.NoError(t, err)
	require.Equal(t, 1, saved.TestPhaseRecipientCount)
	require.Equal(t, 1, saved.WinnerPhaseRecipientCount)
	saved.Status = domain.BroadcastStatusProcessed
	require.Error(t, r.UpdateBroadcast(ctx, saved))
	page, err := r.ListBroadcasts(ctx, domain.ListBroadcastsParams{WorkspaceID: ws.ID, Limit: 1})
	require.NoError(t, err)
	require.Len(t, page.Broadcasts, 1)
	require.Equal(t, 1, page.Broadcasts[0].WinnerPhaseRecipientCount)
	require.Equal(t, domain.BroadcastStatusPaused, page.Broadcasts[0].Status)
	_, err = db.Exec("UPDATE broadcasts SET started_at=NULL WHERE id=$1", bc.ID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO message_history(id,contact_email,broadcast_id,template_id,template_version,channel,message_data,sent_at)
 SELECT gen_random_uuid(),'fixture@example.org',$1,'green',1,'email','{}',d::timestamptz FROM unnest(ARRAY['2024-01-03T00:00:00Z','2024-01-01T00:00:00Z']) d`, bc.ID)
	require.NoError(t, err)
	for range 2 {
		_, err = db.Exec(schema.BroadcastStartBackfill)
		require.NoError(t, err)
	}
	var start time.Time
	require.NoError(t, db.QueryRow("SELECT started_at FROM broadcasts WHERE id=$1", bc.ID).Scan(&start))
	require.Equal(t, "2024-01-01", start.UTC().Format("2006-01-02"))
	_, err = db.Exec("UPDATE broadcasts SET status='cancelled' WHERE id=$1", bc.ID)
	require.NoError(t, err)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM broadcast_claims WHERE broadcast_id=$1", bc.ID).Scan(&n))
	require.Zero(t, n)
}

func TestBroadcastRetry(t *testing.T) {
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

	list, err := f.CreateList(ws.ID)
	require.NoError(t, err)
	bc, err := f.CreateBroadcast(ws.ID, func(b *domain.Broadcast) { b.Status = domain.BroadcastStatusProcessed; b.Audience.List = list.ID })
	require.NoError(t, err)
	template, err := f.CreateTemplate(ws.ID)
	require.NoError(t, err)
	q := suite.ServerManager.GetApp().GetEmailQueueRepository()
	var retryID string
	for _, mode := range []string{"eligible", "removed", "optout", "expired", "accepted"} {
		c, err := f.CreateContact(ws.ID)
		require.NoError(t, err)
		_, err = f.CreateContactList(ws.ID, func(m *domain.ContactList) {
			m.ListID = list.ID
			m.Email = c.Email
			m.Status = "active"
			if mode == "optout" {
				m.Status = "unsubscribed"
			}
		})
		require.NoError(t, err)
		if mode == "removed" {
			_, err = db.Exec("UPDATE contact_lists SET deleted_at=now() WHERE email=$1", c.Email)
			require.NoError(t, err)
		}
		msg, err := f.CreateMessageHistory(ws.ID, testutil.WithMessageBroadcast(bc.ID), testutil.WithMessageTemplate(template.ID), testutil.WithMessageHistoryContactEmail(c.Email))
		require.NoError(t, err)
		if mode != "accepted" {
			_, err = db.Exec("UPDATE message_history SET failed_at=now(),delivered_at=NULL,opened_at=NULL,clicked_at=NULL,bounced_at=NULL,complained_at=NULL,unsubscribed_at=NULL WHERE id=$1", msg.ID)
			require.NoError(t, err)
		}
		entry := testutil.CreateTestEmailQueueEntry("isolated", c.Email, bc.ID, domain.EmailQueueSourceBroadcast)
		entry.Payload.ListID = list.ID
		entry.MessageID = msg.ID
		require.NoError(t, q.Enqueue(t.Context(), ws.ID, []*domain.EmailQueueEntry{entry}))
		require.NoError(t, q.MarkAsProcessing(t.Context(), ws.ID, entry.ID))
		require.NoError(t, q.MarkAsFailed(t.Context(), ws.ID, entry.ID, "provider refused", nil))
		require.Error(t, q.MarkAsProcessing(t.Context(), ws.ID, entry.ID))
		if mode == "eligible" {
			retryID = entry.ID
		}
		if mode == "expired" {
			_, err = db.Exec("UPDATE email_queue SET updated_at=now()-interval '8 days' WHERE id=$1", entry.ID)
			require.NoError(t, err)
		}
	}
	n, err := q.PauseBySource(t.Context(), ws.ID, domain.EmailQueueSourceBroadcast, bc.ID)
	require.NoError(t, err)
	require.Zero(t, n)
	body := map[string]string{"workspace_id": ws.ID, "id": bc.ID}
	call := func(want int) {
		res, err := client.Post("/api/broadcasts.retryFailed", body)
		require.NoError(t, err)
		defer res.Body.Close()
		var reply map[string]any
		require.NoError(t, json.NewDecoder(res.Body).Decode(&reply))
		require.Equal(t, want, res.StatusCode, reply)
		if want == 200 {
			require.EqualValues(t, 1, reply["requeued"])
		}
	}
	_, err = db.Exec("UPDATE broadcasts SET status='paused' WHERE id=$1", bc.ID)
	require.NoError(t, err)
	call(409)
	_, err = db.Exec("UPDATE broadcasts SET status='processed' WHERE id=$1", bc.ID)
	require.NoError(t, err)
	call(200)
	call(409)
	var eligible string
	require.NoError(t, db.QueryRow("SELECT id FROM email_queue WHERE status='pending' AND attempts=0").Scan(&eligible))
	require.Equal(t, retryID, eligible)
	res, err := client.Get("/api/messages.list", map[string]string{"workspace_id": ws.ID, "broadcast_id": bc.ID, "is_sent": "true"})
	require.NoError(t, err)
	defer res.Body.Close()
	var result domain.MessageListResult
	require.NoError(t, json.NewDecoder(res.Body).Decode(&result))
	require.Len(t, result.Messages, 1)
}
