package migrations

import (
	"context"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/database/schema"
	"github.com/Notifuse/notifuse/internal/domain"
)

type AuditMigration struct{}

func (*AuditMigration) GetMajorVersion() float64  { return 41 }
func (*AuditMigration) HasWorkspaceUpdate() bool  { return false }
func (*AuditMigration) HasSystemUpdate() bool     { return true }
func (*AuditMigration) ShouldRestartServer() bool { return false }
func (*AuditMigration) UpdateSystem(ctx context.Context, _ *config.Config, db DBExecutor) error {
	for _, sql := range schema.AuditSchema {
		if _, err := db.ExecContext(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}
func (*AuditMigration) UpdateWorkspace(context.Context, *config.Config, *domain.Workspace, DBExecutor) error {
	return nil
}
func init() { Register(&AuditMigration{}) }
