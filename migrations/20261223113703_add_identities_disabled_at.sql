-- +goose Up
-- When the identity was disabled, so that it can't authenticate in any way. NULL: it's enabled.
ALTER TABLE identities ADD COLUMN disabled_at timestamptz;

-- +goose Down
ALTER TABLE identities DROP COLUMN disabled_at;
