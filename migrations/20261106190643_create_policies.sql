-- +goose Up
-- A policy is a named document of one or more Cedar statements.
CREATE TABLE policies (
    id         uuid        PRIMARY KEY,
    name       text        NOT NULL,
    source     text        NOT NULL,
    -- Audit columns reference identities without a foreign key, so they survive deletes.
    created_by uuid        NOT NULL,
    updated_by uuid        NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT policies_name_key UNIQUE (name)
);

CREATE INDEX policies_created_at_id_idx ON policies (created_at, id);

-- The one row that says which version of the policies is current. Every policy write updates it in its
-- transaction, which serializes policy writes and tells every instance to load the policies again.
CREATE TABLE policy_revision (
    singleton boolean PRIMARY KEY DEFAULT true,
    revision  bigint  NOT NULL,
    CONSTRAINT policy_revision_singleton_check CHECK (singleton)
);

INSERT INTO policy_revision (revision) VALUES (1);

-- The administrators group and the policy that grants it everything are created by
-- `pkgsilo identity create --admin`, together with the first administrator.
--
-- now() is the same in the whole migration, so the seeded policies are a microsecond apart, which lists them in this
-- order.

-- The editable policy that lets every identity read itself.
INSERT INTO policies (id, name, source, created_by, updated_by, created_at, updated_at)
VALUES (
    'b52e0d47-6c19-4f3a-8e75-2a9c14d7e608',
    'read-own-identity',
    'permit (principal, action in [Action::"identity:read", Action::"identity:readFields"], resource is Identity) when { resource == principal };',
    '00000000-0000-0000-0000-000000000000',
    '00000000-0000-0000-0000-000000000000',
    now(),
    now()
);

-- The editable policy that lets every identity manage its own API keys and nobody else's. Reading them also
-- needs reading the identity, which the read-own-identity policy grants.
INSERT INTO policies (id, name, source, created_by, updated_by, created_at, updated_at)
VALUES (
    'eec871a1-b2f0-4e80-ad5b-edfe91e7e1a1',
    'manage-own-api-keys',
    'permit (
    principal,
    action in [Action::"apikey:read", Action::"apikey:readFields", Action::"apikey:create", Action::"apikey:delete"],
    resource is APIKey
) when { resource.owner == principal };',
    '00000000-0000-0000-0000-000000000000',
    '00000000-0000-0000-0000-000000000000',
    now() + interval '1 microsecond',
    now() + interval '1 microsecond'
);

-- The editable policy that lets every identity see when its own password was set and change it by giving
-- the current one. It grants no reset, so nobody can give themselves a first password: a leaked API key
-- can't create a password that would outlive its revocation. Reading the password also needs reading the
-- identity, which the read-own-identity policy grants.
INSERT INTO policies (id, name, source, created_by, updated_by, created_at, updated_at)
VALUES (
    'aa16e382-ce94-4c7b-b40e-136864f67c29',
    'manage-own-password',
    'permit (
    principal,
    action in [Action::"password:read", Action::"password:readFields", Action::"password:change"],
    resource is Password
) when { resource.owner == principal };',
    '00000000-0000-0000-0000-000000000000',
    '00000000-0000-0000-0000-000000000000',
    now() + interval '2 microseconds',
    now() + interval '2 microseconds'
);

-- +goose Down
DROP TABLE policy_revision;
DROP TABLE policies;
