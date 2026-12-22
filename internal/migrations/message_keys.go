package migrations

import (
	"context"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/domain"
)

type MessageKeys struct{}

func (*MessageKeys) GetMajorVersion() float64                                       { return 42 }
func (*MessageKeys) HasWorkspaceUpdate() bool                                       { return true }
func (*MessageKeys) HasSystemUpdate() bool                                          { return false }
func (*MessageKeys) ShouldRestartServer() bool                                      { return false }
func (*MessageKeys) UpdateSystem(context.Context, *config.Config, DBExecutor) error { return nil }

func (*MessageKeys) UpdateWorkspace(ctx context.Context, _ *config.Config, _ *domain.Workspace, db DBExecutor) error {
	// A single statement batch also runs atomically if the caller uses a DB
	// rather than the migration runner's transaction. Keep every history row.
	_, err := db.ExecContext(ctx, `
 SET LOCAL lock_timeout='5s';
 LOCK TABLE message_history IN SHARE ROW EXCLUSIVE MODE;
 WITH ranked AS (
 SELECT id, row_number() OVER (PARTITION BY external_id ORDER BY created_at,id) AS position
 FROM message_history WHERE external_id IS NOT NULL AND external_id <> ''
 )
 UPDATE message_history SET external_id=NULL WHERE external_id='' OR id IN (SELECT id FROM ranked WHERE position>1);
 CREATE UNIQUE INDEX IF NOT EXISTS message_external_once ON message_history(external_id)
 WHERE external_id IS NOT NULL AND external_id <> '';`)
	return err
}
func init() { Register(&MessageKeys{}) }
