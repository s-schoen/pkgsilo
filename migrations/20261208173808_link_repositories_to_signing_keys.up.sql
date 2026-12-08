-- The key that signs the repository, NULL for an unsigned one. RESTRICT keeps a linked key from being deleted;
-- deleting a repository only drops its link.
ALTER TABLE repositories
    ADD COLUMN signing_key_id uuid,
    ADD CONSTRAINT repositories_signing_key_id_fkey
        FOREIGN KEY (signing_key_id) REFERENCES signing_keys (id) ON DELETE RESTRICT;

-- For the restrict check of a deleted key, which would otherwise scan every repository.
CREATE INDEX repositories_signing_key_id_idx ON repositories (signing_key_id);
