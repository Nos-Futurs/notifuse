package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"time"
)

// One recipient per ten is sampled, alternating between A and B.
func demoVariation(index int, start time.Time) (string, time.Time) {
	choices := demoBroadcastCampaigns[3].Templates
	if index%10 == 0 {
		return choices[(index/10)%len(choices)], start
	}
	return choices[len(choices)-1], start.Add(time.Hour)
}
func demoReceipts(d messageEngagementData, provider string) []*domain.InboundWebhookEvent {
	m := d.message
	recipient := m.ContactEmail
	dest := []string{recipient}
	var receipts []*domain.InboundWebhookEvent
	add := func(kind domain.EmailEventType, name string, at time.Time, detail map[string]any) {
		detail["timestamp"] = at.UTC()
		payload := map[string]any{"notificationType": name, "mail": map[string]any{"messageId": m.ID, "timestamp": m.SentAt.UTC(), "destination": dest, "source": "news@example.org"}}
		key := map[string]string{"Delivery": "delivery", "Bounce": "bounce", "Complaint": "complaint"}[name]
		payload[key] = detail
		raw, _ := json.Marshal(payload)
		event := &domain.InboundWebhookEvent{ID: uuid.NewString(), Type: kind, Source: domain.WebhookSourceSES, IntegrationID: provider, RecipientEmail: recipient, MessageID: &m.ID, Timestamp: at, CreatedAt: at, RawPayload: string(raw)}
		if kind == domain.EmailEventBounce {
			event.BounceType = "Permanent"
			event.BounceCategory = "General"
		}
		if kind == domain.EmailEventComplaint {
			event.ComplaintFeedbackType = "abuse"
		}
		receipts = append(receipts, event)
	}
	at := d.engagement.deliveredTime
	if d.engagement.shouldDeliver {
		add(domain.EmailEventDelivered, "Delivery", at, map[string]any{"recipients": dest, "smtpResponse": "250 OK", "processingTimeMillis": at.Sub(m.SentAt).Milliseconds()})
	}
	switch d.engagement.feedback {
	case domain.EmailEventBounce:
		add(domain.EmailEventBounce, "Bounce", at, map[string]any{"bounceType": "Permanent", "bounceSubType": "General", "bouncedRecipients": []any{map[string]string{"emailAddress": recipient, "status": "5.1.1", "action": "failed"}}})
	case domain.EmailEventComplaint:
		add(domain.EmailEventComplaint, "Complaint", at.Add(time.Minute*5), map[string]any{"complaintFeedbackType": "abuse", "complainedRecipients": []any{map[string]string{"emailAddress": recipient}}})
	}
	return receipts
}

// FinishDemoSends aligns synthetic timeline entries and phase totals with seeded deliveries.
func FinishDemoSends(ctx context.Context, db *sql.DB, ids []string) error {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, q := range []string{
		`UPDATE contact_timeline t SET created_at=coalesce(CASE t.kind WHEN 'email.sent' THEN m.sent_at WHEN 'email.opened' THEN m.opened_at WHEN 'email.clicked' THEN m.clicked_at WHEN 'email.complained' THEN m.complained_at WHEN 'email.bounced' THEN m.bounced_at ELSE m.delivered_at END,m.sent_at)
 FROM message_history m WHERE t.entity_type='message_history' AND t.entity_id=m.id AND m.id=ANY($1)`,
		`WITH sums AS (SELECT m.broadcast_id,count(*) AS total,count(*) FILTER(WHERE m.sent_at<b.winner_sent_at) AS sample
 FROM message_history m JOIN broadcasts b ON m.broadcast_id=b.id WHERE m.id=ANY($1) GROUP BY m.broadcast_id)
 UPDATE broadcasts b SET enqueued_count=s.total,test_phase_recipient_count=s.sample,winner_phase_recipient_count=CASE WHEN b.winner_sent_at IS NULL THEN 0 ELSE s.total-s.sample END FROM sums s WHERE b.id=s.broadcast_id`,
	} {
		if _, e = tx.ExecContext(ctx, q, pq.Array(ids)); e != nil {
			return e
		}
	}
	return tx.Commit()
}
