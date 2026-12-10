CREATE TABLE IF NOT EXISTS finance_projects (
    id SERIAL PRIMARY KEY,
    name VARCHAR(120) NOT NULL CHECK (btrim(name) <> ''),
    image TEXT NOT NULL DEFAULT ''
);
