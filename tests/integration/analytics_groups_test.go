package integration

import (
	"context"
	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/pkg/analytics"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestAnalyticsGroupWindow(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	db := suite.DBManager.GetDB()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec("CREATE TEMP TABLE events AS SELECT i AS region, '2026-01-01 10:00:00+00'::timestamptz AS stamp FROM generate_series(1,50005) i")
	require.NoError(t, err)
	schema := analytics.SchemaDefinition{Name: "events", Measures: map[string]analytics.MeasureDefinition{"total": {Type: "count", SQL: "COUNT(*)"}}, Dimensions: map[string]analytics.DimensionDefinition{"region": {Type: "number"}, "stamp": {Type: "time"}}}
	limit, offset := 2, 100001
	q := analytics.Query{Schema: "events", Dimensions: []string{"region"}, Measures: []string{"total"}, TimeDimensions: []analytics.TimeDimension{{Dimension: "stamp", Granularity: "day", DateRange: &[2]string{"2026-01-01", "2026-01-02"}}}, Limit: &limit, Offset: &offset}
	res, err := q.Query(ctx, tx, schema)
	require.NoError(t, err)
	require.Len(t, res.Data, 2)
	require.EqualValues(t, 50001, res.Data[0]["region"])
	require.EqualValues(t, 0, res.Data[0]["total"])
	require.EqualValues(t, 50002, res.Data[1]["region"])
	require.EqualValues(t, 1, res.Data[1]["total"])
	q.Limit, q.Offset, q.TimeDimensions = nil, nil, nil
	_, err = q.Query(ctx, tx, schema)
	var invalid *analytics.InputError
	require.ErrorAs(t, err, &invalid)
}
