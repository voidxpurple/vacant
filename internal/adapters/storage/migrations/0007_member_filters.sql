-- Member notification filters and pending DM delivery queue (docs/DATA-MODEL.md,
-- 2.8 to 2.10; 004 R-037).

CREATE TABLE member_filter (
    user_id          TEXT PRIMARY KEY CHECK (user_id <> ''),
    include_no_stack INTEGER NOT NULL DEFAULT 1 CHECK (include_no_stack IN (0, 1))
) WITHOUT ROWID;

CREATE TABLE member_filter_stack (
    user_id  TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    language TEXT NOT NULL CHECK (language <> ''),
    PRIMARY KEY (user_id, language)
) WITHOUT ROWID;

CREATE TABLE member_filter_area (
    user_id TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    area    TEXT NOT NULL CHECK (area IN (
        'backend', 'frontend', 'fullstack', 'gamedev', 'mobile', 'devops',
        'cloud', 'infra-sre', 'security', 'qa', 'low-level', 'crypto-web3',
        'architect', 'software-engineer'
    )),
    PRIMARY KEY (user_id, area)
) WITHOUT ROWID;

CREATE TABLE member_filter_level (
    user_id TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    level   TEXT NOT NULL CHECK (level IN (
        'intern', 'trainee', 'junior', 'mid', 'senior', 'specialist'
    )),
    PRIMARY KEY (user_id, level)
) WITHOUT ROWID;

CREATE TABLE member_filter_work_model (
    user_id    TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    work_model TEXT NOT NULL CHECK (work_model IN ('remote', 'hybrid', 'onsite')),
    PRIMARY KEY (user_id, work_model)
) WITHOUT ROWID;

CREATE TABLE member_filter_contract_type (
    user_id       TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    contract_type TEXT NOT NULL CHECK (contract_type IN ('employee', 'contractor', 'internship')),
    PRIMARY KEY (user_id, contract_type)
) WITHOUT ROWID;

CREATE TABLE pending_dm (
    user_id     TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    fingerprint TEXT NOT NULL REFERENCES job (fingerprint) ON DELETE CASCADE ON UPDATE CASCADE,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (user_id, fingerprint)
) WITHOUT ROWID;

CREATE INDEX pending_dm_by_created_at ON pending_dm (created_at);
