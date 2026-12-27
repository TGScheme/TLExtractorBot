-- +goose Up
-- +goose StatementBegin
ALTER TABLE layer_pages ADD COLUMN IF NOT EXISTS renamed_from INTEGER NOT NULL DEFAULT 0;
-- +goose StatementEnd
