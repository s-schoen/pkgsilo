DROP TABLE index_version_packages;
DROP TABLE index_files;
ALTER TABLE indexes DROP CONSTRAINT indexes_current_version_fkey;
DROP TABLE index_versions;
DROP TABLE indexes;
