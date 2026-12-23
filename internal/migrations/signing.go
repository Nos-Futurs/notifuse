package migrations

import (
	"context"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/database/schema"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/retention"
)

type SigningMigration struct{}

func (*SigningMigration) GetMajorVersion() float64  { return 45 }
func (*SigningMigration) HasWorkspaceUpdate() bool  { return true }
func (*SigningMigration) HasSystemUpdate() bool     { return true }
func (*SigningMigration) ShouldRestartServer() bool { return false }
func (*SigningMigration) UpdateSystem(ctx context.Context, _ *config.Config, db DBExecutor) error {
	_, err := db.ExecContext(ctx, schema.FactorDDL)
	return err
}
func (*SigningMigration) UpdateWorkspace(ctx context.Context, _ *config.Config, _ *domain.Workspace, db DBExecutor) error {
	_, err := db.ExecContext(ctx, retention.Schema+schema.SigningDDL+";"+schema.FeedbackDDL+schema.BroadcastClaimsDDL+schema.BroadcastStartBackfill+schema.RestoreExitedTotals+schema.AutomationEnrollContactFunction()+schema.LinkReceiptsDDL)
	if err != nil {
		return err
	}
	if err = RefreshSegmentFilters(ctx, db); err != nil {
		return err
	}
	return (&V38Migration{}).healAutomationTriggerConditions(ctx, db)
}
func init() { Register(&SigningMigration{}) }
