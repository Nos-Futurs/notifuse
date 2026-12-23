package schema

const ConsentDDL = `
ALTER TABLE message_history
 ADD COLUMN IF NOT EXISTS tracked_opens boolean NOT NULL DEFAULT true,
 ADD COLUMN IF NOT EXISTS tracked_clicks boolean NOT NULL DEFAULT true;
ALTER TABLE contacts
 ADD COLUMN IF NOT EXISTS tracking_opens_consent text CHECK (tracking_opens_consent IN ('granted','denied')),
 ADD COLUMN IF NOT EXISTS tracking_clicks_consent text CHECK (tracking_clicks_consent IN ('granted','denied')),
 ADD COLUMN IF NOT EXISTS tracking_consent_updated_at timestamptz,
 ADD COLUMN IF NOT EXISTS tracking_consent_source varchar(50);
CREATE OR REPLACE FUNCTION honor_tracking_consent() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE choice record;
BEGIN
 IF NEW.opened_at IS NOT DISTINCT FROM OLD.opened_at AND NEW.clicked_at IS NOT DISTINCT FROM OLD.clicked_at AND NEW.clicked_links IS NOT DISTINCT FROM OLD.clicked_links THEN RETURN NEW; END IF;
 -- Allow erasing destinations without recording new engagement.
 IF NEW.opened_at IS NOT DISTINCT FROM OLD.opened_at AND NEW.clicked_at IS NOT DISTINCT FROM OLD.clicked_at
 AND jsonb_typeof(NEW.clicked_links)='object' AND OLD.clicked_links @> NEW.clicked_links
 AND NOT EXISTS (SELECT FROM jsonb_each(NEW.clicked_links) AS item WHERE OLD.clicked_links->item.key IS DISTINCT FROM item.value)
 THEN RETURN NEW; END IF;
 SELECT tracking_opens_consent AS opens, tracking_clicks_consent AS clicks INTO choice FROM contacts WHERE email=NEW.contact_email;
 IF NOT FOUND THEN
   NEW.opened_at := OLD.opened_at;
   NEW.clicked_at := OLD.clicked_at;
   -- An erasure may still clear a message's historical destinations.
   IF NEW.clicked_links IS NOT NULL THEN NEW.clicked_links := OLD.clicked_links; END IF;
   RETURN NEW;
 END IF;
 IF (NOT NEW.tracked_opens OR choice.opens='denied') AND OLD.opened_at IS NULL THEN NEW.opened_at:=NULL; END IF;
 IF NOT NEW.tracked_clicks OR choice.clicks='denied' THEN
   NEW.clicked_at:=OLD.clicked_at;
   IF NEW.clicked_links IS NOT NULL THEN NEW.clicked_links:=OLD.clicked_links; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER honor_tracking_consent BEFORE UPDATE OF opened_at,clicked_at,clicked_links ON message_history FOR EACH ROW EXECUTE FUNCTION honor_tracking_consent();`

// Receipt flags stay with the message, so timeline retention cannot replay
// an old click. Consent is applied by the BEFORE trigger on this same row.
const LinkReceiptsDDL = `
CREATE OR REPLACE FUNCTION notify_verified_link() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 hit record;
 emitted boolean := false;
BEGIN
 FOR hit IN SELECT key,value FROM jsonb_each(NEW.clicked_links)
 WHERE value->'verified'='true'::jsonb AND (OLD.clicked_links->key->'verified') IS DISTINCT FROM 'true'::jsonb
 LOOP
 INSERT INTO contact_timeline(email,operation,entity_type,kind,entity_id,changes,created_at)
 VALUES(NEW.contact_email,'update','message_history','email.link_clicked',NEW.id,
 jsonb_build_object('clicked_url',jsonb_build_object('new',hit.key),
 'broadcast_id',jsonb_build_object('new',NEW.broadcast_id),
 'template_id',jsonb_build_object('new',NEW.template_id),
 'automation_id',jsonb_build_object('new',NEW.automation_id)),
 (hit.value->>'last_at')::timestamptz);
 emitted := true;
 END LOOP;
 -- A first click or verified event queues the contact via the timeline.
 -- Legacy destinations can also affect segments, without firing automations.
 IF NOT emitted AND OLD.clicked_at IS NOT NULL AND EXISTS (
   SELECT 1 FROM jsonb_object_keys(NEW.clicked_links) AS links(url)
   WHERE (OLD.clicked_links ? url) IS NOT TRUE
 ) THEN
   INSERT INTO contact_segment_queue(email,queued_at) VALUES(NEW.contact_email,now())
   ON CONFLICT(email) DO UPDATE SET queued_at=excluded.queued_at;
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER notify_verified_link AFTER UPDATE OF clicked_links ON message_history
 FOR EACH ROW WHEN(jsonb_typeof(NEW.clicked_links)='object' AND OLD.clicked_links IS DISTINCT FROM NEW.clicked_links)
 EXECUTE FUNCTION notify_verified_link();`
