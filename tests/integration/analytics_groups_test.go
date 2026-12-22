package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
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
	_, err = tx.Exec(`
 CREATE TEMP TABLE broadcasts(status text,enqueued_count int,test_settings jsonb);
 INSERT INTO broadcasts VALUES ('processing',77,'{"enabled":true}'),('processed',1200,'{}'),('processed',0,'{}'),('draft',0,'{"enabled":true}');
 CREATE TEMP TABLE email_queue(status text, attempts int,max_attempts int,next_retry_at timestamptz);
 INSERT INTO email_queue VALUES ('paused',0,3,NULL),('failed',1,3,NULL),('failed',1,3,now()),('failed',3,3,now());
 CREATE TEMP TABLE automation_node_executions(action text,output jsonb);
 INSERT INTO automation_node_executions VALUES ('failed',NULL),('completed',NULL),('completed','{"skipped":true}'),('completed','{"error":"unavailable"}');`)
	require.NoError(t, err)
	for name, want := range map[string]map[string]int{
		"broadcasts":                 {"count_sending": 1, "completed_broadcasts_count": 2, "count_with_ab_test": 2, "count_large_broadcasts": 1, "sum_recipients": 1200, "min_recipients": 1200},
		"email_queue":                {"count_paused": 1, "count_retryable": 1},
		"automation_node_executions": {"count_completed": 1, "count_skipped": 1, "count_failed": 1, "count_errors": 1},
	} {
		q := analytics.Query{Schema: name}
		for key := range want {
			q.Measures = append(q.Measures, key)
		}
		got, err := q.Query(ctx, tx, domain.PredefinedSchemas[name])
		require.NoError(t, err)
		require.Len(t, got.Data, 1)
		for key, value := range want {
			require.EqualValues(t, value, got.Data[0][key], key)
		}
	}
	for _, key := range []string{"count_active", "count_unsubscribed", "count_bounced", "count_with_source"} {
		require.NotContains(t, domain.PredefinedSchemas["contacts"].Measures, key)
	}

	_, err = tx.Exec(`SET LOCAL TIME ZONE 'America/New_York';
 CREATE TEMP TABLE web_goals AS SELECT 19.99::real goal_value,'2026-03-29T21:59:59.999999Z'::timestamptz goal_at,DATE '2026-03-29' session_date FROM generate_series(1,100000);
 CREATE TEMP TABLE web_sessions(created_at timestamptz,contact_email text,session_date date);
 INSERT INTO web_sessions VALUES ('2026-03-29T21:59:59.999999Z','a_b@example.com','2026-03-29'),('2026-03-29T22:00:00Z','aXb@example.com','2026-03-29'),('2026-03-29T00:00:00Z',NULL,'2026-03-29');`)
	require.NoError(t, err)
	web := domain.WebAnalyticsSchemas(nil, "UTC")
	var goal analytics.Query
	require.NoError(t, json.Unmarshal([]byte(`{"schema":"web_goals","dimensions":["hour_of_day"],"measures":["goals","sum_goal_value"],"filters":[{"member":"goal_at","operator":"inDateRange","values":["2026-03-29","2026-03-29"]}]}`), &goal))
	result, err := goal.Query(ctx, tx, web["web_goals"])
	require.NoError(t, err)
	require.Len(t, result.Data, 1)
	require.EqualValues(t, 21, result.Data[0]["hour_of_day"])
	require.Equal(t, "1999000.00", fmt.Sprint(result.Data[0]["sum_goal_value"]))
	for _, tc := range []struct {
		op     string
		values []string
		want   int
	}{{"set", nil, 2}, {"notSet", nil, 1}, {"contains", []string{"a_b"}, 1}} {
		query := analytics.Query{Schema: "web_sessions", Measures: []string{"sessions"}, Filters: []analytics.Filter{{Member: "contact_email", Operator: tc.op, Values: tc.values}}}
		got, err := query.Query(ctx, tx, web["web_sessions"])
		require.NoError(t, err)
		require.EqualValues(t, tc.want, got.Data[0]["sessions"])
	}
	zone := "Europe/Paris"
	query := analytics.Query{Schema: "web_sessions", Timezone: &zone, Measures: []string{"sessions"}, Filters: []analytics.Filter{{Member: "created_at", Operator: "inDateRange", Values: []string{"2026-03-29", "2026-03-29"}}}}
	got, err := query.Query(ctx, tx, domain.WebAnalyticsSchemas(nil, zone)["web_sessions"])
	require.NoError(t, err)
	require.EqualValues(t, 2, got.Data[0]["sessions"])
	_, err = tx.Exec("SET LOCAL TIME ZONE 'UTC'")
	require.NoError(t, err)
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
