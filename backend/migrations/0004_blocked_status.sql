-- C-6a, C-6e, C-BOT: scans that a site does not allow end with status 'blocked'.
ALTER TABLE scans DROP CONSTRAINT IF EXISTS scans_status_check;
ALTER TABLE scans ADD CONSTRAINT scans_status_check
    CHECK (status IN ('queued', 'running', 'done', 'incomplete', 'failed', 'blocked'));
