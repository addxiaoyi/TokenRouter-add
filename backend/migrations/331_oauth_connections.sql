-- OAuth connection center foundation: per-user provider grants beyond login.
-- Tokens are stored only as authenticated ciphertext (AES-GCM via the
-- deployment secret encryptor); plaintext never reaches this table.
CREATE TABLE IF NOT EXISTS oauth_connections (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_subject TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','revoked','expired','error')),
    scopes TEXT NOT NULL DEFAULT '',
    capabilities TEXT NOT NULL DEFAULT '',
    access_token_ciphertext TEXT NOT NULL DEFAULT '',
    refresh_token_ciphertext TEXT NOT NULL DEFAULT '',
    token_expires_at TIMESTAMPTZ NULL,
    consent_version TEXT NOT NULL DEFAULT '',
    consented_at TIMESTAMPTZ NULL,
    last_used_at TIMESTAMPTZ NULL,
    revoked_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, provider, provider_subject)
);
CREATE INDEX IF NOT EXISTS oauth_connections_user_idx ON oauth_connections (user_id, provider);
CREATE TABLE IF NOT EXISTS oauth_connection_audit (
    id BIGSERIAL PRIMARY KEY,
    connection_id BIGINT NULL REFERENCES oauth_connections(id) ON DELETE SET NULL,
    user_id BIGINT NOT NULL,
    provider TEXT NOT NULL,
    action TEXT NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS oauth_connection_audit_user_idx ON oauth_connection_audit (user_id, created_at DESC);
