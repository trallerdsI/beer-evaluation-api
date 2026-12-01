CREATE TABLE IF NOT EXISTS fcm_tokens (
    token_hash CHAR(64) PRIMARY KEY,
    token TEXT NOT NULL,
    user_id UUID NOT NULL REFERENCES beerUsers(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_fcm_tokens_user_id ON fcm_tokens(user_id);

ALTER TABLE fcm_tokens ENABLE ROW LEVEL SECURITY;
