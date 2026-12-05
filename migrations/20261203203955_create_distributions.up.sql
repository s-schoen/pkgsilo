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
