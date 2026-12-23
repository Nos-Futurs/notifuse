package migrations

import (
	"context"
	"github.com/lib/pq"
)

// ReconcileCompletedTests repairs only legacy A/B sends with completed tasks,
// recorded deliveries and no outstanding work. A schedule alone proves nothing.
func ReconcileCompletedTests(ctx context.Context, system, tenant DBExecutor, workspace string) error {
	rows, err := system.QueryContext(ctx, `SELECT broadcast_id FROM tasks
 WHERE workspace_id=$1 AND type='send_broadcast' AND broadcast_id IS NOT NULL
 GROUP BY broadcast_id HAVING bool_and(status='completed')`, workspace)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil || len(ids) == 0 {
		return err
	}
	_, err = tenant.ExecContext(ctx, `WITH delivered AS (
 SELECT b.id,min(m.sent_at) AS started,max(m.sent_at) AS finished
 FROM broadcasts b JOIN message_history m ON m.broadcast_id=b.id
 WHERE b.id=ANY($1) AND b.status='scheduled' AND b.test_settings->>'enabled'='true'
 AND m.failed_at IS NULL AND NOT EXISTS (
 SELECT FROM email_queue q WHERE q.source_type='broadcast' AND q.source_id=b.id
 AND (q.status IN ('pending','paused','processing') OR (q.status='failed' AND q.attempts<q.max_attempts)))
 GROUP BY b.id)
 UPDATE broadcasts b SET status='processed',started_at=coalesce(b.started_at,d.started),
 completed_at=coalesce(b.completed_at,d.finished),updated_at=now()
 FROM delivered d WHERE b.id=d.id AND b.status='scheduled'`, pq.Array(ids))
	return err
}
