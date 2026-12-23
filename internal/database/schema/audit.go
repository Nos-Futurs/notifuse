package schema

const AuditSubjectDDL = `ALTER TABLE IF EXISTS audit_logs ADD COLUMN IF NOT EXISTS subject text NOT NULL DEFAULT ''`

var AuditSchema = []string{
	`CREATE TABLE IF NOT EXISTS audit_logs(
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 workspace_id text NOT NULL,
 workspace_created_at timestamp NOT NULL,
 actor_id text NOT NULL,
 actor_type text NOT NULL,
 actor_name text NOT NULL,
 action text NOT NULL,
 status smallint NOT NULL,
 request_id text NOT NULL
 )`,
	AuditSubjectDDL,
	`CREATE INDEX IF NOT EXISTS audit_by_workspace ON audit_logs(workspace_id,workspace_created_at,id DESC)`,
	`CREATE TABLE IF NOT EXISTS audit_retention(
 workspace_id text NOT NULL,workspace_created_at timestamp NOT NULL, days integer NOT NULL CHECK(days BETWEEN 1 AND 36500),
 PRIMARY KEY(workspace_id,workspace_created_at))`,
	`CREATE OR REPLACE FUNCTION audit_guard() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
 IF TG_OP='DELETE' AND EXISTS(SELECT 1 FROM audit_retention p WHERE p.workspace_id=OLD.workspace_id
 AND p.workspace_created_at=OLD.workspace_created_at AND OLD.recorded_at < now() - make_interval(days=>p.days)) THEN RETURN OLD; END IF;
 RAISE EXCEPTION 'Audit entries cannot be changed';
 END $$`,
	`CREATE OR REPLACE TRIGGER protect_audit BEFORE UPDATE OR DELETE ON audit_logs FOR EACH ROW EXECUTE FUNCTION audit_guard()`,
	`CREATE OR REPLACE TRIGGER protect_audit_truncate BEFORE TRUNCATE ON audit_logs FOR EACH STATEMENT EXECUTE FUNCTION audit_guard()`,
	`CREATE OR REPLACE FUNCTION expire_audit() RETURNS integer LANGUAGE plpgsql AS $$
 DECLARE affected integer;
 BEGIN
 DELETE FROM audit_logs WHERE id IN (SELECT a.id FROM audit_logs a JOIN audit_retention p USING(workspace_id,workspace_created_at)
 WHERE a.recorded_at < now()-make_interval(days=>p.days) ORDER BY a.id LIMIT 5000 FOR UPDATE OF a SKIP LOCKED);
 GET DIAGNOSTICS affected=ROW_COUNT;
 RETURN affected;
 END $$`,
}
