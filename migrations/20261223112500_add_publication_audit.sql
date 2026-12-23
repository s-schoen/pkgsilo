-- +goose Up
-- Who published the package into the distribution, and when: NULL for a publication from before these columns
-- existed. Audit columns reference identities without a foreign key, so they survive deletes.
ALTER TABLE publications
    ADD COLUMN created_by uuid,
    ADD COLUMN created_at timestamptz;

-- +goose Down
ALTER TABLE publications
    DROP COLUMN created_by,
    DROP COLUMN created_at;
