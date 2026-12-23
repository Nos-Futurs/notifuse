package retention

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

var Schema = `
CREATE TABLE IF NOT EXISTS data_retention_runs(id uuid PRIMARY KEY,started_at timestamptz NOT NULL, finished_at timestamptz,status varchar(20) NOT NULL,policy jsonb NOT NULL,results jsonb NOT NULL,error text);
CREATE INDEX IF NOT EXISTS retention_runs_time ON data_retention_runs(started_at DESC);
CREATE TABLE IF NOT EXISTS retained_activity(email text PRIMARY KEY, engaged_at timestamptz NOT NULL);
CREATE OR REPLACE FUNCTION clear_activity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN DELETE FROM retained_activity WHERE email=OLD.email; RETURN OLD; END $$;
CREATE OR REPLACE TRIGGER clear_activity AFTER DELETE ON contacts FOR EACH ROW EXECUTE FUNCTION clear_activity();` + segmentDDL

type Result struct {
	Days  int   `json:"days"`
	Count int64 `json:"affected"`
	Kept  int64 `json:"opt_outs_kept,omitempty"`
	More  bool  `json:"remaining,omitempty"`
}
type Run struct {
	ID      string            `json:"id"`
	Start   time.Time         `json:"started_at"`
	End     *time.Time        `json:"finished_at"`
	Status  string            `json:"status"`
	Policy  Days              `json:"policy"`
	Results map[string]Result `json:"results"`
}

