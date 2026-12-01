-- Reuse divisions as workspace identities and account roles as membership.
CREATE OR REPLACE VIEW workspace_members AS
SELECT u.id AS user_id,d.id AS division_id,u.name,u.avatar_url
FROM users u JOIN roles r ON r.id=u.role_id
JOIN divisions d ON d.name=CASE r.name WHEN 'Finance' THEN 'Keuangan' WHEN 'IT' THEN 'AI Dev' ELSE r.name END
WHERE u.is_active;

CREATE OR REPLACE VIEW workspace_access AS
SELECT u.id AS user_id,d.id AS division_id,r.name IN ('Admin','Management') AS can_manage
FROM users u JOIN roles r ON r.id=u.role_id CROSS JOIN divisions d
WHERE u.is_active AND (r.name IN ('Admin','Management') OR EXISTS(SELECT 1 FROM workspace_members m WHERE m.user_id=u.id AND m.division_id=d.id));

CREATE TABLE IF NOT EXISTS work_items (
 id UUID PRIMARY KEY, division_id INTEGER NOT NULL REFERENCES divisions(id),
 job_id INTEGER REFERENCES jobs(id), title VARCHAR(200) NOT NULL CHECK(btrim(title)<>''),
 description VARCHAR(10000) NOT NULL DEFAULT '', related_url VARCHAR(2000) NOT NULL DEFAULT '',
 start_date DATE, due_date DATE,
 status TEXT NOT NULL DEFAULT 'TODO' CHECK(status IN ('TODO','IN_PROGRESS','NEED_REVISION','REVISION','DONE')),
 priority TEXT NOT NULL DEFAULT 'MEDIUM' CHECK(priority IN ('LOW','MEDIUM','HIGH','URGENT')),
 created_by UUID NOT NULL REFERENCES users(id), created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), version INTEGER NOT NULL DEFAULT 1,
 archived_at TIMESTAMPTZ, CHECK(due_date>=start_date)
);
ALTER TABLE work_items DROP CONSTRAINT IF EXISTS work_items_status_check;
ALTER TABLE work_items ADD CONSTRAINT work_items_status_check CHECK(status IN ('TODO','IN_PROGRESS','NEED_REVISION','REVISION','DONE'));
CREATE INDEX IF NOT EXISTS work_items_workspace_status ON work_items(division_id,status) WHERE archived_at IS NULL;
CREATE INDEX IF NOT EXISTS work_items_workspace_due ON work_items(division_id,due_date) WHERE archived_at IS NULL;
CREATE INDEX IF NOT EXISTS work_items_job ON work_items(job_id);
CREATE INDEX IF NOT EXISTS work_items_creator ON work_items(created_by);
CREATE TABLE IF NOT EXISTS work_item_assignees (
 work_item_id UUID NOT NULL REFERENCES work_items(id) ON DELETE CASCADE,
 user_id UUID NOT NULL REFERENCES users(id), assigned_by UUID NOT NULL REFERENCES users(id),
 assigned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), PRIMARY KEY(work_item_id,user_id)
);
CREATE INDEX IF NOT EXISTS work_assignees_user ON work_item_assignees(user_id,work_item_id);
CREATE TABLE IF NOT EXISTS work_item_comments (
 id UUID PRIMARY KEY, work_item_id UUID NOT NULL REFERENCES work_items(id),
 user_id UUID NOT NULL REFERENCES users(id), content VARCHAR(4000) NOT NULL CHECK(btrim(content)<>''),
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS work_comment_reactions (
 comment_id UUID NOT NULL REFERENCES work_item_comments(id) ON DELETE CASCADE,
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 reaction TEXT NOT NULL,
 PRIMARY KEY(comment_id,user_id)
);
DO $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='work_comment_reactions'::regclass AND conname='work_comment_reactions_kind_check') THEN
  ALTER TABLE work_comment_reactions DROP CONSTRAINT IF EXISTS work_comment_reactions_reaction_check,
   ADD CONSTRAINT work_comment_reactions_kind_check CHECK (reaction IN ('like','highFive','foldedHands','magnifyingGlass','writingHand'));
 END IF;
END $$;
CREATE INDEX IF NOT EXISTS work_comments_task ON work_item_comments(work_item_id,created_at);
CREATE TABLE IF NOT EXISTS work_item_activity (
 id UUID PRIMARY KEY, work_item_id UUID NOT NULL REFERENCES work_items(id),
 actor_user_id UUID NOT NULL REFERENCES users(id), action TEXT NOT NULL, field_name TEXT NOT NULL DEFAULT '',
 old_value JSONB, new_value JSONB, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS work_activity_task ON work_item_activity(work_item_id,created_at);
CREATE TABLE IF NOT EXISTS workspace_pages (
 id UUID PRIMARY KEY, division_id INTEGER NOT NULL REFERENCES divisions(id),
 parent_id UUID REFERENCES workspace_pages(id), title VARCHAR(200) NOT NULL CHECK(btrim(title)<>''),
 content JSONB NOT NULL DEFAULT '[]', visibility TEXT NOT NULL CHECK(visibility IN ('PERSONAL','DIVISION')),
 created_by UUID NOT NULL REFERENCES users(id), created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), version INTEGER NOT NULL DEFAULT 1,
 CHECK(parent_id<>id), CHECK(jsonb_typeof(content)='array')
);
ALTER TABLE workspace_pages DROP CONSTRAINT IF EXISTS workspace_pages_visibility_check;
ALTER TABLE workspace_pages ADD CONSTRAINT workspace_pages_visibility_check CHECK(visibility IN ('PERSONAL','DIVISION','PUBLIC'));
CREATE INDEX IF NOT EXISTS workspace_pages_division ON workspace_pages(division_id,visibility,created_by);
CREATE INDEX IF NOT EXISTS workspace_pages_parent ON workspace_pages(parent_id);

