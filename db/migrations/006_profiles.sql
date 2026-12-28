BEGIN IMMEDIATE;
ALTER TABLE sites ADD COLUMN backup_profile TEXT NOT NULL DEFAULT 'auto';
ALTER TABLE backups ADD COLUMN profile_name TEXT NOT NULL DEFAULT 'legacy';
ALTER TABLE backups ADD COLUMN paths_json TEXT CHECK(paths_json IS NULL OR (json_valid(paths_json) AND json_type(paths_json)='array'));
DROP VIEW due_automation;
CREATE VIEW due_automation AS
 SELECT t.id AS schedule_id,t.site_id,e.host_id,e.policy_version,t.action,
 CASE WHEN t.action='update' THEN 'full'
 WHEN e.scope='uploads_db' OR s.backup_profile='uploads' THEN 'uploads_db'
 WHEN s.backup_profile IN ('auto','full') THEN 'full' ELSE 'selected_db' END AS scope,
 t.next_due,CASE WHEN t.action='update' THEN 'full' ELSE s.backup_profile END AS profile
 FROM schedules t JOIN eligible_actions e ON e.site_id=t.site_id JOIN sites s ON s.id=e.site_id
 WHERE t.enabled=1 AND t.next_due<=unixepoch()
 AND ((t.action='backup' AND e.backup=1) OR (t.action='update' AND e.maintenance=1));
CREATE TRIGGER backup_profile_change AFTER UPDATE OF backup_profile ON sites
WHEN NEW.backup_profile<>OLD.backup_profile
BEGIN
 UPDATE sites SET policy_version=OLD.policy_version+1 WHERE id=NEW.id;
 INSERT INTO events(job_id,at,actor,step,outcome,code)
 SELECT id,unixepoch(),'scheduler','profile','skipped','PROFILE_CHANGED' FROM jobs
 WHERE site_id=NEW.id AND status='queued' AND policy_version IS NOT NULL AND action IN ('backup','update');
 UPDATE jobs SET status='cancelled',finished_at=unixepoch()
 WHERE site_id=NEW.id AND status='queued' AND policy_version IS NOT NULL AND action IN ('backup','update');
END;
PRAGMA user_version=6;
COMMIT;
