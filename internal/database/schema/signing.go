package schema

const SigningDDL = `CREATE TABLE IF NOT EXISTS smtp_signing_domains(
 domain text PRIMARY KEY, selector text NOT NULL, record text NOT NULL,
 encrypted_key text NOT NULL, failures int NOT NULL DEFAULT 0, verified_at timestamptz, checked_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now()
);`
