-- The approved data model (docs/DATA-MODEL.md, decisions A, C, E and G).
-- The old job table is renamed so that its text lists can still be read
-- after the new tables exist; it is dropped at the end.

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
    contract_type   TEXT NOT NULL CHECK (contract_type IN ('employee', 'contractor', 'internship')),
    work_model      TEXT NOT NULL CHECK (work_model IN ('remote', 'hybrid', 'onsite')),
    area            TEXT NOT NULL CHECK (area IN (
        'backend', 'frontend', 'fullstack', 'gamedev', 'mobile', 'devops',
        'cloud', 'infra-sre', 'security', 'qa', 'low-level', 'crypto-web3',
        'architect', 'software-engineer'
    )),
    level           TEXT NOT NULL CHECK (level IN (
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
    state           TEXT NOT NULL CHECK (state IN ('pending', 'published')),
    thread_id       TEXT UNIQUE,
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
        (country IS NOT NULL AND remote_scope IS NULL AND remote_region IS NULL)
        OR (country IS NULL AND remote_scope IS 'worldwide' AND remote_region IS NULL)
        OR (country IS NULL AND remote_scope IS 'region' AND remote_region IS NOT NULL)
        OR (country IS NULL AND remote_scope IS 'countries' AND remote_region IS NULL)
    ),
    CHECK ((work_model = 'remote') = (country IS NULL))
);

INSERT INTO job (
    fingerprint, title, company, source_name, source_url, apply_link, summary,
    contract_type, work_model, area, level, salary_kind, salary_currency,
    salary_min, salary_max, salary_period, country, remote_scope,
    remote_region, language, published_at, state, thread_id
)
SELECT
    fingerprint, title, company, source_name, source_url, apply_link, summary,
    contract_type, work_model, area, level, salary_kind, salary_currency,
    salary_min, salary_max, salary_period, country, remote_scope,
    remote_region, language, published_at, state, thread_id
FROM job_old;

CREATE TABLE stack_language (
    fingerprint TEXT NOT NULL REFERENCES job (fingerprint) ON DELETE CASCADE ON UPDATE CASCADE,
    language    TEXT NOT NULL CHECK (language <> ''),
    PRIMARY KEY (fingerprint, language)
) WITHOUT ROWID;

CREATE INDEX stack_language_by_language ON stack_language (language);

CREATE TABLE remote_country (
    fingerprint TEXT NOT NULL REFERENCES job (fingerprint) ON DELETE CASCADE ON UPDATE CASCADE,
    country     TEXT NOT NULL CHECK (country <> ''),
    PRIMARY KEY (fingerprint, country)
) WITHOUT ROWID;

CREATE INDEX remote_country_by_country ON remote_country (country);

INSERT INTO stack_language (fingerprint, language)
WITH RECURSIVE split (fingerprint, item, rest) AS (
    SELECT fingerprint, '', stack_languages || ',' FROM job_old
    UNION ALL
    SELECT fingerprint,
           substr(rest, 1, instr(rest, ',') - 1),
           substr(rest, instr(rest, ',') + 1)
    FROM split WHERE rest <> ''
)
SELECT DISTINCT fingerprint, item FROM split WHERE item <> '';

INSERT INTO remote_country (fingerprint, country)
WITH RECURSIVE split (fingerprint, item, rest) AS (
    SELECT fingerprint, '', remote_countries || ',' FROM job_old
    UNION ALL
    SELECT fingerprint,
           substr(rest, 1, instr(rest, ',') - 1),
           substr(rest, instr(rest, ',') + 1)
    FROM split WHERE rest <> ''
)
SELECT DISTINCT fingerprint, item FROM split WHERE item <> '';

DROP TABLE job_old;

ALTER TABLE rejection RENAME TO rejection_old;

CREATE TABLE rejection (
    source_name TEXT NOT NULL,
    source_url  TEXT NOT NULL,
    reason      TEXT NOT NULL CHECK (reason <> '' AND reason NOT GLOB '*[^a-z-]*'),
    rejected_at INTEGER NOT NULL,
    PRIMARY KEY (source_name, source_url, reason)
) WITHOUT ROWID;

INSERT INTO rejection (source_name, source_url, reason, rejected_at)
SELECT source_name, source_url, reason, max(rejected_at)
FROM rejection_old
GROUP BY source_name, source_url, reason;

DROP TABLE rejection_old;
