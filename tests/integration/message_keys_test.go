package integration

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/migrations"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestMessageReservation(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	ws, err := suite.DataFactory.CreateWorkspace()
	require.NoError(t, err)
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`DROP INDEX message_external_once;
 INSERT INTO message_history(id,external_id,contact_email,template_id,template_version,channel,message_data,sent_at,created_at)
 SELECT n,k,'old@example.org','welcome',1,'email','{}',now(),created FROM (VALUES
 ('a','old',now()),('b','old',now()-interval '1 day'),('c','',now()),('d','',now())) v(n,k,created)`)
	require.NoError(t, err)
	migration := &migrations.MessageKeys{}
	for range 2 {
		require.NoError(t, migration.UpdateWorkspace(ctx, suite.Config, ws, tx))
	}
	var winner string
	var total, keys int
	require.NoError(t, tx.QueryRow("SELECT count(*),count(external_id),max(id) FILTER (WHERE external_id='old') FROM message_history").Scan(&total, &keys, &winner))
	require.Equal(t, 4, total)
	require.Equal(t, 1, keys)
	require.Equal(t, "b", winner)
	require.NoError(t, tx.Commit())
	api := suite.ServerManager.GetApp()
	contacts := api.GetContactRepository()
	history := api.GetMessageHistoryRepository()
	const parallel = 12
	type result struct {
		id            string
		created, send bool
		err           error
	}
	out := make(chan result, parallel)
	start := make(chan struct{})
	for i := range parallel {
		go func() {
			<-start
			addr := "same@example.org"
			created, err := contacts.UpsertContact(ctx, ws.ID, &domain.Contact{Email: addr})
			if err != nil {
				out <- result{err: err}
				return
			}
			key := "same-key"
			now := time.Now().UTC()
			msg := &domain.MessageHistory{ID: fmt.Sprintf("send-%d", i), ContactEmail: addr, ExternalID: &key, TemplateID: "welcome", TemplateVersion: 7, Channel: "email", SentAt: now, CreatedAt: now, UpdatedAt: now}
			err = history.Create(ctx, ws.ID, ws.Settings.SecretKey, msg)
			var existing *domain.ExistingMessage
			if errors.As(err, &existing) {
				out <- result{id: existing.ID, created: created}
				return
			}
			out <- result{id: msg.ID, created: created, send: err == nil, err: err}
		}()
	}
	close(start)
	ids := map[string]bool{}
	inserts, sends := 0, 0
	for range parallel {
		r := <-out
		require.NoError(t, r.err)
		ids[r.id] = true
		if r.created {
			inserts++
		}
		if r.send {
			sends++
		}
	}
	require.Equal(t, 1, inserts)
	require.Equal(t, 1, sends)
	require.Len(t, ids, 1)
}
