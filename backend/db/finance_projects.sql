CREATE TABLE IF NOT EXISTS finance_projects (
    id SERIAL PRIMARY KEY,
    name VARCHAR(120) NOT NULL CHECK (btrim(name) <> ''),
    image TEXT NOT NULL DEFAULT ''
);

ALTER TABLE finance_projects ADD COLUMN IF NOT EXISTS code VARCHAR(120) NOT NULL DEFAULT ''
    CHECK (code !~ '[^0-9]');
CREATE UNIQUE INDEX IF NOT EXISTS finance_projects_code_unique ON finance_projects(code) WHERE code <> '';
