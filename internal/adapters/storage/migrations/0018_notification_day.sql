-- The notification counts of each UTC day, with no user id (docs/DATA-MODEL.md, 2.14; 004 R-046).
-- members is taken when the day is closed, so a null marks a day that is still open.

CREATE TABLE notification_day (
    day       TEXT PRIMARY KEY CHECK (
        day GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'
    ),
    queued    INTEGER NOT NULL DEFAULT 0 CHECK (queued >= 0),
    delivered INTEGER NOT NULL DEFAULT 0 CHECK (delivered >= 0),
    refused   INTEGER NOT NULL DEFAULT 0 CHECK (refused >= 0),
    members   INTEGER CHECK (members IS NULL OR members >= 0)
) WITHOUT ROWID;
