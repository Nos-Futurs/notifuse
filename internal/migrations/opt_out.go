package migrations

import (
	"context"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/database/schema"
	"github.com/Notifuse/notifuse/internal/domain"
)

type OptOutMigration struct{}

func (*OptOutMigration) GetMajorVersion() float64                                       { return 43 }
func (*OptOutMigration) HasWorkspaceUpdate() bool                                       { return true }
func (*OptOutMigration) HasSystemUpdate() bool                                          { return false }
func (*OptOutMigration) ShouldRestartServer() bool                                      { return false }
func (*OptOutMigration) UpdateSystem(context.Context, *config.Config, DBExecutor) error { return nil }
func (*OptOutMigration) UpdateWorkspace(ctx context.Context, _ *config.Config, _ *domain.Workspace, db DBExecutor) error {
	_, err := db.ExecContext(ctx, schema.OptOutDDL)
	return err
}
func init() { Register(&OptOutMigration{}) }
