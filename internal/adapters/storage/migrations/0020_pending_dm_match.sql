-- The filters that matched when a direct message was queued (docs/DATA-MODEL.md, 2.15; 004 R-037).
-- A null value marks a filter that the job passed with no value of its own.

CREATE TABLE pending_dm_match (
    user_id     TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    position    INTEGER NOT NULL CHECK (position >= 0),
    filter      TEXT NOT NULL CHECK (
        filter IN ('stacks', 'areas', 'levels', 'work_models', 'contract_types', 'locations')
    ),
    value       TEXT CHECK (value IS NULL OR value <> ''),
    PRIMARY KEY (user_id, fingerprint, position),
    FOREIGN KEY (user_id, fingerprint) REFERENCES pending_dm (user_id, fingerprint)
        ON DELETE CASCADE ON UPDATE CASCADE
) WITHOUT ROWID;
