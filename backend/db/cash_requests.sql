CREATE TABLE IF NOT EXISTS cash_requests (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 -- Self-reported by an anonymous submitter; not a user or project reference.
 pic_id varchar(120) NOT NULL CHECK (pic_id <> ''), requested_date date NOT NULL,
 sequence integer NOT NULL CHECK (sequence > 0), item text NOT NULL CHECK (item IN ('ATK', 'APD', 'BBM', 'DAPUR', 'AIR, LISTRIK, INTERNET, TELEPON', 'U. PIKET', 'KONSUMSI RAPAT', 'KEB. RT', 'PERBAIKAN & PEMELIHARAAN KENDARAAN', 'KEBERSIHAN', 'LEMBUR', 'LAIN-LAIN')),
 description varchar(2000) NOT NULL DEFAULT '', amount numeric(18,2) NOT NULL CHECK (amount > 0),
 attachment bytea CHECK (octet_length(attachment) BETWEEN 1 AND 2097152),
 attachment_type text NOT NULL CHECK (attachment_type IN ('','application/pdf','image/png','image/jpeg')),
 CHECK ((attachment IS NULL) = (attachment_type = ''))
);
ALTER TABLE cash_requests ADD COLUMN IF NOT EXISTS project_id integer
 CONSTRAINT cash_requests_project_fk REFERENCES finance_projects(id) ON DELETE RESTRICT;
CREATE INDEX IF NOT EXISTS cash_requests_project_idx ON cash_requests(project_id);
