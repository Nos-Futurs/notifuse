package schema

// Each workspace has its own random HMAC key. A returning contact consumes
// retained entries inside the same transaction that inserts the contact.
const OptOutDDL = `
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE TABLE IF NOT EXISTS opt_out_secret (
 singleton boolean PRIMARY KEY CHECK(singleton), material bytea NOT NULL
);
INSERT INTO opt_out_secret VALUES (true,gen_random_bytes(32)) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS contact_opt_outs(
 address_key bytea NOT NULL,
 list_id varchar(32) NOT NULL,
 status text NOT NULL CHECK(status IN ('unsubscribed','bounced','complained')),
 expires_at timestamptz NOT NULL,
 PRIMARY KEY(address_key,list_id)
);
CREATE INDEX IF NOT EXISTS opt_out_expiration ON contact_opt_outs(expires_at);
CREATE OR REPLACE FUNCTION opt_out_key(address text) RETURNS bytea LANGUAGE sql STABLE STRICT AS $$
 SELECT hmac(convert_to(lower(trim(address)), 'UTF8'),material,'sha256') FROM opt_out_secret WHERE singleton
$$;
CREATE OR REPLACE FUNCTION restore_contact_choices() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 WITH retained AS (
  DELETE FROM contact_opt_outs WHERE address_key=opt_out_key(NEW.email)
  RETURNING list_id,status,expires_at
 )
 INSERT INTO contact_lists(email,list_id,status)
 SELECT NEW.email,r.list_id,r.status FROM retained r JOIN lists l ON l.id=r.list_id
 WHERE r.expires_at>now() AND l.deleted_at IS NULL
 ON CONFLICT(email,list_id) DO NOTHING;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER restore_contact_choices AFTER INSERT ON contacts
 FOR EACH ROW EXECUTE FUNCTION restore_contact_choices();
CREATE INDEX IF NOT EXISTS custom_event_address ON custom_events(lower(email),occurred_at DESC);
`
