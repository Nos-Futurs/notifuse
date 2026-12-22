package schema

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/lib/pq"
)

// EnsureActivityIndexes runs outside a transaction. PostgreSQL permits
// concurrent index creation on each child but not on the partitioned parent.
func EnsureActivityIndexes(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `
 SELECT child.relname, idx.indisvalid
 FROM pg_inherits inh JOIN pg_class child ON child.oid=inh.inhrelid
 LEFT JOIN pg_class obj ON obj.relnamespace=child.relnamespace
 AND obj.relname=child.relname||'_activity_idx'
 LEFT JOIN pg_index idx ON idx.indexrelid=obj.oid AND idx.indrelid=child.oid
 WHERE inh.inhparent='web_sessions'::regclass
 AND NOT COALESCE(idx.indisvalid,false)
 ORDER BY child.relname DESC`)
	if err != nil {
		return err
	}
	var statements []string
	defer rows.Close()
	for rows.Next() {
		var table string
		var valid sql.NullBool
		if err := rows.Scan(&table, &valid); err != nil {
			return err
		}
		if parent, _, ok := ParseWebAnalyticsPartitionName(table); !ok || parent != "web_sessions" {
			continue
		}
		index := pq.QuoteIdentifier(table + "_activity_idx")
		if valid.Valid {
			// A cancelled concurrent build leaves an invalid index in the catalog.
			statements = append(statements, "REINDEX INDEX CONCURRENTLY "+index)
		} else {
			statements = append(statements, fmt.Sprintf("CREATE INDEX CONCURRENTLY IF NOT EXISTS %s ON %s (updated_at DESC)", index, pq.QuoteIdentifier(table)))
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, stmt := range statements {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("index live sessions: %w", err)
		}
	}
	return nil
}
