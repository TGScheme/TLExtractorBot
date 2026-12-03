-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS package_layers (
    package_name TEXT PRIMARY KEY,
    layer        INTEGER NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE settings ADD COLUMN IF NOT EXISTS pulled_layer INTEGER NOT NULL DEFAULT 0;
-- +goose StatementEnd
