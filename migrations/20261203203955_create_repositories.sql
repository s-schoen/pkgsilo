-- +goose Up
CREATE TABLE repositories (
    id             uuid        PRIMARY KEY,
    name           text        NOT NULL,
    format         text        NOT NULL,
    description    text        NOT NULL,
    -- The key that signs the repository, NULL for an unsigned one. RESTRICT keeps a linked key from being deleted;
    -- deleting a repository only drops its link.
    signing_key_id uuid,
    -- Audit columns reference identities without a foreign key, so they survive deletes.
    created_by     uuid        NOT NULL,
    updated_by     uuid        NOT NULL,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL,
    CONSTRAINT repositories_name_key UNIQUE (name),
    CONSTRAINT repositories_format_check CHECK (format IN ('deb', 'rpm')),
    CONSTRAINT repositories_signing_key_id_fkey
        FOREIGN KEY (signing_key_id) REFERENCES signing_keys (id) ON DELETE RESTRICT
);

CREATE INDEX repositories_created_at_id_idx ON repositories (created_at, id);
-- For the restrict check of a deleted key, which would otherwise scan every repository.
CREATE INDEX repositories_signing_key_id_idx ON repositories (signing_key_id);

-- A distribution belongs to its repository: deleting the repository removes its distributions.
CREATE TABLE distributions (
    repository_id uuid        NOT NULL,
    name          text        NOT NULL,
    -- Audit columns reference identities without a foreign key, so they survive deletes.
    created_by    uuid        NOT NULL,
    created_at    timestamptz NOT NULL,
    CONSTRAINT distributions_pkey PRIMARY KEY (repository_id, name),
    CONSTRAINT distributions_repository_id_fkey
        FOREIGN KEY (repository_id) REFERENCES repositories (id) ON DELETE CASCADE
);

CREATE INDEX distributions_repository_id_created_at_name_idx ON distributions (repository_id, created_at, name);

-- +goose Down
DROP TABLE distributions;
DROP TABLE repositories;
