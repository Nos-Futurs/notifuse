package schema

// PostgreSQL orders triggers by name. Apply feedback before publishing message events.
const FeedbackDDL = `
DROP TRIGGER IF EXISTS message_history_status_trigger ON message_history;
CREATE OR REPLACE FUNCTION update_contact_lists_on_status_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 target text := NULLIF(NEW.list_id,'');
 choice text;
 changed timestamptz;
BEGIN
 IF NEW.complained_at IS NOT NULL AND OLD.complained_at IS NULL THEN
  choice:='complained'; changed:=NEW.complained_at;
 ELSIF NEW.bounced_at IS NOT NULL AND OLD.bounced_at IS NULL THEN
  choice:='bounced'; changed:=NEW.bounced_at;
 ELSIF NEW.unsubscribed_at IS NOT NULL AND OLD.unsubscribed_at IS NULL THEN
  choice:='unsubscribed'; changed:=NEW.unsubscribed_at;
  IF target IS NULL AND NEW.automation_id IS NOT NULL THEN
   SELECT list_id INTO target FROM automations WHERE id=NEW.automation_id AND deleted_at IS NULL;
  END IF;
 ELSE RETURN NEW;
 END IF;
 IF target IS NULL THEN RETURN NEW; END IF;
 INSERT INTO contact_lists(email,list_id,status,updated_at)
 SELECT c.email,l.id,choice,changed FROM contacts c CROSS JOIN lists l
 WHERE c.email=NEW.contact_email AND l.id=target AND l.deleted_at IS NULL
 FOR KEY SHARE OF c,l
 ON CONFLICT(email,list_id) DO UPDATE SET status=EXCLUDED.status,updated_at=EXCLUDED.updated_at
 WHERE contact_lists.status<>EXCLUDED.status AND contact_lists.status<>'complained'
 AND (contact_lists.status<>'bounced' OR EXCLUDED.status='complained');
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER apply_list_feedback AFTER UPDATE OF complained_at,bounced_at,unsubscribed_at ON message_history
 FOR EACH ROW EXECUTE FUNCTION update_contact_lists_on_status_change();
`
