package migrations

import (
	"context"
	"fmt"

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
	if _, err := db.ExecContext(ctx, schema.AuditSubjectDDL+";"+schema.FactorDDL+";"+schema.RoutingHostDDL); err != nil {
		return err
	}
	return BackfillRoutingHosts(ctx, db)
}
func (*SigningMigration) UpdateWorkspace(ctx context.Context, cfg *config.Config, ws *domain.Workspace, db DBExecutor) error {
	_, err := db.ExecContext(ctx, retention.Schema+schema.SigningDDL+";"+schema.FeedbackDDL+schema.BroadcastClaimsDDL+schema.BroadcastStartBackfill+schema.RestoreExitedTotals+schema.AutomationEnrollContactFunction()+schema.ConsentDDL+";"+schema.LinkReceiptsDDL)
	if err != nil {
		return err
	}
	if _, err = db.ExecContext(ctx, schema.MessageEventIndexes+schema.RemoveStaleMemberships+schema.MembershipTimeline+schema.WebhookContactListsTriggerFunction()); err != nil {
		return err
	}
	if cfg != nil && ws != nil {
		if err = RemoveLocalLinks(ctx, db, cfg.APIEndpoint, ws.Settings.ResolveEndpoint(cfg.APIEndpoint)); err != nil {
			return err
		}
	}
	if err = RefreshSegmentFilters(ctx, db); err != nil {
		return err
	}
	return (&V38Migration{}).healAutomationTriggerConditions(ctx, db)
}
func init() { Register(&SigningMigration{}) }

// Existing shared domains remain usable. A new claimant is checked on write.
func BackfillRoutingHosts(ctx context.Context, db DBExecutor) error {
	rows, err := db.QueryContext(ctx, `SELECT id,settings->>'custom_endpoint_url' FROM workspaces WHERE settings->>'custom_endpoint_url' <> '' AND routing_host IS NULL FOR UPDATE`)
	if err != nil {
		return err
	}
	defer rows.Close()
	hosts := map[string]string{}
	for rows.Next() {
		var id, endpoint string
		if err = rows.Scan(&id, &endpoint); err != nil {
			return err
		}
		host, e := domain.EndpointHost(endpoint)
		if e != nil {
			return fmt.Errorf("workspace %s: %w", id, e)
		}
		hosts[id] = host
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for id, host := range hosts {
		if _, err = db.ExecContext(ctx, "UPDATE workspaces SET routing_host=$1 WHERE id=$2", host, id); err != nil {
			return err
		}
	}
	return nil
}
