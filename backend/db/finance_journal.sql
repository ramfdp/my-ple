CREATE TABLE IF NOT EXISTS finance_journal (
    id BIGSERIAL PRIMARY KEY,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
    unique_id TEXT NOT NULL CHECK (btrim(unique_id) <> ''),
    entry_date DATE NOT NULL CHECK (entry_date BETWEEN DATE '0001-01-01' AND DATE '9999-12-31'),
    project_id INTEGER NOT NULL,
    category TEXT NOT NULL,
    sub_category TEXT NOT NULL DEFAULT '',
    amount NUMERIC(18,2) NOT NULL CHECK (amount > 0 AND amount <> 'NaN'::numeric),
    description TEXT NOT NULL DEFAULT '',
    CONSTRAINT finance_journal_unique_id_key UNIQUE (unique_id),
    CONSTRAINT finance_journal_project_fk FOREIGN KEY (project_id) REFERENCES finance_projects(id) ON DELETE RESTRICT,
    CONSTRAINT finance_journal_category_check CHECK (
        (category = 'TEAM' AND sub_category = 'A') OR
        (category IN ('OPS DKH + TIM BANDUNG', 'IJAZAH & SKA') AND sub_category = '')
    )
);

ALTER TABLE finance_journal ADD COLUMN IF NOT EXISTS pic_id text NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS finance_journal_project_idx ON finance_journal (project_id);
