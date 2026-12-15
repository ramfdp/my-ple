CREATE TABLE IF NOT EXISTS finance_inventory (
    id SERIAL PRIMARY KEY,
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
    project_id INTEGER NOT NULL CONSTRAINT finance_inventory_project_fk REFERENCES finance_projects(id) ON DELETE RESTRICT,
    pic_id VARCHAR(120) NOT NULL CHECK (btrim(pic_id) <> ''),
    name VARCHAR(200) NOT NULL CHECK (btrim(name) <> ''),
    category TEXT NOT NULL CHECK (category IN ('Elektronik', 'Alat Ukur', 'ATK', 'APD', 'Alat Dapur', 'Lainnya', 'Peralatan Kantor', 'Kendaraan')),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    serial_number VARCHAR(120) NOT NULL DEFAULT '' CHECK (serial_number !~ '[^0-9]'),
    description VARCHAR(2000) NOT NULL DEFAULT '',
    photo BYTEA NOT NULL CHECK (octet_length(photo) BETWEEN 1 AND 1048576),
    photo_type TEXT NOT NULL CHECK (photo_type IN ('image/jpeg', 'image/png', 'image/webp'))
);
ALTER TABLE finance_inventory ADD COLUMN IF NOT EXISTS thumbnail BYTEA;

CREATE INDEX IF NOT EXISTS finance_inventory_project_idx ON finance_inventory (project_id);