func History(ctx context.Context, db *sql.DB, n int) ([]Run, error) {
	out := []Run{}
	rows, err := db.QueryContext(ctx, "SELECT to_jsonb(r) FROM data_retention_runs r ORDER BY started_at DESC LIMIT $1", n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v Run
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type source struct{ key, table, condition string }

var targets = []source{
	{"message_history", "message_history", `created_at<$1 AND NOT EXISTS(SELECT FROM email_queue q WHERE q.message_id=t.id) AND NOT EXISTS(SELECT FROM broadcasts b WHERE b.id=t.broadcast_id AND b.status NOT IN ('processed','failed','cancelled'))`},
	{"custom_events", "custom_events", "greatest(created_at,occurred_at)<$1"},
	{"contact_timeline", "contact_timeline", "created_at<$1"},
	{"automation_history", "contact_automations", `status IN ('exited','completed','failed') AND greatest(entered_at,scheduled_at,last_retry_at)<$1 AND NOT EXISTS(SELECT FROM automation_node_executions n WHERE n.contact_automation_id=t.id AND greatest(n.entered_at,n.completed_at)>=$1)`},
	{"web_analytics", "web_goals", "goal_at<$1"},
	{"web_analytics", "web_pages", "exited_at<$1"},
	{"web_analytics", "web_sessions", "updated_at<$1"},
	{"inbound_webhook_events", "inbound_webhook_events", "created_at<$1"},
	{"webhook_deliveries", "webhook_deliveries", "status IN ('delivered','failed') AND created_at<$1"},
	{"failed_emails", "email_queue", "status='failed' AND attempts>=max_attempts AND updated_at<$1"},
}

const inactive = ` FROM contacts c WHERE greatest(c.created_at,c.updated_at,
 (SELECT engaged_at FROM retained_activity WHERE email=c.email),
 (SELECT max(greatest(opened_at,clicked_at)) FROM message_history WHERE contact_email=c.email),
 (SELECT max(occurred_at) FROM custom_events WHERE lower(email)=c.email AND deleted_at IS NULL AND event_name=ANY($4)),
 (SELECT max(updated_at) FROM contact_lists WHERE email=c.email AND status='active'),
 (SELECT max(updated_at) FROM web_sessions WHERE contact_email=c.email)
 )<$1 AND NOT EXISTS(SELECT FROM contact_lists WHERE email=c.email AND list_id=ANY($2) AND status='active' AND deleted_at IS NULL)
 AND NOT EXISTS(SELECT FROM contact_segments WHERE email=c.email AND segment_id=ANY($3))
 AND NOT EXISTS(SELECT FROM email_queue WHERE contact_email=c.email AND (status<>'failed' OR attempts<max_attempts))
 AND NOT EXISTS(SELECT FROM contact_automations WHERE contact_email=c.email AND status='active')`

func contacts(ctx context.Context, tx *sql.Tx, p Policy, cut time.Time, preview bool) (Result, error) {
	args := []any{cut, pq.Array(p.Lists), pq.Array(p.Segments), pq.Array(p.Events)}
	r := Result{Days: p.Days["inactive_contacts"]}
	if preview {
		err := tx.QueryRowContext(ctx, "SELECT count(*)"+inactive, args...).Scan(&r.Count)
		return r, err
	}
	_, err := tx.ExecContext(ctx, "CREATE TEMP TABLE expired_people ON COMMIT DROP AS SELECT c.email"+inactive+" ORDER BY c.email LIMIT 500 FOR UPDATE OF c SKIP LOCKED", args...)
	if err != nil {
		return r, err
	}
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM expired_people").Scan(&r.Count); err != nil || r.Count == 0 {
		return r, err
	}
	r.More = r.Count == 500
	kept, err := tx.ExecContext(ctx, `INSERT INTO contact_opt_outs(address_key,list_id,status,expires_at)
SELECT opt_out_key(email),list_id,status,now()+interval '3 years' FROM contact_lists JOIN expired_people USING(email)
WHERE status IN ('unsubscribed','complained','bounced')
ON CONFLICT(address_key,list_id) DO UPDATE SET status=excluded.status,expires_at=excluded.expires_at`)
	if err != nil {
		return r, err
	}
	r.Kept, _ = kept.RowsAffected()
	_, err = tx.ExecContext(ctx, `
DELETE FROM email_queue USING expired_people e WHERE contact_email=e.email;
DELETE FROM contact_automations USING expired_people e WHERE contact_email=e.email;
DELETE FROM automation_trigger_log USING expired_people e WHERE contact_email=e.email;
DELETE FROM contact_lists l USING expired_people e WHERE l.email=e.email;
DELETE FROM contact_segments s USING expired_people e WHERE s.email=e.email;
DELETE FROM custom_events c USING expired_people e WHERE lower(c.email)=e.email;
DELETE FROM inbound_webhook_events USING expired_people e WHERE lower(recipient_email)=e.email;
DELETE FROM webhook_deliveries USING expired_people e WHERE e.email IN (lower(payload->>'email'),lower(payload#>>'{contact,email}'),lower(payload#>>'{custom_event,email}'));
UPDATE web_sessions SET contact_email=NULL WHERE contact_email IN (SELECT email FROM expired_people);
UPDATE web_pages SET contact_email=NULL WHERE contact_email IN (SELECT email FROM expired_people);
UPDATE web_goals SET contact_email=NULL WHERE contact_email IN (SELECT email FROM expired_people);
INSERT INTO expiring_files SELECT a->>'checksum' FROM message_history m CROSS JOIN LATERAL
jsonb_array_elements(CASE WHEN jsonb_typeof(m.attachments)='array' THEN m.attachments ELSE '[]' END) a
WHERE m.contact_email IN (SELECT email FROM expired_people) AND a->>'checksum' IS NOT NULL ON CONFLICT DO NOTHING;
UPDATE message_history SET contact_email='DELETED_EMAIL',clicked_links=NULL,message_data='{}',channel_options=NULL,attachments=NULL,status_info=NULL WHERE contact_email IN (SELECT email FROM expired_people);
DELETE FROM contact_timeline t USING expired_people e WHERE t.email=e.email;
DELETE FROM contact_segment_queue q USING expired_people e WHERE q.email=e.email;
DELETE FROM contacts c USING expired_people e WHERE c.email=e.email;`)
	return r, err
}
func apply(ctx context.Context, tx *sql.Tx, p Policy, preview bool) (map[string]Result, error) {
	out := map[string]Result{}
	now := time.Now().UTC()
	for k, d := range p.Days {
		out[k] = Result{Days: d}
	}
	files := !preview && (p.Days["inactive_contacts"] > 0 || p.Days["message_history"] > 0)
	if files {
		if _, err := tx.ExecContext(ctx, "CREATE TEMP TABLE expiring_files(checksum text PRIMARY KEY) ON COMMIT DROP"); err != nil {
			return nil, err
		}
	}
	if n := p.Days["inactive_contacts"]; n > 0 {
		r, err := contacts(ctx, tx, p, now.AddDate(0, 0, -n), preview)
		if err != nil {
			return nil, err
		}
		out["inactive_contacts"] = r
	}
	for _, s := range targets {
		n := p.Days[s.key]
		if n == 0 {
			continue
		}
		cut := now.AddDate(0, 0, -n)
		from := " FROM " + s.table + " t WHERE " + s.condition
		var count int64
		if preview {
			if err := tx.QueryRowContext(ctx, "SELECT count(*)"+from, cut).Scan(&count); err != nil {
				return nil, err
			}
		} else {
			query := "WITH picked AS (SELECT t.tableoid,t.ctid" + from + " LIMIT 5000 FOR UPDATE OF t SKIP LOCKED), gone AS (DELETE FROM " + s.table + " t USING picked p WHERE t.tableoid=p.tableoid AND t.ctid=p.ctid RETURNING t.*)"
			args := []any{cut}
			var engagement string
			switch s.table {
			case "message_history":
				query += `, files AS (INSERT INTO expiring_files SELECT a->>'checksum' FROM gone g CROSS JOIN LATERAL
jsonb_array_elements(CASE WHEN jsonb_typeof(g.attachments)='array' THEN g.attachments ELSE '[]' END) a
WHERE a->>'checksum' IS NOT NULL ON CONFLICT DO NOTHING)`
				engagement = "contact_email,greatest(opened_at,clicked_at)"
			case "web_sessions":
				engagement = "contact_email,updated_at"
			case "custom_events":
				engagement = "lower(email),CASE WHEN event_name=ANY($2) AND deleted_at IS NULL THEN occurred_at END"
				args = append(args, pq.Array(p.Events))
			}
			if engagement != "" {
				query += `, activity(email,at) AS (SELECT ` + engagement + ` FROM gone), saved AS (
INSERT INTO retained_activity(email,engaged_at) SELECT a.email,max(a.at) FROM activity a JOIN contacts USING(email) WHERE a.at IS NOT NULL GROUP BY a.email
ON CONFLICT(email) DO UPDATE SET engaged_at=greatest(retained_activity.engaged_at,excluded.engaged_at))`
			}
			if err := tx.QueryRowContext(ctx, query+" SELECT count(*) FROM gone", args...).Scan(&count); err != nil {
				return nil, fmt.Errorf("%s: %w", s.table, err)
			}
		}
		r := out[s.key]
		r.Count += count
		r.More = r.More || (!preview && count == 5000)
		out[s.key] = r
	}
	if files {
		_, err := tx.ExecContext(ctx, `DELETE FROM message_attachments f USING expiring_files x WHERE f.checksum=x.checksum AND NOT EXISTS(
SELECT FROM message_history m WHERE m.attachments @> jsonb_build_array(jsonb_build_object('checksum',x.checksum)))`)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
func (m Manager) Preview(ctx context.Context, id string, p Policy) (map[string]Result, bool, error) {
	if err := p.Validate(false); err != nil {
		return nil, false, err
	}
	v, err := m.Get(ctx, id)
	if err != nil {
		return nil, false, err
	}
	delay := increases(v.Policy, p, v.Defaults)
	p.Days = merge(v.Defaults, p.Days)
	db, err := m.Workspaces.GetConnection(ctx, id)
	if err != nil {
		return nil, false, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	r, err := apply(ctx, tx, p, true)
	return r, delay, err
}
func (m Manager) Process(ctx context.Context, id string) error {
	if id == "" {
		return ErrInvalid
	}
	lock, err := m.lock(ctx, id)
	if err != nil {
		return err
	}
	defer lock.Rollback()
	for _, key := range []string{"", id} {
		s, e := read(ctx, lock, key)
		if e != nil {
			return e
		}
		if s.Pending != nil && !s.Pending.At.After(time.Now()) {
			s.Policy = s.Pending.Policy
			s.Pending = nil
			if e = write(ctx, lock, key, s); e != nil {
				return e
			}
		}
	}
	v, err := view(ctx, lock, id)
	if err != nil {
		return err
	}
	p := v.Policy
	p.Days = v.Current
	if err = p.Validate(false); err != nil {
		return err
	}
	db, err := m.Workspaces.GetConnection(ctx, id)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = mirror(ctx, tx, v); err != nil {
		return err
	}
	var due bool
	if err = tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT FROM data_retention_runs WHERE started_at>now()-interval '24 hours' AND status='completed')`).Scan(&due); err != nil {
		return err
	}
	if !due {
		if err = tx.Commit(); err != nil {
			return err
		}
		return lock.Commit()
	}
	start := time.Now()
	r, err := apply(ctx, tx, p, false)
	if err != nil {
		return err
	}
	status := "completed"
	for _, v := range r {
		if v.More {
			status = "partial"
		}
	}
	body, _ := json.Marshal(r)
	days, _ := json.Marshal(v.Current)
	_, err = tx.ExecContext(ctx, "INSERT INTO data_retention_runs(id,started_at,finished_at,status,policy,results) VALUES($1,$2,clock_timestamp(),$3,$4,$5)", uuid.NewString(), start, status, days, body)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return lock.Commit()
}

// Start checks hourly so large backlogs can drain without holding locks all day.
func (m Manager) Start(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		rows, err := m.DB.QueryContext(ctx, "SELECT id FROM workspaces ORDER BY id")
		if err != nil {
			report(err)
			continue
		}
		var ids []string
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				break
			}
			ids = append(ids, id)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			report(err)
			continue
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			job, cancel := context.WithTimeout(ctx, 2*time.Minute)
			err = m.Process(job, id)
			cancel()
			if err != nil {
				report(fmt.Errorf("workspace %s: %w", id, err))
			}
		}
	}
}

// Segment decisions are read-only. Only the system policy authorizes a deletion.
var segmentDDL = `
CREATE TABLE IF NOT EXISTS retention_windows (
 phase text PRIMARY KEY, days integer NOT NULL, since timestamptz NOT NULL,
 lists text[], segments text[], events text[]
);
CREATE OR REPLACE FUNCTION retention_due(address text, horizon integer)
RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS (SELECT FROM retention_windows rw WHERE rw.days>0
 AND rw.since<=now()+make_interval(days=>horizon)
 AND EXISTS (SELECT 1` + strings.NewReplacer("$1", "now()+make_interval(days=>horizon-rw.days)", "$2", "rw.lists", "$3", "rw.segments", "$4", "rw.events").Replace(inactive) + ` AND c.email=address))
$$;`

func mirror(ctx context.Context, tx *sql.Tx, v View) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM retention_windows"); err != nil {
		return err
	}
	insert := func(phase string, d Days, when time.Time, p Policy) error {
		if d["inactive_contacts"] == 0 {
			return nil
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO retention_windows VALUES($1,$2,$3,$4,$5,$6)`, phase, d["inactive_contacts"], when, pq.Array(p.Lists), pq.Array(p.Segments), pq.Array(p.Events))
		return err
	}
	if err := insert("current", v.Current, time.Unix(0, 0), v.Policy); err != nil {
		return err
	}
	if v.At == nil {
		return nil
	}
	next := v.Policy
	if v.Pending != nil && v.Pending.At.Equal(*v.At) {
		next = v.Pending.Policy
	}
	return insert("next", v.Future, *v.At, next)
}
