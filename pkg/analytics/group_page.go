package analytics

import (
	"fmt"
	"github.com/lib/pq"
	"slices"
	"strings"
)

// When dimension groups are contiguous, skip whole groups in PostgreSQL.
// The in-memory filler only needs to discard the leading partial group.
// Time- or measure-first ordering needs all groups to compare filled cells.
func (q *Query) groupWindow() (func(string) string, int) {
	if len(q.Dimensions) == 0 || q.Limit == nil && q.GetOffset() == 0 || len(q.TimeDimensions) != 1 {
		return nil, 0
	}
	d := q.TimeDimensions[0]
	if d.DateRange == nil {
		return nil, 0
	}
	start, end, err := seriesBounds(d, q.GetDefaultTimezone())
	if err != nil || d.Granularity == "hour" && start.Equal(end) {
		return nil, 0
	}
	order := make([]string, 0, len(q.Dimensions))
	for _, field := range q.sortKeys() {
		if !slices.Contains(q.Dimensions, field) {
			return nil, 0
		}
		order = append(order, field)
	}
	for _, field := range q.Dimensions {
		if !slices.Contains(order, field) {
			order = append(order, field)
		}
	}
	for i, field := range order {
		direction := " ASC"
		if strings.EqualFold(q.Order[field], "desc") {
			direction = " DESC"
		}
		order[i] = pq.QuoteIdentifier(field) + direction
	}
	n := len(queryBuckets(start, end, d.Granularity, q.GetDefaultTimezone()))
	if n == 0 || n > maxRows {
		return nil, 0
	}
	skip, local := q.GetOffset()/n, q.GetOffset()%n
	bound := ""
	if q.Limit != nil {
		groups := (local + *q.Limit + n - 1) / n
		bound = fmt.Sprintf(" AND page_group <= %d", uint64(skip)+uint64(groups))
	}
	fields := append(slices.Clone(q.Measures), q.Dimensions...)
	fields = append(fields, d.Dimension+"_"+d.Granularity)
	for i, v := range fields {
		fields[i] = pq.QuoteIdentifier(v)
	}
	return func(base string) string {
		return fmt.Sprintf("SELECT %s FROM (SELECT cells.*, dense_rank() OVER (ORDER BY %s) AS page_group FROM (%s) AS cells) AS ranked WHERE page_group > %d%s LIMIT %d", strings.Join(fields, ", "), strings.Join(order, ", "), base, skip, bound, maxRows+1)
	}, local
}
