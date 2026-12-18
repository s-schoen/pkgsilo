-- +goose Up
CREATE TABLE signing_keys (
    id                 uuid        PRIMARY KEY,
    name               text        NOT NULL,
    description        text        NOT NULL,
    -- The primary key's fingerprint, 40 uppercase hex digits.
    fingerprint        text        NOT NULL,
    algorithm          text        NOT NULL,
    user_ids           text[]      NOT NULL,
    -- NULL for a key that never expires.
    expires_at         timestamptz,
    origin             text        NOT NULL,
    -- The armored public key, in the clear.
    public_key         text        NOT NULL,
    -- The armored private key, sealed by core/secretbox with the row's ID as additional data, and the ID of the
    -- secret it was sealed under.
    sealed_private_key bytea       NOT NULL,
    secret_id          text        NOT NULL,
    -- Audit columns reference identities without a foreign key, so they survive deletes.
    created_by         uuid        NOT NULL,
    updated_by         uuid        NOT NULL,
    created_at         timestamptz NOT NULL,
    updated_at         timestamptz NOT NULL,
    CONSTRAINT signing_keys_name_key UNIQUE (name),
    CONSTRAINT signing_keys_fingerprint_key UNIQUE (fingerprint),
    CONSTRAINT signing_keys_origin_check CHECK (origin IN ('generated', 'imported'))
);

CREATE INDEX signing_keys_created_at_id_idx ON signing_keys (created_at, id);

-- +goose Down
DROP TABLE signing_keys;
