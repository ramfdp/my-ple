CREATE TABLE IF NOT EXISTS finance_project_entries (
    id SERIAL PRIMARY KEY,
    project_id INTEGER NOT NULL CONSTRAINT finance_project_entries_project_fk REFERENCES finance_projects(id) ON DELETE RESTRICT,
    kind TEXT NOT NULL CHECK (kind IN ('in', 'out', 'request')),
    pic_id VARCHAR(120) NOT NULL,
    entry_date DATE NOT NULL,
    sequence INTEGER NOT NULL CHECK (sequence > 0),
    item VARCHAR(100) NOT NULL,
    description VARCHAR(2000) NOT NULL,
    amount NUMERIC(18,2) NOT NULL CHECK (amount > 0 AND amount <> 'NaN'::numeric),
    attachment BYTEA,
    attachment_type TEXT,
    CHECK (kind <> 'request' OR (btrim(pic_id) <> '' AND btrim(item) <> '')),
    CHECK (kind = 'request' OR (btrim(description) <> '' AND attachment IS NOT NULL)),
    CHECK ((attachment IS NULL AND attachment_type IS NULL) OR
           (attachment IS NOT NULL AND octet_length(attachment) BETWEEN 1 AND 2097152 AND
            attachment_type IS NOT NULL AND attachment_type IN ('application/pdf', 'image/png', 'image/jpeg')))
);

CREATE INDEX IF NOT EXISTS finance_project_entries_project_order_idx
    ON finance_project_entries (project_id, entry_date DESC, sequence DESC, id DESC);

ALTER TABLE finance_project_entries ADD COLUMN IF NOT EXISTS revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0);
