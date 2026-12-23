package migrations

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/service"
)

// RefreshSegmentFilters updates persisted expressions before the queue resumes.
// A changed expression gets one reconciliation using the normal rebuild worker.
func RefreshSegmentFilters(ctx context.Context, db DBExecutor) error {
	rows, err := db.QueryContext(ctx, "SELECT id,tree FROM segments WHERE status IN ('active','building') FOR UPDATE")
	if err != nil {
		return err
	}
	defer rows.Close()
	type update struct {
		id, query string
		args      []byte
	}
	var work []update
	qb := service.NewQueryBuilder()
	for rows.Next() {
		var id string
		var raw []byte
		if err = rows.Scan(&id, &raw); err != nil {
			return err
		}
		var tree domain.TreeNode
		if err = json.Unmarshal(raw, &tree); err != nil {
			return fmt.Errorf("decode segment %s: %w", id, err)
		}
		query, args, compileErr := qb.BuildMembershipSQL(&tree)
		if compileErr != nil {
			return fmt.Errorf("compile segment %s: %w", id, compileErr)
		}
		encoded, encodeErr := json.Marshal(args)
		if encodeErr != nil {
			return encodeErr
		}
		work = append(work, update{id, query, encoded})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for _, u := range work {
		_, err = db.ExecContext(ctx, `UPDATE segments SET generated_sql=$2,generated_args=$3::jsonb,
 recompute_after=now(),version=version+1,status='active'
 WHERE id=$1 AND (generated_sql IS DISTINCT FROM $2 OR generated_args IS DISTINCT FROM $3::jsonb)`, u.id, u.query, string(u.args))
		if err != nil {
			return fmt.Errorf("refresh segment %s: %w", u.id, err)
		}
	}
	return nil
}
