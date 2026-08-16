-- 000059 — team_task_attachments.created_by_agent_id is audit metadata.
-- Deleting an agent should not fail just because it previously uploaded an attachment.

ALTER TABLE team_task_attachments
    DROP CONSTRAINT IF EXISTS team_task_attachments_created_by_agent_id_fkey;

ALTER TABLE team_task_attachments
    ADD CONSTRAINT team_task_attachments_created_by_agent_id_fkey
    FOREIGN KEY (created_by_agent_id) REFERENCES agents(id) ON DELETE SET NULL;
