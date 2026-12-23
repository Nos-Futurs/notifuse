package integration

import (
	"fmt"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/database"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkspaceProvisioning(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	sys := suite.DBManager.GetDB()
	ctx := t.Context()
	repo := suite.ServerManager.GetApp().GetWorkspaceRepository()
	id := "fresh" + uuid.NewString()[:8]
	cfg := &suite.Config.Database
	name, err := database.WorkspaceName(cfg, id)
	require.NoError(t, err)
	require.Contains(t, name, "test")
	_, err = sys.Exec("CREATE DATABASE " + pq.QuoteIdentifier(name))
	require.NoError(t, err)
	option := func(w *domain.Workspace) { w.ID = id }
	results := make(chan error, 2)
	for range 2 {
		go func() { _, e := suite.DataFactory.CreateWorkspace(option); results <- e }()
	}
	a, b := <-results, <-results
	require.NotEqual(t, a == nil, b == nil, "expected one creation, got %v and %v", a, b)
	db, err := repo.GetConnection(ctx, id)
	require.NoError(t, err)
	_, err = db.Exec("CREATE TABLE protected_data(value integer);INSERT INTO protected_data VALUES (42)")
	require.NoError(t, err)
	require.ErrorContains(t, repo.CreateDatabase(ctx, id), name)
	var n int
	require.NoError(t, db.QueryRow("SELECT value FROM protected_data").Scan(&n))
	require.Equal(t, 42, n)
	absent := "absent" + uuid.NewString()[:8]
	_, err = sys.Exec("INSERT INTO workspaces(id,name,settings,integrations,created_at,updated_at) SELECT $1,name,settings,integrations,created_at,updated_at FROM workspaces WHERE id=$2", absent, id)
	require.NoError(t, err)
	_, err = repo.GetConnection(ctx, absent)
	require.ErrorContains(t, err, "Restore")
	missing, err := database.WorkspaceName(cfg, absent)
	require.NoError(t, err)
	require.NoError(t, sys.QueryRow("SELECT COUNT(*) FROM pg_database WHERE datname=$1", missing).Scan(&n))
	require.Zero(t, n)
	strict := *cfg
	strict.ExpectExisting = true
	require.ErrorContains(t, database.CheckSystemDatabase(database.GetPostgresDSN(cfg), missing, true), "DB_EXPECT_EXISTING")
	require.ErrorContains(t, database.EnsureWorkspaceDatabaseExists(&strict, absent), "DB_EXPECT_EXISTING")
	require.NoError(t, sys.QueryRow("SELECT COUNT(*) FROM pg_database WHERE datname=$1", missing).Scan(&n))
	require.Zero(t, n)
	require.ErrorContains(t, database.SupportedPostgres(160012), "16.12")
	require.NoError(t, database.SupportedPostgres(170000))
	_, err = sys.Exec("CREATE DATABASE " + pq.QuoteIdentifier(missing))
	require.NoError(t, err)
	recovered, err := repo.GetConnection(ctx, absent)
	require.NoError(t, err)
	require.NoError(t, recovered.QueryRow("SELECT COUNT(*) FROM contacts").Scan(&n))
	var running atomic.Int32
	for range 2 {
		go func() {
			results <- database.WithStartupLock(ctx, sys, func() error {
				if running.Add(1) > 1 {
					return fmt.Errorf("overlapping migrations")
				}
				defer running.Add(-1)
				time.Sleep(30 * time.Millisecond)
				return nil
			})
		}()
	}
	for range 2 {
		require.NoError(t, <-results)
	}
}
