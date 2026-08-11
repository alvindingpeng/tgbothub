ALTER TABLE workspace_members DROP COLUMN IF EXISTS can_publish;
ALTER TABLE workspace_members DROP COLUMN IF EXISTS can_edit;
DROP TABLE IF EXISTS workspace_notifications;
DROP TABLE IF EXISTS automation_draft_locks;
ALTER TABLE automation_approvals DROP COLUMN IF EXISTS submission_count;
ALTER TABLE automation_approvals DROP COLUMN IF EXISTS rejection_reason;
ALTER TABLE automation_comments DROP COLUMN IF EXISTS node_id;
