package integration

import (
	"context"
	"strings"
	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/pkg/crypto"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestSecretRotation(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	db := suite.DBManager.GetDB()
	ctx := context.Background()
	// Confine all fixtures to temporary tables on one test connection.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	exec := func(q string, args ...any) { _, err := db.Exec(q, args...); require.NoError(t, err) }
	exec("CREATE TEMP TABLE settings (key text primary key,value text); CREATE TEMP TABLE workspaces(id text primary key,settings jsonb,integrations jsonb)")
	exec("CREATE TEMP TABLE authenticators (user_id text primary key,seed text)")
	defer exec("DROP TABLE pg_temp.settings, pg_temp.workspaces, pg_temp.authenticators")
	primary := strings.Repeat("p", 32)
	old := strings.Repeat("o", 32)
	retired := strings.Repeat("r", 32)
	seal := func(s, k string) string { b, err := crypto.EncryptString(s, k); require.NoError(t, err); return b }
	smtp := seal("mail-secret", old)
	exec("INSERT INTO authenticators VALUES ('u',$1)", seal("u:secret", old))
	ws := seal("workspace-secret", retired)
	integration := seal("brevo-secret", old)
	exec("INSERT INTO settings VALUES ('encrypted_smtp_password',$1)", smtp)
	exec(`INSERT INTO workspaces VALUES ('ws',jsonb_build_object('encrypted_secret_key',$1::text,'opaque',9007199254740993),jsonb_build_array(jsonb_build_object('email_provider',jsonb_build_object('brevo',jsonb_build_object('encrypted_api_key',$2::text)))))`, ws, integration)
	read := func() []string {
		var a, b, c, d string
		require.NoError(t, db.QueryRow(`SELECT value,settings->>'encrypted_secret_key',integrations#>>'{0,email_provider,brevo,encrypted_api_key}',settings->>'opaque' FROM workspaces CROSS JOIN (SELECT value FROM pg_temp.settings) AS sys`).Scan(&a, &b, &c, &d))
		return []string{a, b, c, d}
	}
	before := read()
	require.Error(t, config.PrepareSecrets(ctx, db, []string{primary, old}))
	require.Equal(t, before, read())
	require.NoError(t, config.PrepareSecrets(ctx, db, []string{primary, old, retired}))
	after := read()
	var encrypted string
	require.NoError(t, db.QueryRow("SELECT seed FROM authenticators").Scan(&encrypted))
	seed, err := crypto.DecryptFromHexString(encrypted, primary)
	require.NoError(t, err)
	require.Equal(t, "u:secret", seed)
	require.Equal(t, "9007199254740993", after[3])
	for i, want := range []string{"mail-secret", "workspace-secret", "brevo-secret"} {
		got, err := crypto.DecryptFromHexString(after[i], primary)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	require.NoError(t, config.PrepareSecrets(ctx, db, []string{primary}))
	require.Equal(t, after, read())
}
