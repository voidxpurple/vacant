-- The sources a member muted (docs/DATA-MODEL.md, 2.9; 004 R-037).
-- source_name has no catalog here: the source list belongs to the bot (decision F).

CREATE TABLE member_filter_muted_source (
    user_id     TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    source_name TEXT NOT NULL CHECK (source_name <> ''),
    PRIMARY KEY (user_id, source_name)
) WITHOUT ROWID;
