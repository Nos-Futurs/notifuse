package migrations

import (
	"context"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/database/schema"
	"github.com/Notifuse/notifuse/internal/domain"
)

type MembershipMigration struct{}

func (*MembershipMigration) GetMajorVersion() float64  { return 40 }
func (*MembershipMigration) HasWorkspaceUpdate() bool  { return true }
func (*MembershipMigration) HasSystemUpdate() bool     { return false }
func (*MembershipMigration) ShouldRestartServer() bool { return false }
func (*MembershipMigration) UpdateSystem(context.Context, *config.Config, DBExecutor) error {
	return nil
}
func (*MembershipMigration) UpdateWorkspace(ctx context.Context, _ *config.Config, _ *domain.Workspace, db DBExecutor) error {
	for _, stmt := range []string{
		"SET LOCAL lock_timeout='5s'",
		"ALTER TABLE contact_lists ADD COLUMN IF NOT EXISTS confirmation_requested_at TIMESTAMPTZ",
		schema.MembershipTimeline,
		schema.WebhookContactListsTriggerFunction(),
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
func init() { Register(&MembershipMigration{}) }
