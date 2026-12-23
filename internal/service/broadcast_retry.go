package service

import (
	"context"
	"database/sql"
	"errors"
	"github.com/Notifuse/notifuse/internal/domain"
)

// RetryFailed reuses the rendered payload and message ID. Serializing on the
// broadcast row prevents concurrent retry requests from claiming the same batch.
func (s *BroadcastService) RetryFailed(ctx context.Context, input *domain.CancelBroadcastRequest) (int64, error) {
	ctx, _, member, err := s.authService.AuthenticateUserForWorkspace(ctx, input.WorkspaceID)
	if err != nil {
		return 0, err
	}
	if !member.HasPermission(domain.PermissionResourceBroadcasts, domain.PermissionTypeWrite) {
		return 0, domain.NewPermissionError(domain.PermissionResourceBroadcasts, domain.PermissionTypeWrite, "Broadcast write access required")
	}
	if err = input.Validate(); err != nil {
		return 0, err
	}
	var count int64
	err = s.repo.WithTransaction(ctx, input.WorkspaceID, func(tx *sql.Tx) error {
		var status string
		err := tx.QueryRowContext(ctx, "SELECT status FROM broadcasts WHERE id=$1 FOR UPDATE", input.ID).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			return &domain.ErrBroadcastNotFound{ID: input.ID}
		}
		if err != nil {
			return err
		}
		if status != "processed" {
			return domain.BroadcastConflict("Only finished broadcasts can retry delivery.")
		}
		var active bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM email_queue WHERE source_type='broadcast' AND source_id=$1 AND (status<>'failed' OR attempts<max_attempts))`, input.ID).Scan(&active); err != nil {
			return err
		}
		if active {
			return domain.BroadcastConflict("Wait for the current deliveries to finish.")
		}
		// Never requeue accepted messages or suppressed or erased recipients.
		result, err := tx.ExecContext(ctx, `UPDATE email_queue q
 SET status='pending',attempts=0,next_retry_at=NULL,updated_at=now(),last_error=NULL
 FROM message_history h,contact_lists cl,contacts c,lists l
 WHERE q.source_type='broadcast' AND q.source_id=$1 AND q.status='failed' AND q.attempts>=q.max_attempts
 AND q.updated_at>now()-interval '7 days'
 AND h.id=q.message_id AND h.broadcast_id=q.source_id AND h.contact_email=q.contact_email AND h.failed_at IS NOT NULL
 AND h.delivered_at IS NULL AND h.opened_at IS NULL AND h.clicked_at IS NULL
 AND h.bounced_at IS NULL AND h.complained_at IS NULL AND h.unsubscribed_at IS NULL
 AND c.email=q.contact_email AND cl.email=c.email AND cl.list_id=q.payload->>'list_id'
 AND l.id=cl.list_id AND l.deleted_at IS NULL AND cl.status='active' AND cl.deleted_at IS NULL`, input.ID)
		if err != nil {
			return err
		}
		count, err = result.RowsAffected()
		return err
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}
