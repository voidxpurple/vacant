-- The areas data, ai and dba join the catalog (003 R-002). Rebuild job, its
-- direct child tables and member_filter_area so foreign_keys(1) keeps every
-- reference. The role table is left alone: no new role is ever recorded.

ALTER TABLE member_filter_area RENAME TO member_filter_area_old;

CREATE TABLE member_filter_area (
    user_id TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    area    TEXT NOT NULL CHECK (area IN (
        'backend', 'frontend', 'fullstack', 'gamedev', 'mobile', 'devops',
        'cloud', 'infra-sre', 'security', 'qa', 'low-level', 'crypto-web3',
        'architect', 'software-engineer', 'data', 'ai', 'dba'
    )),
    PRIMARY KEY (user_id, area)
) WITHOUT ROWID;

INSERT INTO member_filter_area (user_id, area)
SELECT user_id, area FROM member_filter_area_old;

DROP TABLE member_filter_area_old;

ALTER TABLE stack_language RENAME TO stack_language_old;
ALTER TABLE remote_country RENAME TO remote_country_old;
ALTER TABLE job_framework RENAME TO job_framework_old;
ALTER TABLE pending_dm RENAME TO pending_dm_old;
ALTER TABLE job RENAME TO job_old;

CREATE TABLE job (
    fingerprint     TEXT PRIMARY KEY,
    title           TEXT NOT NULL CHECK (length(title) <= 150),
    company         TEXT NOT NULL CHECK (length(company) <= 100),
    source_name     TEXT NOT NULL CHECK (length(source_name) <= 40),
    source_url      TEXT NOT NULL CHECK (
        length(source_url) <= 300
        AND length(CAST(source_url AS BLOB)) = length(source_url)
    ),
    apply_link      TEXT NOT NULL DEFAULT '' CHECK (
        length(apply_link) <= 400
        AND length(CAST(apply_link AS BLOB)) = length(apply_link)
    ),
    summary         TEXT NOT NULL DEFAULT '' CHECK (length(summary) <= 300),
    contract_type   TEXT CHECK (contract_type IS NULL OR contract_type IN ('employee', 'contractor', 'internship')),
    work_model      TEXT CHECK (work_model IS NULL OR work_model IN ('remote', 'hybrid', 'onsite')),
    area            TEXT NOT NULL CHECK (area IN (
        'backend', 'frontend', 'fullstack', 'gamedev', 'mobile', 'devops',
        'cloud', 'infra-sre', 'security', 'qa', 'low-level', 'crypto-web3',
        'architect', 'software-engineer', 'data', 'ai', 'dba'
    )),
    level           TEXT CHECK (level IS NULL OR level IN (
        'intern', 'trainee', 'junior', 'mid', 'senior', 'specialist'
    )),
    salary_kind     TEXT NOT NULL CHECK (salary_kind IN ('fixed', 'range', 'none')),
    salary_currency TEXT,
    salary_min      INTEGER CHECK (salary_min > 0),
    salary_max      INTEGER CHECK (salary_max > 0),
    salary_period   TEXT CHECK (salary_period IN ('hour', 'month', 'year')),
    country         TEXT,
    remote_scope    TEXT CHECK (remote_scope IN ('worldwide', 'region', 'countries')),
    remote_region   TEXT CHECK (remote_region IN ('latam')),
    language        TEXT NOT NULL,
    published_at    INTEGER NOT NULL,
    expires_at      INTEGER,
    state           TEXT NOT NULL CHECK (state IN ('pending', 'published', 'listed')),
    thread_id       TEXT UNIQUE,
    missed_runs     INTEGER NOT NULL DEFAULT 0 CHECK (missed_runs >= 0),
    gone_at         INTEGER,
    action_state    TEXT CHECK (
        (action_state IS NULL OR action_state IN ('pending', 'done', 'given-up'))
        AND ((action_state IS NOT NULL) = (gone_at IS NOT NULL AND thread_id IS NOT NULL))
    ),
    action_attempts INTEGER NOT NULL DEFAULT 0 CHECK (action_attempts BETWEEN 0 AND 5),
    action_steps    INTEGER NOT NULL DEFAULT 0 CHECK (action_steps BETWEEN 0 AND 3),
    CHECK ((state = 'published') = (thread_id IS NOT NULL)),
    CHECK (
        (salary_kind = 'none'
            AND salary_currency IS NULL AND salary_min IS NULL
            AND salary_max IS NULL AND salary_period IS NULL)
        OR (salary_kind = 'fixed'
            AND salary_currency IS NOT NULL AND salary_period IS NOT NULL
            AND salary_min IS NOT NULL AND salary_max IS NOT NULL
            AND salary_max = salary_min)
        OR (salary_kind = 'range'
            AND salary_currency IS NOT NULL AND salary_period IS NOT NULL
            AND salary_min IS NOT NULL AND salary_max IS NOT NULL
            AND salary_max > salary_min)
    ),
    CHECK (
        (country IS NULL AND remote_scope IS NULL AND remote_region IS NULL)
        OR (country IS NOT NULL AND remote_scope IS NULL AND remote_region IS NULL)
        OR (country IS NULL AND remote_scope IS 'worldwide' AND remote_region IS NULL)
        OR (country IS NULL AND remote_scope IS 'region' AND remote_region IS NOT NULL)
        OR (country IS NULL AND remote_scope IS 'countries' AND remote_region IS NULL)
    ),
    CHECK (
        (country IS NULL OR work_model IS NOT 'remote')
        AND (remote_scope IS NULL OR work_model IS 'remote')
    )
);

