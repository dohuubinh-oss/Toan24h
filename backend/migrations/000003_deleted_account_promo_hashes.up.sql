CREATE TABLE IF NOT EXISTS deleted_account_promo_hashes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email_hash VARCHAR(64) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_deleted_account_promo_hashes_expires_at
    ON deleted_account_promo_hashes (expires_at);
