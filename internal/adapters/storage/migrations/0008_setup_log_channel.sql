-- The private log channel recorded in setup (docs/DATA-MODEL.md, 2.6; 004 R-041).

ALTER TABLE setup ADD COLUMN log_channel_id TEXT CHECK (
    log_channel_id IS NULL OR log_channel_id <> ''
);

CREATE UNIQUE INDEX setup_log_channel_id ON setup (log_channel_id);
