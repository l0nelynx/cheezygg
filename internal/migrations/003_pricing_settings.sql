-- +goose Up
CREATE TABLE pricing_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    markup_bps BIGINT NOT NULL CHECK (markup_bps BETWEEN 0 AND 10000),
    fixed_fee_kopecks BIGINT NOT NULL CHECK (fixed_fee_kopecks BETWEEN 0 AND 1000000),
    updated_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE pricing_settings;
