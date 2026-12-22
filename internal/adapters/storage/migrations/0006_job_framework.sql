-- Frameworks detected on a job (docs/DATA-MODEL.md, 2.7; 005 R-010,
-- 003 R-006). Used to re-evaluate the language policy of a pending job.

CREATE TABLE job_framework (
    fingerprint TEXT NOT NULL REFERENCES job (fingerprint) ON DELETE CASCADE ON UPDATE CASCADE,
    framework   TEXT NOT NULL CHECK (framework IN ('Nest.js')),
    PRIMARY KEY (fingerprint, framework)
) WITHOUT ROWID;
