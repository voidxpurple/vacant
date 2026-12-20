-- Search indexes for open published jobs (specs/006-search-jobs/spec.md, R-014).
-- All search queries filter on state = 'published' and gone_at IS NULL, so
-- partial indexes omit pending and gone rows.

CREATE INDEX job_search_published_open
    ON job (published_at DESC, fingerprint ASC)
    WHERE state = 'published' AND gone_at IS NULL;

CREATE INDEX job_search_area
    ON job (area, published_at DESC)
    WHERE state = 'published' AND gone_at IS NULL;

CREATE INDEX job_search_level
    ON job (level, published_at DESC)
    WHERE state = 'published' AND gone_at IS NULL;

CREATE INDEX job_search_work_model
    ON job (work_model, published_at DESC)
    WHERE state = 'published' AND gone_at IS NULL;

CREATE INDEX job_search_contract_type
    ON job (contract_type, published_at DESC)
    WHERE state = 'published' AND gone_at IS NULL;

CREATE INDEX job_search_salary
    ON job (salary_currency, salary_period, salary_max)
    WHERE state = 'published' AND gone_at IS NULL AND salary_kind <> 'none';

CREATE INDEX job_search_country
    ON job (country)
    WHERE state = 'published' AND gone_at IS NULL AND country IS NOT NULL;

CREATE INDEX job_search_remote_scope
    ON job (remote_scope, remote_region)
    WHERE state = 'published' AND gone_at IS NULL AND remote_scope IS NOT NULL;
