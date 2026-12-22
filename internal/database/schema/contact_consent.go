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
 SELECT tracking_opens_consent AS opens, tracking_clicks_consent AS clicks INTO choice FROM contacts WHERE email=NEW.contact_email;
 IF (NOT NEW.tracked_opens OR choice.opens='denied') AND OLD.opened_at IS NULL THEN NEW.opened_at:=NULL; END IF;
 IF NOT NEW.tracked_clicks OR choice.clicks='denied' THEN NEW.clicked_at:=OLD.clicked_at; NEW.clicked_links:=OLD.clicked_links; END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER honor_tracking_consent BEFORE UPDATE OF opened_at,clicked_at,clicked_links ON message_history FOR EACH ROW EXECUTE FUNCTION honor_tracking_consent();`
