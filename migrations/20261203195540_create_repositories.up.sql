CREATE TABLE repositories (
    id          uuid        PRIMARY KEY,
    name        text        NOT NULL,
    format      text        NOT NULL,
    description text        NOT NULL,
    -- Audit columns reference identities without a foreign key, so they survive deletes.
    created_by  uuid        NOT NULL,
    updated_by  uuid        NOT NULL,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    CONSTRAINT repositories_name_key UNIQUE (name),
    CONSTRAINT repositories_format_check CHECK (format IN ('deb', 'rpm'))
);

CREATE INDEX repositories_created_at_id_idx ON repositories (created_at, id);
