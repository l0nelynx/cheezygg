-- +goose Up
ALTER TABLE quotes ADD COLUMN exchange_rate NUMERIC(18,6) NOT NULL DEFAULT 0;
ALTER TABLE quotes ADD COLUMN provider_raw JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE orders ADD COLUMN exchange_rate NUMERIC(18,6) NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN provider_raw JSONB NOT NULL DEFAULT '{}'::jsonb;

CREATE TABLE steam_accounts (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    steam_login VARCHAR(255) NOT NULL,
    last_validated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE provider_snapshots (
    id BIGSERIAL PRIMARY KEY,
    provider VARCHAR(40) NOT NULL,
    balance_kopecks BIGINT NOT NULL,
    sample_kopecks BIGINT NOT NULL,
    exchange_rate NUMERIC(18,6) NOT NULL DEFAULT 0,
    usd_price NUMERIC(18,6) NOT NULL DEFAULT 0,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    source VARCHAR(40) NOT NULL DEFAULT 'admin_refresh',
    actor_user_id BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX provider_snapshots_provider_created_idx ON provider_snapshots(provider, created_at DESC);
CREATE INDEX orders_status_created_idx ON orders(payment_status, fulfillment_status, created_at DESC);

-- +goose Down
DROP TABLE provider_snapshots, steam_accounts;
ALTER TABLE orders DROP COLUMN provider_raw, DROP COLUMN exchange_rate;
ALTER TABLE quotes DROP COLUMN provider_raw, DROP COLUMN exchange_rate;