INSERT INTO job (
    fingerprint, title, company, source_name, source_url, apply_link, summary,
    contract_type, work_model, area, level, salary_kind, salary_currency,
    salary_min, salary_max, salary_period, country, remote_scope,
    remote_region, language, published_at, expires_at, state, thread_id,
    missed_runs, gone_at, action_state, action_attempts, action_steps
)
SELECT
    fingerprint, title, company, source_name, source_url, apply_link, summary,
    contract_type, work_model, area, level, salary_kind, salary_currency,
    salary_min, salary_max, salary_period, country, remote_scope,
    remote_region, language, published_at, expires_at, state, thread_id,
    missed_runs, gone_at, action_state, action_attempts, action_steps
FROM job_old;

CREATE TABLE stack_language (
    fingerprint TEXT NOT NULL REFERENCES job (fingerprint) ON DELETE CASCADE ON UPDATE CASCADE,
    language    TEXT NOT NULL CHECK (language <> ''),
    PRIMARY KEY (fingerprint, language)
) WITHOUT ROWID;

INSERT INTO stack_language (fingerprint, language)
SELECT fingerprint, language FROM stack_language_old;

CREATE TABLE remote_country (
    fingerprint TEXT NOT NULL REFERENCES job (fingerprint) ON DELETE CASCADE ON UPDATE CASCADE,
    country     TEXT NOT NULL CHECK (country <> ''),
    PRIMARY KEY (fingerprint, country)
) WITHOUT ROWID;

INSERT INTO remote_country (fingerprint, country)
SELECT fingerprint, country FROM remote_country_old;

CREATE TABLE job_framework (
    fingerprint TEXT NOT NULL REFERENCES job (fingerprint) ON DELETE CASCADE ON UPDATE CASCADE,
    framework   TEXT NOT NULL CHECK (framework IN ('Nest.js')),
    PRIMARY KEY (fingerprint, framework)
) WITHOUT ROWID;

INSERT INTO job_framework (fingerprint, framework)
SELECT fingerprint, framework FROM job_framework_old;

CREATE TABLE pending_dm (
    user_id     TEXT NOT NULL REFERENCES member_filter (user_id) ON DELETE CASCADE ON UPDATE CASCADE,
    fingerprint TEXT NOT NULL REFERENCES job (fingerprint) ON DELETE CASCADE ON UPDATE CASCADE,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (user_id, fingerprint)
) WITHOUT ROWID;

INSERT INTO pending_dm (user_id, fingerprint, created_at)
SELECT user_id, fingerprint, created_at FROM pending_dm_old;

DROP TABLE pending_dm_old;
DROP TABLE job_framework_old;
DROP TABLE remote_country_old;
DROP TABLE stack_language_old;
DROP TABLE job_old;

CREATE INDEX job_open_by_source ON job (source_name) WHERE gone_at IS NULL;

CREATE INDEX job_gone_actions ON job (source_name) WHERE action_state = 'pending';

CREATE INDEX job_search_published_open
    ON job (published_at DESC, fingerprint ASC)
    WHERE state IN ('published', 'listed') AND gone_at IS NULL;

CREATE INDEX job_search_area
    ON job (area, published_at DESC)
    WHERE state IN ('published', 'listed') AND gone_at IS NULL;

CREATE INDEX job_search_level
    ON job (level, published_at DESC)
    WHERE state IN ('published', 'listed') AND gone_at IS NULL;

CREATE INDEX job_search_work_model
    ON job (work_model, published_at DESC)
    WHERE state IN ('published', 'listed') AND gone_at IS NULL;

CREATE INDEX job_search_contract_type
    ON job (contract_type, published_at DESC)
    WHERE state IN ('published', 'listed') AND gone_at IS NULL;

CREATE INDEX job_search_salary
    ON job (salary_currency, salary_period, salary_max)
    WHERE state IN ('published', 'listed') AND gone_at IS NULL AND salary_kind <> 'none';

CREATE INDEX job_search_country
    ON job (country)
    WHERE state IN ('published', 'listed') AND gone_at IS NULL AND country IS NOT NULL;

CREATE INDEX job_search_remote_scope
    ON job (remote_scope, remote_region)
    WHERE state IN ('published', 'listed') AND gone_at IS NULL AND remote_scope IS NOT NULL;

CREATE INDEX stack_language_by_language ON stack_language (language);

CREATE INDEX remote_country_by_country ON remote_country (country);

CREATE INDEX pending_dm_by_created_at ON pending_dm (created_at);
