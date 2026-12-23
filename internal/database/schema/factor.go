package schema

const FactorDDL = `
CREATE TABLE IF NOT EXISTS authenticator_policy (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton), required boolean NOT NULL DEFAULT false
);
INSERT INTO authenticator_policy DEFAULT VALUES ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS authenticators (
 user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 seed text NOT NULL DEFAULT '', enabled_at timestamptz, last_step bigint NOT NULL DEFAULT -1,
 recovery text[] NOT NULL DEFAULT '{}', failures integer NOT NULL DEFAULT 0, retry_after timestamptz,
 setup_sid uuid, setup_until timestamptz
);
CREATE TABLE IF NOT EXISTS authenticator_challenges (
 digest bytea PRIMARY KEY, session_id uuid NOT NULL UNIQUE REFERENCES user_sessions(id) ON DELETE CASCADE,
 expires_at timestamptz NOT NULL, attempts integer NOT NULL DEFAULT 0, enrollment boolean NOT NULL
);
CREATE INDEX IF NOT EXISTS authenticator_expiry ON authenticator_challenges(expires_at);`
