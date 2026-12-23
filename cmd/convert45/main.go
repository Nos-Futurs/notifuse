// Command convert45 works only on explicitly named, offline PostgreSQL copies.
// Use libpq PG* variables for the connection and AGPL_COPY_PREFIX=copy_<name>.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/database"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/migrations"
	_ "github.com/lib/pq"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := convert(ctx, os.Getenv("AGPL_COPY_PREFIX")); err != nil {
		log.Fatal(err)
	}
}
func open(ctx context.Context, name string) (*sql.Tx, func(), error) {
	db, err := sql.Open("postgres", "dbname="+name)
	if err != nil {
		return nil, nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	closeDB := func() { tx.Rollback(); db.Close() }
	var actual string
	if err = tx.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != name {
		closeDB()
		return nil, nil, fmt.Errorf("cannot verify copy %s: %v", name, err)
	}
	if _, err = tx.ExecContext(ctx, "SET LOCAL lock_timeout='5s'; SET LOCAL search_path=public"); err != nil {
		closeDB()
		return nil, nil, err
	}
	return tx, closeDB, nil
}
func convert(ctx context.Context, prefix string) error {
	if !regexp.MustCompile("^copy_[a-z0-9_]{1,30}$").MatchString(prefix) {
		return errors.New("AGPL_COPY_PREFIX must be copy_<name>")
	}
	tx, done, err := open(ctx, prefix+"_system")
	if err != nil {
		return err
	}
	defer done()
	var ready, valid bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM settings WHERE key='agpl_copy_45'), 
 EXISTS(SELECT FROM settings WHERE key='db_version' AND value='45') AND NOT EXISTS(SELECT FROM user_totp)
 AND NOT EXISTS(SELECT FROM oauth_grants) AND NOT EXISTS(SELECT FROM user_recovery_codes)`).Scan(&ready, &valid)
	if err != nil {
		return err
	}
	if !valid {
		return errors.New("requires v45 without existing MFA or OAuth grants")
	}
	if ready {
		return nil
	}
	rows, err := tx.QueryContext(ctx, "SELECT id FROM workspaces ORDER BY id")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return errors.New("empty workspace catalogue")
	}
	if _, err = tx.ExecContext(ctx, "ALTER TABLE audit_logs RENAME TO archived_audit_logs_45"); err != nil {
		return err
	}
	if err = (&migrations.AuditMigration{}).UpdateSystem(ctx, nil, tx); err != nil {
		return err
	}
	if err = (&migrations.SigningMigration{}).UpdateSystem(ctx, nil, tx); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(recorded_at,workspace_id,workspace_created_at,actor_id,actor_type,actor_name,action,status,request_id)
 SELECT a.occurred_at,w.id,w.created_at,coalesce(a.actor_id,''),a.actor_type,coalesce(a.actor_name,''),a.action,coalesce(a.status_code,0),coalesce(a.request_id,'')
 FROM archived_audit_logs_45 a JOIN workspaces w ON w.id=a.workspace_id AND w.created_at<=a.occurred_at ORDER BY a.occurred_at,a.id;
 INSERT INTO settings(key,value) VALUES ('agpl_copy_45','1')`)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, id := range ids {
		name, e := database.WorkspaceName(&config.DatabaseConfig{Prefix: prefix}, id)
		if e != nil || !strings.HasPrefix(name, prefix+"_ws_") || seen[name] {
			return errors.New("invalid or duplicate workspace name")
		}
		seen[name] = true
		if e = adapt(ctx, name, id); e != nil {
			return fmt.Errorf("workspace %s: %w", id, e)
		}
	}
	return tx.Commit()
}
func adapt(ctx context.Context, name, id string) error {
	tx, done, err := open(ctx, name)
	if err != nil {
		return err
	}
	defer done()
	var ready, valid bool
	err = tx.QueryRowContext(ctx, `SELECT to_regclass('public.agpl_copy_45') IS NOT NULL,
 NOT EXISTS(SELECT FROM contact_opt_out_hashes) AND NOT EXISTS(SELECT FROM email_queue)
 AND NOT EXISTS(SELECT FROM data_retention_erasure_queue)
 AND NOT EXISTS(SELECT FROM broadcasts WHERE tracking_mode NOT IN ('inherit','no_tracking',''))`).Scan(&ready, &valid)
	if err != nil {
		return err
	}
	if !valid {
		return errors.New("unconverted opt-outs, tracking modes or queued work")
	}
	if ready {
		return nil
	}
	_, err = tx.ExecContext(ctx, `ALTER TABLE contact_lists ADD COLUMN IF NOT EXISTS confirmation_requested_at timestamptz;
ALTER TABLE message_history RENAME COLUMN opens_tracked TO tracked_opens;
ALTER TABLE message_history RENAME COLUMN clicks_tracked TO tracked_clicks;
ALTER TABLE message_history ALTER COLUMN tracked_opens SET DEFAULT true, ALTER COLUMN tracked_clicks SET DEFAULT true;
ALTER TABLE message_history DISABLE TRIGGER USER;
UPDATE message_history SET tracked_opens=coalesce(tracked_opens,true),tracked_clicks=coalesce(tracked_clicks,true)
 WHERE tracked_opens IS NULL OR tracked_clicks IS NULL;
ALTER TABLE message_history ENABLE TRIGGER USER;
ALTER TABLE message_history ALTER COLUMN tracked_opens SET NOT NULL,ALTER COLUMN tracked_clicks SET NOT NULL;
UPDATE broadcasts SET audience=jsonb_set(audience,'{tracking_mode}',to_jsonb(tracking_mode)) WHERE tracking_mode='no_tracking';
DROP TRIGGER IF EXISTS contact_before_changes_opt_out_restore_trigger ON contacts;
ALTER FUNCTION automation_enroll_contact(varchar,varchar,varchar,varchar,jsonb) RENAME TO archived_enroll_45;
CREATE TABLE agpl_copy_45 (converted_at timestamptz DEFAULT now());
INSERT INTO agpl_copy_45 DEFAULT VALUES;`)
	if err != nil {
		return err
	}
	if err = database.PrepareWorkspaceCopy(tx); err != nil {
		return err
	}
	if err = (&migrations.SigningMigration{}).UpdateWorkspace(ctx, nil, &domain.Workspace{ID: id}, tx); err != nil {
		return err
	}
	return tx.Commit()
}
