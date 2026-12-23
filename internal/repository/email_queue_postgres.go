package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// EmailQueueRepository implements domain.EmailQueueRepository
type EmailQueueRepository struct {
	events        domain.EventBus
	workspaceRepo domain.WorkspaceRepository
	db            *sql.DB // Used for testing with sqlmock
}

// NewEmailQueueRepository creates a new EmailQueueRepository using workspace repository
func NewEmailQueueRepository(workspaceRepo domain.WorkspaceRepository) domain.EmailQueueRepository {
	return &EmailQueueRepository{
		workspaceRepo: workspaceRepo,
	}
}

// NewNotifyingQueue publishes one event for each newly paused broadcast after commit.
func NewNotifyingQueue(repo domain.WorkspaceRepository, events domain.EventBus) *EmailQueueRepository {
	return &EmailQueueRepository{workspaceRepo: repo, events: events}
}

// NewEmailQueueRepositoryWithDB creates a new EmailQueueRepository with a direct DB connection (for testing)
func NewEmailQueueRepositoryWithDB(db *sql.DB) domain.EmailQueueRepository {
	return &EmailQueueRepository{
		db: db,
	}
}

// getDB returns the database connection for a workspace
func (r *EmailQueueRepository) getDB(ctx context.Context, workspaceID string) (*sql.DB, error) {
	if r.db != nil {
		return r.db, nil
	}
	return r.workspaceRepo.GetConnection(ctx, workspaceID)
}

// psql is a Squirrel StatementBuilder configured for PostgreSQL
var emailQueuePsql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// Enqueue adds emails to the queue
func (r *EmailQueueRepository) Enqueue(ctx context.Context, workspaceID string, entries []*domain.EmailQueueEntry) error {
	if len(entries) == 0 {
		return nil
	}

	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get database connection: %w", err)
	}

	// Use a transaction for batch insert
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	if err := r.EnqueueTx(ctx, tx, entries); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// EnqueueTx adds emails to the queue within an existing transaction
func (r *EmailQueueRepository) EnqueueTx(ctx context.Context, tx *sql.Tx, entries []*domain.EmailQueueEntry) error {
	if len(entries) == 0 {
		return nil
	}

	now := time.Now().UTC()

	insertBuilder := emailQueuePsql.
		Insert("email_queue").
		Columns(
			"id", "status", "priority", "source_type", "source_id",
			"integration_id", "provider_kind", "contact_email", "message_id",
			"template_id", "payload", "attempts", "max_attempts",
			"created_at", "updated_at",
		)

	for _, entry := range entries {
		// Generate ID if not set
		if entry.ID == "" {
			entry.ID = uuid.New().String()
		}

		// Set defaults
		if entry.Status == "" {
			entry.Status = domain.EmailQueueStatusPending
		}
		if entry.Priority == 0 {
			entry.Priority = domain.EmailQueuePriorityMarketing
		}
		if entry.MaxAttempts == 0 {
			entry.MaxAttempts = 3
		}

		entry.CreatedAt = now
		entry.UpdatedAt = now

		payloadJSON, err := json.Marshal(entry.Payload)
		if err != nil {
			return fmt.Errorf("failed to marshal payload: %w", err)
		}

		insertBuilder = insertBuilder.Values(
			entry.ID, entry.Status, entry.Priority, entry.SourceType, entry.SourceID,
			entry.IntegrationID, entry.ProviderKind, entry.ContactEmail, entry.MessageID,
			entry.TemplateID, payloadJSON, entry.Attempts, entry.MaxAttempts,
			entry.CreatedAt, entry.UpdatedAt,
		)
	}

	query, args, err := insertBuilder.ToSql()
	if err != nil {
		return fmt.Errorf("failed to build query: %w", err)
	}

	_, err = tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to insert queue entries: %w", err)
	}

	return nil
}

// FetchPending retrieves pending emails for processing
// Uses FOR UPDATE SKIP LOCKED for safe concurrent worker access
func (r *EmailQueueRepository) FetchPending(ctx context.Context, workspaceID string, limit int) ([]*domain.EmailQueueEntry, error) {
	return r.FetchProvider(ctx, workspaceID, "", limit)
}

