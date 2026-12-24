-- The post of each source in the log forum (docs/DATA-MODEL.md, 2.13; 004 R-041).

CREATE TABLE log_post (
    source_name TEXT PRIMARY KEY CHECK (source_name <> ''),
    thread_id   TEXT NOT NULL UNIQUE CHECK (thread_id <> '')
) WITHOUT ROWID;
