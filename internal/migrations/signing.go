package migrations

import (
	"context"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/database/schema"
	"github.com/Notifuse/notifuse/internal/domain"
)

type SigningMigration struct{}

func (*SigningMigration) GetMajorVersion() float64                                       { return 45 }
func (*SigningMigration) HasWorkspaceUpdate() bool                                       { return true }
func (*SigningMigration) HasSystemUpdate() bool                                          { return false }
func (*SigningMigration) ShouldRestartServer() bool                                      { return false }
func (*SigningMigration) UpdateSystem(context.Context, *config.Config, DBExecutor) error { return nil }
func (*SigningMigration) UpdateWorkspace(ctx context.Context, _ *config.Config, _ *domain.Workspace, db DBExecutor) error {
	_, err := db.ExecContext(ctx, schema.SigningDDL)
	return err
}
func init() { Register(&SigningMigration{}) }
