package migrations

import (
	"context"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/database/schema"
	"github.com/Notifuse/notifuse/internal/domain"
)

type ConsentMigration struct{}

func (*ConsentMigration) GetMajorVersion() float64                                       { return 44 }
func (*ConsentMigration) HasWorkspaceUpdate() bool                                       { return true }
func (*ConsentMigration) HasSystemUpdate() bool                                          { return false }
func (*ConsentMigration) ShouldRestartServer() bool                                      { return false }
func (*ConsentMigration) UpdateSystem(context.Context, *config.Config, DBExecutor) error { return nil }
func (*ConsentMigration) UpdateWorkspace(ctx context.Context, _ *config.Config, _ *domain.Workspace, db DBExecutor) error {
	_, err := db.ExecContext(ctx, schema.ConsentDDL+"\n"+schema.WebhookContactsTriggerFunction())
	return err
}
func init() { Register(&ConsentMigration{}) }