func (r *EmailQueueRepository) FetchProvider(ctx context.Context, workspaceID, provider string, limit int) ([]*domain.EmailQueueEntry, error) {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get database connection: %w", err)
	}

	// Fetch pending emails ordered by priority (lower = higher priority), then by creation time
	// Include failed emails that are ready for retry
	// Include stuck processing entries (>2 minutes old) for recovery after worker crash
	query := `
		SELECT id, status, priority, source_type, source_id, integration_id, provider_kind,
		       contact_email, message_id, template_id, payload, attempts, max_attempts,
		       last_error, next_retry_at, created_at, updated_at, processed_at
		FROM email_queue
		WHERE ((status = 'pending' AND attempts < max_attempts AND (next_retry_at IS NULL OR next_retry_at <= NOW()))
		   OR (status = 'failed' AND attempts < max_attempts AND next_retry_at <= NOW())
		   OR (status = 'processing' AND updated_at < NOW() - INTERVAL '2 minutes')) AND ($2='' OR integration_id=$2)
		ORDER BY priority ASC, created_at ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED
	`

	rows, err := db.QueryContext(ctx, query, limit, provider)
	if err != nil {
		return nil, fmt.Errorf("failed to query pending emails: %w", err)
	}
	defer rows.Close()

	var entries []*domain.EmailQueueEntry
	for rows.Next() {
		entry, err := scanEmailQueueEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	return entries, nil
}

// MarkAsProcessing atomically marks an entry as processing
func (r *EmailQueueRepository) MarkAsProcessing(ctx context.Context, workspaceID string, id string) error {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get database connection: %w", err)
	}

	query := `
		UPDATE email_queue
		SET status = 'processing', updated_at = NOW(), attempts = attempts + 1
		WHERE id = $1 AND (
			status IN ('pending', 'failed') AND attempts < max_attempts
			OR (status = 'processing' AND updated_at < NOW() - INTERVAL '2 minutes')
		) AND (next_retry_at IS NULL OR next_retry_at<=NOW())
	`

	result, err := db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to mark email as processing: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("email not found or already processing: %s", id)
	}

	return nil
}

// MarkAsSent deletes the entry after successful send
// (entries are removed immediately rather than kept with a "sent" status)
func (r *EmailQueueRepository) MarkAsSent(ctx context.Context, workspaceID string, id string) error {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get database connection: %w", err)
	}

	query := `DELETE FROM email_queue WHERE id = $1`

	_, err = db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete sent email: %w", err)
	}

	return nil
}

// MarkAsFailed marks an entry as failed and schedules retry
func (r *EmailQueueRepository) MarkAsFailed(ctx context.Context, workspaceID string, id string, errorMsg string, nextRetryAt *time.Time) error {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get database connection: %w", err)
	}

	now := time.Now().UTC()
	query := `
		UPDATE email_queue
		SET status = CASE WHEN $4::timestamptz IS NOT NULL AND source_type='broadcast' AND EXISTS (SELECT FROM broadcasts WHERE id=email_queue.source_id AND status='paused') THEN 'paused' ELSE 'failed' END, updated_at = $2, last_error = $3, next_retry_at = $4, attempts=CASE WHEN $4::timestamptz IS NULL THEN max_attempts ELSE attempts END
		WHERE id = $1
	`

	_, err = db.ExecContext(ctx, query, id, now, errorMsg, nextRetryAt)
	if err != nil {
		return fmt.Errorf("failed to mark email as failed: %w", err)
	}

	return nil
}

// Delete removes a queue entry (used when max retries exhausted)
func (r *EmailQueueRepository) Delete(ctx context.Context, workspaceID string, entryID string) error {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get database connection: %w", err)
	}

	_, err = db.ExecContext(ctx, `DELETE FROM email_queue WHERE id = $1`, entryID)
	if err != nil {
		return fmt.Errorf("failed to delete queue entry: %w", err)
	}

	return nil
}

// SetNextRetry updates next_retry_at WITHOUT incrementing attempts
// Used by circuit breaker to schedule retry without burning retry attempts
func (r *EmailQueueRepository) SetNextRetry(ctx context.Context, workspaceID string, entryID string, nextRetry time.Time) error {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get database connection: %w", err)
	}

	query := `
		UPDATE email_queue
		SET next_retry_at = $1, status = 'pending', updated_at = NOW()
		WHERE id = $2 AND status IN ('pending','failed') AND attempts<max_attempts
	`

	_, err = db.ExecContext(ctx, query, nextRetry, entryID)
	if err != nil {
		return fmt.Errorf("failed to set next retry: %w", err)
	}

	return nil
}

