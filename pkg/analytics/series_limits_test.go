package analytics

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestGroupedSeriesPage(t *testing.T) {
	q := Query{Dimensions: []string{"region"}, Measures: []string{"count", "mean"}, definitions: map[string]MeasureDefinition{"mean": {Type: "avg"}}, TimeDimensions: []TimeDimension{{"event", "day", &[2]string{"2026-01-01", "2026-01-03"}}}}
	rows := []map[string]any{
		{"region": "eu", "event_day": "2026-01-01T00:00:00Z", "count": 3, "mean": 12},
		{"region": "us", "event_day": "2026-01-01T00:00:00Z", "count": 6, "mean": 15},
	}
	full, err := fillTimeSeriesGaps(rows, q)
	require.NoError(t, err)
	require.Len(t, full, 6)
	require.Equal(t, 3, full[0]["count"])
	require.Equal(t, 6, full[3]["count"])
	require.Nil(t, full[4]["mean"])
	require.Equal(t, "us", full[4]["region"])
	limit, offset := 2, 1
	q.Limit, q.Offset = &limit, &offset
	q.Order = map[string]string{"event": "desc"}
	page, err := fillTimeSeriesGaps(rows, q)
	require.NoError(t, err)
	require.Equal(t, []map[string]any{full[5], full[1]}, page)
}

func TestQueryBoundaries(t *testing.T) {
	schema := SchemaDefinition{Measures: map[string]MeasureDefinition{"total": {SQL: "sensitive", Filters: []MeasureFilter{{SQL: "sensitive"}}}}, Dimensions: map[string]DimensionDefinition{"stamp": {Type: "time"}, "price": {Type: "number", SQL: "sensitive"}}}
	data, err := json.Marshal(schema)
	require.NoError(t, err)
	require.NotContains(t, string(data), "sensitive")
	local := "Local"
	d := TimeDimension{"stamp", "hour", &[2]string{"2010-01-01", "2026-01-01"}}
	for _, q := range []Query{
		{TimeDimensions: []TimeDimension{d}},
		{TimeDimensions: []TimeDimension{{Dimension: "price", Granularity: "day"}}},
		{TimeDimensions: []TimeDimension{d, d}},
		{Timezone: &local},
		{Filters: []Filter{{"total", "equals", []string{"1"}}}},
		{Filters: []Filter{{"price", "contains", []string{"2"}}}},
		{Filters: []Filter{{"price", "equals", []string{"x"}}}},
	} {
		require.Error(t, DefaultValidate(q, map[string]SchemaDefinition{"": schema}))
	}
	empty := ""
	require.Equal(t, "UTC", (&Query{Timezone: &empty}).GetDefaultTimezone())
}
