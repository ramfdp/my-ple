CREATE TABLE IF NOT EXISTS finance_project_guests (
    project_id integer NOT NULL REFERENCES finance_projects(id) ON DELETE CASCADE,
    email text NOT NULL,
    link_hash text,
    link_expires timestamptz,
    last_sent timestamptz,
    accepted boolean NOT NULL DEFAULT false,
    session_hash text,
    session_expires timestamptz,
    PRIMARY KEY (project_id, email)
);
CREATE UNIQUE INDEX IF NOT EXISTS finance_guest_session ON finance_project_guests(session_hash) WHERE session_hash IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS finance_guest_link ON finance_project_guests(link_hash) WHERE link_hash IS NOT NULL;
