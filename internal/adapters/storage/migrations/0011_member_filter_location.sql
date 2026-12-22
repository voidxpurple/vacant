-- Notification location filter child table (docs/DATA-MODEL.md, 2.9; 004 R-037).

CREATE TABLE member_filter_location (
    user_id  TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    location TEXT NOT NULL CHECK (location IN ('brazil', 'international')),
    PRIMARY KEY (user_id, location)
) WITHOUT ROWID;
