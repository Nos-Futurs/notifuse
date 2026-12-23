package schema

const MessageEventIndexes = `
CREATE INDEX IF NOT EXISTS idx_queue_dispatch ON email_queue(priority,created_at) WHERE status IN ('pending','failed','processing');
CREATE INDEX IF NOT EXISTS idx_queue_dispatch_provider ON email_queue(integration_id,priority,created_at) WHERE status IN ('pending','failed','processing');
CREATE INDEX IF NOT EXISTS idx_history_recent_failures ON message_history (failed_at DESC) WHERE failed_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_history_recent_bounces ON message_history (bounced_at DESC) WHERE bounced_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_history_recent_complaints ON message_history (complained_at DESC) WHERE complained_at IS NOT NULL;
`

// A stale membership is storage debris, not a transition. Preserve each user
// trigger's firing mode, including replication-only and disabled triggers.
// All changes run in one statement so an error rolls back trigger changes too.
const RemoveStaleMemberships = `
DO $repair$
DECLARE
 restore_commands text;
BEGIN
 LOCK TABLE contact_segments IN ACCESS EXCLUSIVE MODE;
 IF NOT EXISTS (SELECT FROM contact_segments m WHERE NOT EXISTS (SELECT FROM contacts c WHERE c.email=m.email)) THEN
  RETURN;
 END IF;
 SELECT string_agg(format('ALTER TABLE contact_segments ENABLE %s TRIGGER %I',
  CASE tgenabled WHEN 'R' THEN 'REPLICA' WHEN 'A' THEN 'ALWAYS' ELSE '' END,tgname),';')
 INTO restore_commands FROM pg_trigger
 WHERE tgrelid='contact_segments'::regclass AND NOT tgisinternal AND tgenabled <> 'D';
 ALTER TABLE contact_segments DISABLE TRIGGER USER;
 DELETE FROM contact_segments m WHERE NOT EXISTS (SELECT FROM contacts c WHERE c.email=m.email);
 IF restore_commands IS NOT NULL THEN EXECUTE restore_commands; END IF;
END
$repair$;
`
