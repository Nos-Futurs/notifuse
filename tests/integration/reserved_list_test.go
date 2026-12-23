package integration

import (
	"context"
	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestReservedList(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	ws, err := suite.DataFactory.CreateWorkspace()
	require.NoError(t, err)
	repo := suite.ServerManager.GetApp().GetListRepository()
	ctx := context.Background()
	create := func() error { return repo.CreateList(ctx, ws.ID, &domain.List{ID: "readers", Name: "Readers"}) }
	require.NoError(t, create())
	var reserved domain.ReservedListID
	require.ErrorAs(t, create(), &reserved)
	require.Equal(t, "list_id_exists", reserved.Code())
	require.NoError(t, repo.DeleteList(ctx, ws.ID, "readers"))
	require.ErrorAs(t, create(), &reserved)
	require.Equal(t, "list_id_deleted", reserved.Code())
}
