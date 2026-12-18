-- +goose Up
-- The index of a distribution: the files that apt or dnf read, built as a whole new version on every change. Its
-- row is what a build locks, so that the builds of one distribution run one after another, and it points at the
-- current version. It goes with its distribution.
CREATE TABLE indexes (
    repository_id      uuid NOT NULL,
    distribution       text NOT NULL,
    -- NULL until the first build commits.
    current_version_id uuid,
    CONSTRAINT indexes_pkey PRIMARY KEY (repository_id, distribution),
    CONSTRAINT indexes_distribution_fkey
        FOREIGN KEY (repository_id, distribution) REFERENCES distributions (repository_id, name) ON DELETE CASCADE
);

-- A version of a distribution's index. The current one and the two before it are kept, so that a client in the
-- middle of an update still finds the files that the index it read lists.
CREATE TABLE index_versions (
    id                uuid        PRIMARY KEY,
    repository_id     uuid        NOT NULL,
    distribution      text        NOT NULL,
    -- Counts up per distribution, from 1.
    number            bigint      NOT NULL,
    -- The version of the renderer that built it, so that a newer one builds it again.
    generator_version integer     NOT NULL,
    -- apt's Release Date, or rpm-md's timestamp, which the next version never goes back from.
    release_date      timestamptz NOT NULL,
    built_at          timestamptz NOT NULL,
    -- The key that signed it, NULL for an unsigned version. No foreign key, so that a key that's unlinked and
    -- deleted blocks nothing.
    signing_key_id    uuid,
    fingerprint       text,
    CONSTRAINT index_versions_index_fkey
        FOREIGN KEY (repository_id, distribution) REFERENCES indexes (repository_id, distribution) ON DELETE CASCADE,
    -- Also the index of a distribution's versions.
    CONSTRAINT index_versions_repository_id_distribution_number_key UNIQUE (repository_id, distribution, number),
    -- The target of the current version's reference, which keeps it in its distribution.
    CONSTRAINT index_versions_repository_id_distribution_id_key UNIQUE (repository_id, distribution, id),
    CONSTRAINT index_versions_number_check CHECK (number > 0),
    CONSTRAINT index_versions_signed_check CHECK ((signing_key_id IS NULL) = (fingerprint IS NULL))
);

ALTER TABLE indexes
    ADD CONSTRAINT indexes_current_version_fkey
        FOREIGN KEY (repository_id, distribution, current_version_id)
            REFERENCES index_versions (repository_id, distribution, id);

-- A file of a version, under its path relative to the distribution's directory, such as Release or
-- repodata/repomd.xml. Its content is a blob.
CREATE TABLE index_files (
    version_id   uuid   NOT NULL,
    path         text   NOT NULL,
    -- The SHA-256 of the content, in lowercase hex, by which clients fetch it too.
    sha256       text   NOT NULL,
    size         bigint NOT NULL,
    content_type text   NOT NULL,
    CONSTRAINT index_files_pkey PRIMARY KEY (version_id, path),
    CONSTRAINT index_files_version_id_fkey
        FOREIGN KEY (version_id) REFERENCES index_versions (id) ON DELETE CASCADE
);

-- The lookup of a file by its hash.
CREATE INDEX index_files_sha256_idx ON index_files (sha256);

-- The packages that a version lists, so that a client may download a package that a kept version lists. It goes
-- with the package, whose file is gone with it.
CREATE TABLE index_version_packages (
    version_id uuid NOT NULL,
    package_id uuid NOT NULL,
    CONSTRAINT index_version_packages_pkey PRIMARY KEY (version_id, package_id),
    CONSTRAINT index_version_packages_version_id_fkey
        FOREIGN KEY (version_id) REFERENCES index_versions (id) ON DELETE CASCADE,
    CONSTRAINT index_version_packages_package_id_fkey
        FOREIGN KEY (package_id) REFERENCES packages (id) ON DELETE CASCADE
);

-- The lookup of the versions that list a package, and the cascade from a package.
CREATE INDEX index_version_packages_package_id_idx ON index_version_packages (package_id);

-- +goose Down
DROP TABLE index_version_packages;
DROP TABLE index_files;
ALTER TABLE indexes DROP CONSTRAINT indexes_current_version_fkey;
DROP TABLE index_versions;
DROP TABLE indexes;
