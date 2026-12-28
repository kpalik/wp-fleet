BEGIN IMMEDIATE;
ALTER TABLE sites ADD COLUMN layout TEXT NOT NULL DEFAULT 'unknown'
 CHECK(layout IN ('unknown','classic','bedrock'));
ALTER TABLE sites ADD COLUMN uploads_path TEXT
 CHECK(uploads_path IS NULL OR (substr(uploads_path,1,1)='/' AND length(uploads_path)>1));
ALTER TABLE sites ADD COLUMN auto_backup INTEGER NOT NULL DEFAULT 0
 CHECK(auto_backup IN (0,1) AND (auto_backup=0 OR layout='classic' OR (layout='bedrock' AND uploads_path IS NOT NULL)));
ALTER TABLE sites ADD COLUMN auto_update INTEGER NOT NULL DEFAULT 0
 CHECK(auto_update IN (0,1) AND (auto_update=0 OR layout='classic'));
ALTER TABLE sites ADD COLUMN policy_version INTEGER NOT NULL DEFAULT 1 CHECK(policy_version>0);
ALTER TABLE backups ADD COLUMN scope TEXT NOT NULL DEFAULT 'full' CHECK(scope IN ('full','uploads_db','selected_db'));
ALTER TABLE backups ADD COLUMN release_ref TEXT;
ALTER TABLE jobs ADD COLUMN policy_version INTEGER CHECK(policy_version>0);
CREATE INDEX queued_site ON jobs(site_id,status,action);

-- Old jobs do not carry a decision from the new operator workflow.
INSERT INTO events(job_id,at,actor,step,outcome,code)
 SELECT id,unixepoch(),'migration','policy','skipped','REVIEW_REQUIRED' FROM jobs
 WHERE status='queued' AND action IN ('backup','update');
UPDATE jobs SET status='cancelled',finished_at=unixepoch()
 WHERE status='queued' AND action IN ('backup','update');

CREATE VIEW eligible_actions AS
 SELECT s.id AS site_id,s.host_id,s.policy_version,
 CASE s.layout WHEN 'classic' THEN 'full' ELSE 'uploads_db' END AS scope,
 s.auto_backup AS backup,s.auto_update AS maintenance
 FROM sites s JOIN hosts h ON h.id=s.host_id
 WHERE s.state='active' AND h.state='verified' AND s.layout IN ('classic','bedrock');

CREATE VIEW due_automation AS
 SELECT t.id AS schedule_id,t.site_id,e.host_id,e.policy_version,t.action,e.scope,t.next_due
 FROM schedules t JOIN eligible_actions e ON e.site_id=t.site_id
 WHERE t.enabled=1 AND t.next_due<=unixepoch()
 AND ((t.action='backup' AND e.backup=1) OR (t.action='update' AND e.maintenance=1));

CREATE TRIGGER policy_changed AFTER UPDATE OF auto_backup,auto_update,layout,uploads_path,state,path,php_path,wp_path,launcher ON sites
WHEN NEW.auto_backup<>OLD.auto_backup OR NEW.auto_update<>OLD.auto_update
 OR NEW.layout<>OLD.layout OR NEW.uploads_path IS NOT OLD.uploads_path OR NEW.state<>OLD.state
 OR NEW.path<>OLD.path OR NEW.php_path IS NOT OLD.php_path OR NEW.wp_path IS NOT OLD.wp_path OR NEW.launcher IS NOT OLD.launcher
BEGIN
 UPDATE sites SET policy_version=OLD.policy_version+1 WHERE id=NEW.id;
 INSERT INTO events(job_id,at,actor,step,outcome,code)
 SELECT id,unixepoch(),'scheduler','policy','skipped','POLICY_CHANGED' FROM jobs
 WHERE site_id=NEW.id AND status='queued' AND policy_version IS NOT NULL AND action IN ('backup','update');
 UPDATE jobs SET status='cancelled',finished_at=unixepoch()
 WHERE site_id=NEW.id AND status='queued' AND policy_version IS NOT NULL AND action IN ('backup','update');
END;

CREATE TRIGGER require_queued_automation BEFORE INSERT ON jobs
WHEN NEW.policy_version IS NOT NULL AND (NEW.status<>'queued' OR NEW.action NOT IN ('backup','update'))
BEGIN SELECT RAISE(ABORT,'invalid scheduled job'); END;

CREATE TRIGGER check_automation_start BEFORE UPDATE OF status ON jobs
WHEN NEW.status='running' AND NEW.action IN ('backup','update') AND NOT EXISTS (
 SELECT 1 FROM eligible_actions e WHERE e.site_id=NEW.site_id AND e.host_id=NEW.host_id
 AND (NEW.action='backup' OR e.scope='full')
 AND (NEW.policy_version IS NULL OR (NEW.policy_version=e.policy_version AND
 ((NEW.action='backup' AND e.backup=1) OR (NEW.action='update' AND e.maintenance=1)))))
BEGIN SELECT RAISE(ABORT,'site not eligible'); END;

CREATE TRIGGER check_update_insert BEFORE INSERT ON jobs
WHEN NEW.action='update' AND NOT EXISTS (SELECT 1 FROM sites WHERE id=NEW.site_id AND layout='classic')
BEGIN SELECT RAISE(ABORT,'updates require classic layout'); END;

CREATE TRIGGER check_automatic_change BEFORE INSERT ON changes
WHEN NOT EXISTS (
 SELECT 1 FROM jobs j JOIN backups b ON b.id=NEW.backup_id
 JOIN eligible_actions e ON e.site_id=j.site_id
 WHERE j.id=NEW.job_id AND j.status='running' AND e.scope='full' AND b.scope='full'
 AND (j.policy_version IS NULL OR (e.policy_version=j.policy_version AND e.maintenance=1
 AND b.job_id=j.id AND b.created_at>=j.started_at)))
BEGIN SELECT RAISE(ABORT,'update policy or backup mismatch'); END;
PRAGMA user_version=5;
COMMIT;
