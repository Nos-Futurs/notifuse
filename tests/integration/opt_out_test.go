package integration

import (
	"context"

	"github.com/Notifuse/notifuse/internal/migrations"
	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestOptOutRetention(t *testing.T) {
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
	members := suite.ServerManager.GetApp().GetContactListRepository()
	ctx := context.Background()
	for _, tc := range []struct {
		status          domain.ContactListStatus
		forget, expired bool
	}{
		{"unsubscribed", false, false}, {"bounced", false, false}, {"complained", false, false}, {"active", false, false}, {"unsubscribed", true, false}, {"complained", false, true},
	} {
		c, err := f.CreateContact(ws.ID)
		require.NoError(t, err)
		_, err = f.CreateContactList(ws.ID, func(m *domain.ContactList) { m.ListID = list.ID; m.Email = c.Email; m.Status = tc.status })
		require.NoError(t, err)
		delCtx := ctx
		if tc.forget {
			delCtx = domain.ForgetOptOuts(ctx)
		}
		require.NoError(t, members.DeleteForEmail(delCtx, ws.ID, c.Email))
		require.NoError(t, repo.DeleteContact(ctx, ws.ID, c.Email))
		require.NoError(t, (&migrations.OptOutMigration{}).UpdateWorkspace(ctx, suite.Config, ws, db))
		var count int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM contact_opt_outs WHERE octet_length(address_key)=32 AND expires_at BETWEEN now()+interval '3 years - 1 minute' AND now()+interval '3 years'").Scan(&count))
		retain := !tc.forget && tc.status != "active"
		require.Equal(t, retain, count == 1)
		if tc.expired {
			_, err = db.Exec("UPDATE contact_opt_outs SET expires_at=now()-interval '1 day'")
			require.NoError(t, err)
		}
		created, err := repo.UpsertContact(ctx, ws.ID, &domain.Contact{Email: c.Email})
		require.NoError(t, err)
		require.True(t, created)
		member, err := members.SubscriptionHistory(ctx, ws.ID, c.Email, list.ID)
		if retain && !tc.expired {
			require.NoError(t, err)
			require.Equal(t, tc.status, member.Status)
		} else {
			require.Nil(t, member)
			require.Error(t, err)
		}
		require.NoError(t, db.QueryRow("SELECT count(*) FROM contact_opt_outs").Scan(&count))
		require.Zero(t, count)
	}
}
