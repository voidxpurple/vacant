-- The moment of the last run of each source (docs/DATA-MODEL.md, 2.16; 005 R-035).

CREATE TABLE collection_run (
    source_name TEXT PRIMARY KEY CHECK (source_name <> ''),
    ran_at      INTEGER NOT NULL
) WITHOUT ROWID;
