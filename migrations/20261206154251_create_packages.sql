-- +goose Up
-- A package belongs to its repository: deleting the repository removes its packages. Their files go with them in
-- the service, since the database can't delete them.
CREATE TABLE packages (
    id            uuid        PRIMARY KEY,
    repository_id uuid        NOT NULL,
    name          text        NOT NULL,
    -- The canonical version, without an epoch of 0 where that's unambiguous, so that 0:1.0-1 and 1.0-1 are the same
    -- version.
    version       text        NOT NULL,
    architecture  text        NOT NULL,
    filename      text        NOT NULL,
    size          bigint      NOT NULL,
    -- The SHA-256 of the file, in lowercase hex.
    sha256        text        NOT NULL,
    summary       text        NOT NULL,
    description   text        NOT NULL,
    maintainer    text        NOT NULL,
    homepage      text        NOT NULL,
    -- Audit columns reference identities without a foreign key, so they survive deletes.
    created_by    uuid        NOT NULL,
    created_at    timestamptz NOT NULL,
    CONSTRAINT packages_repository_id_fkey
        FOREIGN KEY (repository_id) REFERENCES repositories (id) ON DELETE CASCADE,
    -- Also the index of the repository's packages.
    CONSTRAINT packages_repository_id_name_version_architecture_key
        UNIQUE (repository_id, name, version, architecture),
    -- The target of the publications' reference to their package, which keeps a publication in its package's
    -- repository.
    CONSTRAINT packages_repository_id_id_key UNIQUE (repository_id, id)
);

-- A publication puts a package of a repository's pool into a distribution of the same repository. Deleting the
-- package or the distribution removes it; deleting a distribution keeps the packages in the pool.
CREATE TABLE publications (
    repository_id uuid NOT NULL,
    package_id    uuid NOT NULL,
    distribution  text NOT NULL,
    CONSTRAINT publications_pkey PRIMARY KEY (package_id, distribution),
    CONSTRAINT publications_package_fkey
        FOREIGN KEY (repository_id, package_id) REFERENCES packages (repository_id, id) ON DELETE CASCADE,
    CONSTRAINT publications_distribution_fkey
        FOREIGN KEY (repository_id, distribution) REFERENCES distributions (repository_id, name) ON DELETE CASCADE
);

-- The index of the cascade from a distribution, and of the packages of a distribution.
CREATE INDEX publications_repository_id_distribution_idx ON publications (repository_id, distribution);

-- +goose Down
DROP TABLE publications;
DROP TABLE packages;
