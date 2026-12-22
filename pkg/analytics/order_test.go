package analytics

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSortPriorityAndFilters(t *testing.T) {
	var q Query
	require.NoError(t, json.Unmarshal([]byte(`{"schema":"events","dimensions":["z","a"],"measures":["total"],"order":{"z":"desc","a":"asc"},"filters":[{"member":"z","operator":"contains","values":["50%_off"]}]}`), &q))
	require.Len(t, q.Filters, 1)
	schema := SchemaDefinition{Name: "events", Dimensions: map[string]DimensionDefinition{"a": {Type: "string"}, "z": {Type: "string"}}, Measures: map[string]MeasureDefinition{"total": {Type: "count", SQL: "*"}}}
	sql, args, err := NewSQLBuilder().BuildSQL(q, schema)
	require.NoError(t, err)
	require.Contains(t, sql, "ORDER BY z DESC, a ASC")
	require.Equal(t, []any{`%50\%\_off%`}, args)
	q.Dimensions = []string{"z"}
	require.ErrorContains(t, q.Validate(map[string]SchemaDefinition{"events": schema}), "group by")
}
func TestSpringGap(t *testing.T) {
	zone := "Europe/Paris"
	q := Query{Timezone: &zone, Measures: []string{"count", "rate"}, definitions: map[string]MeasureDefinition{"rate": {Type: "number"}}, TimeDimensions: []TimeDimension{{"ts", "hour", &[2]string{"2026-03-29", "2026-03-29"}}}}
	rows, err := fillTimeSeriesGaps(nil, q)
	require.NoError(t, err)
	require.Len(t, rows, 23)
	require.Equal(t, "2026-03-29T03:00:00Z", rows[2]["ts_hour"])
	require.Nil(t, rows[2]["rate"])
	require.Equal(t, 0, rows[2]["count"])
}
