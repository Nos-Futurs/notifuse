package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/Notifuse/notifuse/internal/domain"
)

func readContact(row interface{ Scan(...interface{}) error }, extra ...interface{}) (*domain.Contact, error) {
	var opens, clicks, source sql.NullString
	var changed sql.NullTime
	c, err := domain.ScanContact(trailingColumnScanner{scanner: row, extra: append([]interface{}{&opens, &clicks, &changed, &source}, extra...)})
	if err != nil {
		return nil, err
	}
	if opens.Valid {
		c.TrackingOpensConsent = &domain.NullableString{String: opens.String}
	}
	if clicks.Valid {
		c.TrackingClicksConsent = &domain.NullableString{String: clicks.String}
	}
	if changed.Valid {
		c.TrackingConsentUpdatedAt = &changed.Time
	}
	c.TrackingConsentSource = source.String
	return c, nil
}

// One update per batch in the same transaction. An absent key keeps the
// existing choice and an explicit null clears it.
func writeChoices(ctx context.Context, tx *sql.Tx, contacts []*domain.Contact, origin string) error {
	var changes []map[string]any
	for _, c := range contacts {
		if c.TrackingOpensConsent == nil && c.TrackingClicksConsent == nil {
			continue
		}
		if err := c.ValidateConsent(); err != nil {
			return err
		}
		source := c.TrackingConsentSource
		if source == "" {
			source = origin
		}
		change := map[string]any{"email": c.Email, "source": source}
		if c.TrackingOpensConsent != nil {
			change["opens"] = c.TrackingOpensConsent
		}
		if c.TrackingClicksConsent != nil {
			change["clicks"] = c.TrackingClicksConsent
		}
		changes = append(changes, change)
	}
	if len(changes) == 0 {
		return nil
	}
	body, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
 WITH patch AS (SELECT value AS p FROM jsonb_array_elements($1::jsonb))
 UPDATE contacts c SET
 tracking_opens_consent=CASE WHEN p?'opens' THEN NULLIF(p->>'opens','') ELSE c.tracking_opens_consent END,
 tracking_clicks_consent=CASE WHEN p?'clicks' THEN NULLIF(p->>'clicks','') ELSE c.tracking_clicks_consent END,
 tracking_consent_updated_at=now(),tracking_consent_source=p->>'source'
 FROM patch WHERE c.email=p->>'email' AND (
 (p?'opens' AND c.tracking_opens_consent IS DISTINCT FROM NULLIF(p->>'opens','')) OR
 (p?'clicks' AND c.tracking_clicks_consent IS DISTINCT FROM NULLIF(p->>'clicks','')))`, string(body))
	return err
}
