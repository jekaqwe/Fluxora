CREATE TABLE IF NOT EXISTS registration_verifications (
    id BIGSERIAL PRIMARY KEY,
    first_name TEXT NOT NULL,
    last_name TEXT NOT NULL,
    username TEXT NOT NULL,
    email TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    code_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0 AND attempts <= 5),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS registration_verifications_email_unique ON registration_verifications (LOWER(email));
CREATE UNIQUE INDEX IF NOT EXISTS registration_verifications_username_unique ON registration_verifications (LOWER(username));
CREATE INDEX IF NOT EXISTS registration_verifications_expiry_idx ON registration_verifications (expires_at);
