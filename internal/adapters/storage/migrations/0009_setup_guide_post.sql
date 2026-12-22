-- The pinned guide post recorded in setup (docs/DATA-MODEL.md, 2.6; 004 R-042).

ALTER TABLE setup ADD COLUMN guide_thread_id TEXT CHECK (
    guide_thread_id IS NULL OR guide_thread_id <> ''
);

ALTER TABLE setup ADD COLUMN guide_text_hash TEXT CHECK (
    guide_text_hash IS NULL OR guide_text_hash <> ''
);

CREATE UNIQUE INDEX setup_guide_thread_id ON setup (guide_thread_id);
