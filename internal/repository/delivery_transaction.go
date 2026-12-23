package repository

import (
	"context"
	"database/sql"
	"strings"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/lib/pq"
)

type deliveryTxKey struct{}
type deliveryTx struct {
	workspace string
	tx        *sql.Tx
}
type deliveryDB interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func deliveryConnection(ctx context.Context, repo domain.WorkspaceRepository, ws string) (deliveryDB, error) {
	if d, ok := ctx.Value(deliveryTxKey{}).(deliveryTx); ok && d.workspace == ws {
		return d.tx, nil
	}
	return repo.GetConnection(ctx, ws)
}

// ApplyDeliveries serializes callbacks for each recipient, including competing
// soft bounces for different messages. Read prior receipts after taking locks
// so concurrent retries and receipts predating this release are both visible.
func (r *inboundWebhookEventRepository) ApplyDeliveries(ctx context.Context, ws string, events []*domain.InboundWebhookEvent, apply func(context.Context, []*domain.InboundWebhookEvent) error) error {
	db, err := r.workspaceRepo.GetConnection(ctx, ws)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	emails := make([]string, 0, len(events))
	ids := make([]string, 0, len(events))
	for _, e := range events {
		emails = append(emails, e.RecipientEmail)
		ids = append(ids, *e.MessageID)
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(email, 4591)) FROM (SELECT DISTINCT unnest($1::text[]) email ORDER BY 1) recipients`, pq.Array(emails)); err != nil {
		return err
	}
	type receipt struct{ Integration, Source, Message, Email, Kind, Bounce, Category string }
	seen := make(map[receipt]bool)
	rows, err := tx.QueryContext(ctx, `SELECT integration_id,source,message_id,recipient_email,type,COALESCE(bounce_type,''),COALESCE(bounce_category,'') FROM inbound_webhook_events WHERE message_id=ANY($1)`, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k receipt
		if err := rows.Scan(&k.Integration, &k.Source, &k.Message, &k.Email, &k.Kind, &k.Bounce, &k.Category); err != nil {
			return err
		}
		k.Email = strings.ToLower(k.Email)
		seen[k] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	fresh := make([]*domain.InboundWebhookEvent, 0, len(events))
	for _, e := range events {
		k := receipt{e.IntegrationID, string(e.Source), *e.MessageID, strings.ToLower(e.RecipientEmail), string(e.Type), e.BounceType, e.BounceCategory}
		if !seen[k] {
			fresh = append(fresh, e)
			seen[k] = true
		}
	}
	if len(fresh) > 0 {
		if err := apply(context.WithValue(ctx, deliveryTxKey{}, deliveryTx{ws, tx}), fresh); err != nil {
			return err
		}
	}
	return tx.Commit()
}
