-- The gone group of the job table (docs/DATA-MODEL.md, 2.1; 005 R-039 and
-- 004 R-040). A row that exists is open, with no misses and no action.

ALTER TABLE job ADD COLUMN missed_runs INTEGER NOT NULL DEFAULT 0 CHECK (missed_runs >= 0);

ALTER TABLE job ADD COLUMN gone_at INTEGER;

ALTER TABLE job ADD COLUMN action_state TEXT CHECK (
    (action_state IS NULL OR action_state IN ('pending', 'done', 'given-up'))
    AND ((action_state IS NOT NULL) = (gone_at IS NOT NULL AND thread_id IS NOT NULL))
);

ALTER TABLE job ADD COLUMN action_attempts INTEGER NOT NULL DEFAULT 0 CHECK (
    action_attempts BETWEEN 0 AND 5
);

ALTER TABLE job ADD COLUMN action_steps INTEGER NOT NULL DEFAULT 0 CHECK (
    action_steps BETWEEN 0 AND 3
);

CREATE INDEX job_open_by_source ON job (source_name) WHERE gone_at IS NULL;

CREATE INDEX job_gone_actions ON job (source_name) WHERE action_state = 'pending';
