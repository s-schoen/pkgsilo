-- The target of the publications' reference to their package, which keeps a publication in its package's
-- repository.
ALTER TABLE packages ADD CONSTRAINT packages_repository_id_id_key UNIQUE (repository_id, id);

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
