package integration

import (
	"database/sql"
	"testing"
	"time"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/retention"
	"github.com/Notifuse/notifuse/internal/service"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestRetention(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	ctx := t.Context()
	f := suite.DataFactory
	u, err := f.CreateUser()
	require.NoError(t, err)
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	require.NoError(t, f.AddUserToWorkspace(u.ID, ws.ID, "owner"))
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	system := suite.DBManager.GetDB()
	m := retention.Manager{DB: system, Workspaces: suite.ServerManager.GetApp().GetWorkspaceRepository()}
	_, err = db.Exec(`INSERT INTO contacts(email,created_at,updated_at) SELECT v,now()-interval '400 days',now()-interval '400 days' FROM unnest(array['old@example.org','click@example.org','vip@example.org']) v;
INSERT INTO contact_lists(email,list_id,status,updated_at) VALUES('vip@example.org','vip','active',now()-interval '300 days'),('old@example.org','vip','unsubscribed',now());
INSERT INTO message_history(id,contact_email,template_id,template_version,channel,message_data,sent_at,created_at,clicked_at)
VALUES ('old-message','click@example.org','welcome',1,'email','{}',now()-interval '200 days',now()-interval '200 days',now());`)
	require.NoError(t, err)
	v, err := m.Get(ctx, ws.ID)
	require.NoError(t, err)
	p := retention.Policy{Days: retention.Days{}, Lists: []string{"vip"}}
	for _, s := range v.Specs {
		p.Days[s.Key] = s.Minimum
	}
	require.Len(t, p.Days, 9)
	_, err = db.Exec(`INSERT INTO message_attachments(checksum,content,size_bytes) VALUES ('private','a',1),('shared','b',1);
UPDATE message_history SET attachments='[{"checksum":"private"},{"checksum":"shared"}]' WHERE id='old-message';
INSERT INTO message_history(id,contact_email,template_id,template_version,channel,message_data,sent_at,attachments)
VALUES('new-message','vip@example.org','welcome',1,'email','{}',now(),'[{"checksum":"shared"}]');`)
	require.NoError(t, err)
	client := suite.APIClient
	require.NoError(t, client.Login(u.Email, "password"))
	client.SetWorkspaceID(ws.ID)
	res, e := client.Get("/api/dataRetention.get", map[string]string{"workspace_id": ws.ID})
	require.NoError(t, e)
	res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
	res, e = client.Get("/api/dataRetention.getDefaults", nil)
	require.NoError(t, e)
	res.Body.Close()
	require.Equal(t, 403, res.StatusCode)
	res, e = client.Post("/api/dataRetention.preview", map[string]any{"workspace_id": ws.ID, "policy": p})
	require.NoError(t, e)
	res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
	res, e = client.Post("/api/dataRetention.set", map[string]any{"workspace_id": ws.ID, "policy": retention.Policy{Days: retention.Days{"inactive_contacts": 1}}})
	require.NoError(t, e)
	res.Body.Close()
	require.Equal(t, 400, res.StatusCode)
	r, delay, err := m.Preview(ctx, ws.ID, p)
	require.NoError(t, err)
	require.True(t, delay)
	require.EqualValues(t, 1, r["inactive_contacts"].Count)
	require.EqualValues(t, 1, r["message_history"].Count)
	require.ErrorIs(t, m.Set(ctx, ws.ID, u.ID, &p), retention.ErrNotice)
	called := 0
	m.Notify = func(address, name string, at time.Time) error {
		require.Equal(t, u.Email, address)
		require.WithinDuration(t, time.Now().Add(168*time.Hour), at, time.Minute)
		called++
		return nil
	}
	require.NoError(t, m.Set(ctx, ws.ID, u.ID, &p))
	require.Equal(t, 1, called)
	tree := &domain.TreeNode{Kind: "leaf", Leaf: &domain.TreeNodeLeaf{Source: "retention", Retention: &domain.RetentionCondition{Operator: "expires_within_days", Days: 10}}}
	stmt, args, e := service.NewQueryBuilder().BuildSQL(tree)
	require.NoError(t, e)
	var who string
	require.NoError(t, db.QueryRow(stmt, args...).Scan(&who))
	require.Equal(t, "old@example.org", who)
	tree.Leaf.Retention.Days = 1
	stmt, args, e = service.NewQueryBuilder().BuildSQL(tree)
	require.NoError(t, e)
	require.ErrorIs(t, db.QueryRow(stmt, args...).Scan(&who), sql.ErrNoRows)
	v, err = m.Get(ctx, ws.ID)
	require.NoError(t, err)
	require.NotNil(t, v.Pending)
	require.Zero(t, v.Current["inactive_contacts"])
	require.NoError(t, m.Set(ctx, ws.ID, u.ID, nil))
	v, err = m.Get(ctx, ws.ID)
	require.NoError(t, err)
	require.Nil(t, v.Pending)
	require.NoError(t, m.Set(ctx, ws.ID, u.ID, &p))
	_, err = system.Exec(`UPDATE retention_policies SET body=jsonb_set(body,'{pending,effective_at}',to_jsonb(now()-interval '1 hour')) WHERE scope=$1`, ws.ID)
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, m.Process(ctx, ws.ID))
	}
	v, err = m.Get(ctx, ws.ID)
	require.NoError(t, err)
	require.Len(t, v.Runs, 1)
	require.Nil(t, v.Pending)
	require.EqualValues(t, 1, v.Runs[0].Results["inactive_contacts"].Kept)
	r, delay, err = m.Preview(ctx, ws.ID, p)
	require.NoError(t, err)
	require.False(t, delay)
	require.Zero(t, r["inactive_contacts"].Count)
	require.Zero(t, r["message_history"].Count)
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM contacts WHERE email IN ('vip@example.org','click@example.org')").Scan(&count))
	require.Equal(t, 2, count)
	var remaining string
	require.NoError(t, db.QueryRow("SELECT string_agg(checksum,',') FROM message_attachments").Scan(&remaining))
	require.Equal(t, "shared", remaining)
	res, e = client.Post("/api/dataRetention.exportRuns", map[string]string{"workspace_id": ws.ID})
	require.NoError(t, e)
	res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
	require.Equal(t, "text/csv", res.Header.Get("Content-Type"))
}
