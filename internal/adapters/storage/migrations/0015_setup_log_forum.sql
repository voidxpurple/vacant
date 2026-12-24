-- The log forum replaces the log text channel (docs/DATA-MODEL.md, 2.6; 004 R-041).
-- The old channel stays in Discord; its id is dropped so that setup creates a forum.

ALTER TABLE setup ADD COLUMN log_forum_id TEXT CHECK (
    log_forum_id IS NULL OR log_forum_id <> ''
);

CREATE UNIQUE INDEX setup_log_forum_id ON setup (log_forum_id);

DROP INDEX setup_log_channel_id;

ALTER TABLE setup DROP COLUMN log_channel_id;
