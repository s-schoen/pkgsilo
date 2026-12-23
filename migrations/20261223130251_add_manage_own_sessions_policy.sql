-- +goose Up
-- The editable policy that lets every identity see and end its own sessions and nobody else's. Reading them also
-- needs reading the identity, which the read-own-identity policy grants. A policy that already has the name stays
-- as it is.
INSERT INTO policies (id, name, source, created_by, updated_by, created_at, updated_at)
VALUES (
    '3d9f6a52-84c7-4be1-9f20-6b1e5c83a7d4',
    'manage-own-sessions',
    'permit (
    principal,
    action in [Action::"session:read", Action::"session:readFields", Action::"session:delete"],
    resource is Session
) when { resource.owner == principal };',
    '00000000-0000-0000-0000-000000000000',
    '00000000-0000-0000-0000-000000000000',
    now(),
    now()
)
ON CONFLICT (name) DO NOTHING;

-- Tells every running instance to load the policies again.
UPDATE policy_revision SET revision = revision + 1;

-- +goose Down
-- By the ID, so that a policy of somebody else with the name stays.
DELETE FROM policies WHERE id = '3d9f6a52-84c7-4be1-9f20-6b1e5c83a7d4';

UPDATE policy_revision SET revision = revision + 1;