// GetStats returns queue statistics for a workspace
func (r *EmailQueueRepository) GetStats(ctx context.Context, workspaceID string) (*domain.EmailQueueStats, error) {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get database connection: %w", err)
	}

	// Note: sent entries are deleted immediately, so we don't track them in stats
	query := `
		SELECT
			COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END), 0) as pending,
			COALESCE(SUM(CASE WHEN status = 'processing' THEN 1 ELSE 0 END), 0) as processing,
			COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0) as failed
		FROM email_queue
	`

	var stats domain.EmailQueueStats
	err = db.QueryRowContext(ctx, query).Scan(
		&stats.Pending, &stats.Processing, &stats.Failed,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get queue stats: %w", err)
	}

	return &stats, nil
}

// GetBySourceID retrieves queue entries by source type and ID
func (r *EmailQueueRepository) GetBySourceID(ctx context.Context, workspaceID string, sourceType domain.EmailQueueSourceType, sourceID string) ([]*domain.EmailQueueEntry, error) {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get database connection: %w", err)
	}

	query := `
		SELECT id, status, priority, source_type, source_id, integration_id, provider_kind,
		       contact_email, message_id, template_id, payload, attempts, max_attempts,
		       last_error, next_retry_at, created_at, updated_at, processed_at
		FROM email_queue
		WHERE source_type = $1 AND source_id = $2
		ORDER BY created_at ASC
	`

	rows, err := db.QueryContext(ctx, query, sourceType, sourceID)
	if err != nil {
		return nil, fmt.Errorf("failed to query by source: %w", err)
	}
	defer rows.Close()

	var entries []*domain.EmailQueueEntry
	for rows.Next() {
		entry, err := scanEmailQueueEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}

	return entries, rows.Err()
}

// CountBySourceAndStatus counts entries by source and status
func (r *EmailQueueRepository) CountBySourceAndStatus(ctx context.Context, workspaceID string, sourceType domain.EmailQueueSourceType, sourceID string, status domain.EmailQueueStatus) (int64, error) {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("failed to get database connection: %w", err)
	}

	query := `
		SELECT COUNT(*)
		FROM email_queue
		WHERE source_type = $1 AND source_id = $2 AND status = $3
	`

	var count int64
	err = db.QueryRowContext(ctx, query, sourceType, sourceID, status).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count by source and status: %w", err)
	}

	return count, nil
}

// emailQueueExecutor is satisfied by both *sql.DB and *sql.Tx.
type emailQueueExecutor interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
}

const pauseBySourceSQL = `
	UPDATE email_queue
	SET status = 'paused', updated_at = NOW()
	WHERE source_type = $1 AND source_id = $2
	  AND status IN ('pending', 'failed') AND attempts < max_attempts
`

const resumeBySourceSQL = `
	UPDATE email_queue
	SET status = 'pending', next_retry_at = NULL, updated_at = NOW()
	WHERE source_type = $1 AND source_id = $2
	  AND status = 'paused'
`

const deleteBySourceSQL = `
	DELETE FROM email_queue
	WHERE source_type = $1 AND source_id = $2
	  AND status IN ('pending', 'failed', 'paused')
`

func execBySource(ctx context.Context, exec emailQueueExecutor, query string, sourceType domain.EmailQueueSourceType, sourceID string) (int64, error) {
	result, err := exec.ExecContext(ctx, query, sourceType, sourceID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// PauseBySource marks pending/failed entries for a source as paused.
func (r *EmailQueueRepository) PauseBySource(ctx context.Context, workspaceID string, sourceType domain.EmailQueueSourceType, sourceID string) (int64, error) {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("failed to get database connection: %w", err)
	}
	n, err := execBySource(ctx, db, pauseBySourceSQL, sourceType, sourceID)
	if err != nil {
		return 0, fmt.Errorf("failed to pause queue entries by source: %w", err)
	}
	return n, nil
}

// PauseBySourceTx is the transactional variant of PauseBySource.
func (r *EmailQueueRepository) PauseBySourceTx(ctx context.Context, tx *sql.Tx, sourceType domain.EmailQueueSourceType, sourceID string) (int64, error) {
	n, err := execBySource(ctx, tx, pauseBySourceSQL, sourceType, sourceID)
	if err != nil {
		return 0, fmt.Errorf("failed to pause queue entries by source: %w", err)
	}
	return n, nil
}

// ResumeBySource flips paused entries back to pending and clears next_retry_at.
func (r *EmailQueueRepository) ResumeBySource(ctx context.Context, workspaceID string, sourceType domain.EmailQueueSourceType, sourceID string) (int64, error) {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("failed to get database connection: %w", err)
	}
	n, err := execBySource(ctx, db, resumeBySourceSQL, sourceType, sourceID)
	if err != nil {
		return 0, fmt.Errorf("failed to resume queue entries by source: %w", err)
	}
	return n, nil
}

