-- +goose Up
ALTER TABLE distributions
    -- How many versions of each package the distribution holds at most, 0 for unlimited.
    ADD COLUMN max_versions integer NOT NULL DEFAULT 0,
    -- Audit columns reference identities without a foreign key, so they survive deletes.
    ADD COLUMN updated_by   uuid,
    ADD COLUMN updated_at   timestamptz,
    ADD CONSTRAINT distributions_max_versions_check CHECK (max_versions >= 0);

-- A distribution couldn't be changed before, so its creation was its last change.
UPDATE distributions SET updated_by = created_by, updated_at = created_at;

ALTER TABLE distributions
    ALTER COLUMN updated_by SET NOT NULL,
    ALTER COLUMN updated_at SET NOT NULL;

-- +goose Down
ALTER TABLE distributions
    DROP COLUMN max_versions,
    DROP COLUMN updated_by,
    DROP COLUMN updated_at;
