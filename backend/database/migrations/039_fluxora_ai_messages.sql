CREATE TABLE IF NOT EXISTS fluxora_ai_messages (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 role VARCHAR(12) NOT NULL CHECK (role IN ('user','assistant')),
 content TEXT NOT NULL CHECK (length(trim(content)) > 0),
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS fluxora_ai_messages_user_created_idx
 ON fluxora_ai_messages(user_id,created_at DESC,id DESC);