// ResumeBySourceTx is the transactional variant of ResumeBySource.
func (r *EmailQueueRepository) ResumeBySourceTx(ctx context.Context, tx *sql.Tx, sourceType domain.EmailQueueSourceType, sourceID string) (int64, error) {
	n, err := execBySource(ctx, tx, resumeBySourceSQL, sourceType, sourceID)
	if err != nil {
		return 0, fmt.Errorf("failed to resume queue entries by source: %w", err)
	}
	return n, nil
}

// DeleteBySource deletes pending/failed/paused entries for a source.
func (r *EmailQueueRepository) DeleteBySource(ctx context.Context, workspaceID string, sourceType domain.EmailQueueSourceType, sourceID string) (int64, error) {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("failed to get database connection: %w", err)
	}
	n, err := execBySource(ctx, db, deleteBySourceSQL, sourceType, sourceID)
	if err != nil {
		return 0, fmt.Errorf("failed to delete queue entries by source: %w", err)
	}
	return n, nil
}

// DeleteBySourceTx is the transactional variant of DeleteBySource.
func (r *EmailQueueRepository) DeleteBySourceTx(ctx context.Context, tx *sql.Tx, sourceType domain.EmailQueueSourceType, sourceID string) (int64, error) {
	n, err := execBySource(ctx, tx, deleteBySourceSQL, sourceType, sourceID)
	if err != nil {
		return 0, fmt.Errorf("failed to delete queue entries by source: %w", err)
	}
	return n, nil
}

// scanEmailQueueEntry scans a row into an EmailQueueEntry
func scanEmailQueueEntry(rows *sql.Rows) (*domain.EmailQueueEntry, error) {
	var entry domain.EmailQueueEntry
	var payloadJSON []byte
	var lastError sql.NullString
	var nextRetryAt sql.NullTime
	var processedAt sql.NullTime

	err := rows.Scan(
		&entry.ID, &entry.Status, &entry.Priority, &entry.SourceType, &entry.SourceID,
		&entry.IntegrationID, &entry.ProviderKind, &entry.ContactEmail, &entry.MessageID,
		&entry.TemplateID, &payloadJSON, &entry.Attempts, &entry.MaxAttempts,
		&lastError, &nextRetryAt, &entry.CreatedAt, &entry.UpdatedAt, &processedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to scan email queue entry: %w", err)
	}

	if lastError.Valid {
		entry.LastError = &lastError.String
	}
	if nextRetryAt.Valid {
		entry.NextRetryAt = &nextRetryAt.Time
	}
	if processedAt.Valid {
		entry.ProcessedAt = &processedAt.Time
	}

	if err := json.Unmarshal(payloadJSON, &entry.Payload); err != nil {
		return nil, fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	return &entry, nil
}

const deleteForEmailSQL = `
	DELETE FROM email_queue
	WHERE contact_email = $1
`

// DeleteForEmail removes every queued email addressed to a contact.
//
// No status filter: see the interface doc for why 'processing' is included here
// but excluded from DeleteBySource.
func (r *EmailQueueRepository) DeleteForEmail(ctx context.Context, workspaceID string, email string) (int64, error) {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("failed to get database connection: %w", err)
	}

	result, err := db.ExecContext(ctx, deleteForEmailSQL, email)
	if err != nil {
		return 0, fmt.Errorf("failed to delete queue entries for contact: %w", err)
	}
	return result.RowsAffected()
}

