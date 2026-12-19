-- The setup record and the notification role records (docs/DATA-MODEL.md,
-- 2.5 and 2.6; 004 R-008 and R-037).

CREATE TABLE setup (
    guild_id TEXT NOT NULL UNIQUE CHECK (guild_id <> ''),
    forum_id TEXT NOT NULL UNIQUE CHECK (forum_id <> ''),
    locale   TEXT NOT NULL CHECK (locale IN ('pt-BR', 'en'))
);

CREATE UNIQUE INDEX setup_one_row ON setup ((1));

CREATE TABLE role (
    kind    TEXT NOT NULL CHECK (kind IN ('area', 'level')),
    value   TEXT NOT NULL,
    role_id TEXT NOT NULL UNIQUE CHECK (role_id <> ''),
    PRIMARY KEY (kind, value),
    CHECK (
        (kind = 'area' AND value IN (
            'backend', 'frontend', 'fullstack', 'gamedev', 'mobile', 'devops',
            'cloud', 'infra-sre', 'security', 'qa', 'low-level', 'crypto-web3',
            'architect', 'software-engineer'
        ))
        OR (kind = 'level' AND value IN (
            'intern', 'trainee', 'junior', 'mid', 'senior', 'specialist'
        ))
    )
) WITHOUT ROWID;
