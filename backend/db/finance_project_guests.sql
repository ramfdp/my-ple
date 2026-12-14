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

CREATE TABLE IF NOT EXISTS finance_guest_credentials (
    token_hash text PRIMARY KEY,
    project_id integer NOT NULL,
    email text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('link','session')),
    FOREIGN KEY (project_id,email) REFERENCES finance_project_guests(project_id,email) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS finance_guest_credentials_member ON finance_guest_credentials(project_id,email);

-- Carry forward only credentials still valid under the previous policy.
INSERT INTO finance_guest_credentials(token_hash,project_id,email,kind)
SELECT link_hash,project_id,email,'link' FROM finance_project_guests WHERE link_expires > now() AND link_hash IS NOT NULL
UNION ALL
SELECT session_hash,project_id,email,'session' FROM finance_project_guests WHERE session_expires > now() AND session_hash IS NOT NULL
ON CONFLICT DO NOTHING;
UPDATE finance_project_guests SET link_hash=NULL,link_expires=NULL,session_hash=NULL,session_expires=NULL
WHERE link_hash IS NOT NULL OR session_hash IS NOT NULL;
-- Snapshot names at invitation time; the high-water mark survives revocation.
ALTER TABLE finance_projects ADD COLUMN IF NOT EXISTS guest_counter bigint NOT NULL DEFAULT 0;
ALTER TABLE finance_project_guests ADD COLUMN IF NOT EXISTS guest_name text;
ALTER TABLE finance_project_guests ADD COLUMN IF NOT EXISTS pic_code text;
-- Earlier invitations stored the numeric code only in the generated guest name.
UPDATE finance_project_guests SET pic_code=split_part(guest_name,'_',1)
WHERE pic_code IS NULL AND guest_name ~ '^[0-9]+_.+_[0-9]+$';