-- Keep workspace history when its author account is deleted.
ALTER TABLE work_items ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE work_items DROP CONSTRAINT IF EXISTS work_items_created_by_fkey;
ALTER TABLE work_items ADD CONSTRAINT work_items_created_by_fkey FOREIGN KEY(created_by) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE work_item_assignees DROP CONSTRAINT IF EXISTS work_item_assignees_user_id_fkey;
ALTER TABLE work_item_assignees ADD CONSTRAINT work_item_assignees_user_id_fkey FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE work_item_assignees ALTER COLUMN assigned_by DROP NOT NULL;
ALTER TABLE work_item_assignees DROP CONSTRAINT IF EXISTS work_item_assignees_assigned_by_fkey;
ALTER TABLE work_item_assignees ADD CONSTRAINT work_item_assignees_assigned_by_fkey FOREIGN KEY(assigned_by) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE work_item_comments ALTER COLUMN user_id DROP NOT NULL;
ALTER TABLE work_item_comments DROP CONSTRAINT IF EXISTS work_item_comments_user_id_fkey;
ALTER TABLE work_item_comments ADD CONSTRAINT work_item_comments_user_id_fkey FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE work_item_activity ALTER COLUMN actor_user_id DROP NOT NULL;
ALTER TABLE work_item_activity DROP CONSTRAINT IF EXISTS work_item_activity_actor_user_id_fkey;
ALTER TABLE work_item_activity ADD CONSTRAINT work_item_activity_actor_user_id_fkey FOREIGN KEY(actor_user_id) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE workspace_pages ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE workspace_pages DROP CONSTRAINT IF EXISTS workspace_pages_created_by_fkey;
ALTER TABLE workspace_pages ADD CONSTRAINT workspace_pages_created_by_fkey FOREIGN KEY(created_by) REFERENCES users(id) ON DELETE SET NULL;

-- Preserve the existing broadcast notification model for Zoom; new events are private.
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS workspace_division_id INTEGER REFERENCES divisions(id);
CREATE TABLE IF NOT EXISTS notification_recipients (
 notification_id UUID NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE, PRIMARY KEY(notification_id,user_id)
);
CREATE INDEX IF NOT EXISTS notification_recipients_user ON notification_recipients(user_id,notification_id);

-- Extend the existing outbox and worker; retain Zoom columns/uniqueness as-is.
ALTER TABLE zoom_booking_email_deliveries ALTER COLUMN booking_id DROP NOT NULL;
ALTER TABLE zoom_booking_email_deliveries ADD COLUMN IF NOT EXISTS notification_type TEXT NOT NULL DEFAULT 'zoom_booking';
ALTER TABLE zoom_booking_email_deliveries ADD COLUMN IF NOT EXISTS work_item_id UUID REFERENCES work_items(id);
ALTER TABLE zoom_booking_email_deliveries ADD COLUMN IF NOT EXISTS recipient_user_id UUID REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE zoom_booking_email_deliveries ADD COLUMN IF NOT EXISTS assignment_version INTEGER;
CREATE UNIQUE INDEX IF NOT EXISTS work_assignment_email_event ON zoom_booking_email_deliveries(work_item_id,recipient_user_id,assignment_version);

ALTER TABLE work_items ADD COLUMN IF NOT EXISTS creation_request_id UUID;
CREATE UNIQUE INDEX IF NOT EXISTS work_item_creation_request ON work_items(created_by,creation_request_id);

CREATE OR REPLACE FUNCTION notification_visible(notification UUID, viewer UUID) RETURNS BOOLEAN
LANGUAGE SQL STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM notifications n JOIN users u ON u.id=viewer JOIN roles r ON r.id=u.role_id
 WHERE n.id=notification AND u.is_active AND (n.actor_user_id<>viewer OR n.type='work_item_assigned') AND (
 (n.type='zoom_booking_created' AND n.workspace_division_id IS NULL) OR
 (n.workspace_division_id IS NOT NULL AND EXISTS(SELECT 1 FROM notification_recipients nr WHERE nr.notification_id=n.id AND nr.user_id=viewer)
 AND EXISTS(SELECT 1 FROM workspace_access a WHERE a.user_id=viewer AND a.division_id=n.workspace_division_id))))
$$;

CREATE OR REPLACE FUNCTION validate_workspace_job() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.job_id IS NOT NULL THEN
  UPDATE jobs SET used_at=COALESCE(used_at,NOW()) WHERE id=NEW.job_id AND division_id=NEW.division_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'Invalid workspace job' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER work_item_job_context BEFORE INSERT OR UPDATE OF job_id,division_id ON work_items
FOR EACH ROW EXECUTE FUNCTION validate_workspace_job();