// DeferLimited returns the claim to the queue without using a delivery
// attempt. A quota pause and all its queue changes commit together.
func (r *EmailQueueRepository) DeferLimited(ctx context.Context, workspaceID, id string, retry time.Time, reason string) error {
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var provider string
	if err = tx.QueryRowContext(ctx, `SELECT integration_id FROM email_queue WHERE id=$1 AND status='processing'`, id).Scan(&provider); err != nil {
		return err
	}
	var paused []string
	if reason != "" {
		rows, err := tx.QueryContext(ctx, `UPDATE broadcasts SET status='paused',pause_reason=$2,paused_at=now(),updated_at=now()
 WHERE status IN ('processing','processed','testing','winner_selected','test_completed')
 AND id IN (SELECT source_id FROM email_queue WHERE integration_id=$1 AND source_type='broadcast' AND (status IN ('pending','processing') OR (status='failed' AND attempts<max_attempts))) RETURNING id`, provider, reason)
		if err != nil {
			return err
		}
		for rows.Next() {
			var bid string
			if err = rows.Scan(&bid); err != nil {
				rows.Close()
				return err
			}
			paused = append(paused, bid)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if err = rows.Close(); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE email_queue SET status='paused',updated_at=now()
 WHERE source_type='broadcast' AND status IN ('pending','failed') AND attempts<max_attempts
 AND source_id IN (SELECT id FROM broadcasts WHERE status='paused') AND integration_id=$1`, provider); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE email_queue SET attempts=GREATEST(0,attempts-1),
 status=CASE WHEN source_type='broadcast' AND EXISTS(SELECT 1 FROM broadcasts WHERE id=email_queue.source_id AND status='paused') THEN 'paused' ELSE 'pending' END,
 updated_at=now(),next_retry_at=$2 WHERE id=$1 AND status='processing'`, id, retry)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return sql.ErrNoRows
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if r.events != nil {
		for _, bid := range paused {
			r.events.Publish(context.WithoutCancel(ctx), domain.EventPayload{Type: domain.EventBroadcastCircuitBreaker, WorkspaceID: workspaceID, EntityID: bid, Data: map[string]interface{}{"broadcast_id": bid, "reason": reason}})
		}
	}
	return nil
}

// EnqueueBroadcast serializes a prepared batch with pause, cancellation and
// winner selection. Replaying a committed batch consumes its cursor again
// without queuing a duplicate, even after the delivery worker removed it.
func (r *EmailQueueRepository) EnqueueBroadcast(ctx context.Context, workspaceID string, entries []*domain.EmailQueueEntry) error {
	if len(entries) == 0 {
		return nil
	}
	db, err := r.getDB(ctx, workspaceID)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id := entries[0].SourceID
	var status domain.BroadcastStatus
	var winner string
	var current domain.Broadcast
	err = tx.QueryRowContext(ctx, `SELECT status,coalesce(winning_template,''),test_settings FROM broadcasts WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, id, workspaceID).Scan(&status, &winner, &current.TestSettings)
	ab := current.TestSettings.Enabled
	if err == sql.ErrNoRows {
		return domain.ErrBatchChanged
	}
	if err != nil {
		return err
	}
	switch status {
	case domain.BroadcastStatusProcessing, domain.BroadcastStatusTesting, domain.BroadcastStatusWinnerSelected, domain.BroadcastStatusScheduled:
	default:
		return domain.ErrBatchChanged
	}
	emails := make([]string, len(entries))
	for i, e := range entries {
		if e.SourceID != id || e.SourceType != domain.EmailQueueSourceBroadcast || e.ContactEmail == "" {
			return fmt.Errorf("invalid campaign batch")
		}
		if current.SenderChoice(e.TemplateID) != e.Payload.EmailOptions.SenderID {
			return domain.ErrBatchChanged
		}
		if winner != "" && winner != e.TemplateID {
			return domain.ErrBatchChanged
		}
		emails[i] = e.ContactEmail
	}
	// Keep only keyed digests until completion. The ordinal joins new claims
	// to their original entries without reordering recipients.
	rows, err := tx.QueryContext(ctx, `WITH batch AS MATERIALIZED (
 SELECT min(ord) AS pos,opt_out_key($1::text||':'||email) AS recipient
 FROM unnest($2::text[]) WITH ORDINALITY AS t(email,ord) GROUP BY 2
 ), claimed AS (
 INSERT INTO broadcast_claims(broadcast_id,recipient) SELECT $1,recipient FROM batch
 ON CONFLICT DO NOTHING RETURNING recipient
 ) SELECT pos FROM batch JOIN claimed USING(recipient) ORDER BY pos`, id, pq.Array(emails))
	if err != nil {
		return err
	}
	defer rows.Close()
	pending := make([]*domain.EmailQueueEntry, 0, len(entries))
	for rows.Next() {
		var pos int
		if err = rows.Scan(&pos); err != nil {
			return err
		}
		pending = append(pending, entries[pos-1])
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = r.EnqueueTx(ctx, tx, pending); err != nil {
		return err
	}
	if ab && len(pending) > 0 {
		_, err = tx.ExecContext(ctx, `UPDATE broadcasts SET
 test_phase_recipient_count=coalesce(test_phase_recipient_count,0)+CASE WHEN $2 THEN 0 ELSE $3::integer END,
 winner_phase_recipient_count=coalesce(winner_phase_recipient_count,0)+CASE WHEN $2 THEN $3::integer ELSE 0 END WHERE id=$1`, id, winner != "", len(pending))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
