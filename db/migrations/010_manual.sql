BEGIN IMMEDIATE;
CREATE TABLE manual_runs (
 job_id INTEGER PRIMARY KEY REFERENCES jobs,
 profile TEXT NOT NULL,
 settings TEXT NOT NULL CHECK(json_valid(settings) AND json_type(settings)='object')
) STRICT;

CREATE VIEW run_settings AS
 SELECT j.id AS job_id,s.backup_profile AS profile,x.recipient,x.health_url,x.marker,x.approved,x.night
 FROM jobs j JOIN execution x ON x.site_id=j.site_id JOIN sites s ON s.id=j.site_id
 WHERE j.actor='scheduler'
 UNION ALL
 SELECT j.id,m.profile,json_extract(m.settings,'$.recipient'),json_extract(m.settings,'$.health'),
 json_extract(m.settings,'$.marker'),json_extract(m.settings,'$.approved'),0
 FROM jobs j JOIN manual_runs m ON m.job_id=j.id WHERE j.actor='operator';

DROP TRIGGER check_automation_start;
CREATE TRIGGER check_automation_start BEFORE UPDATE OF status ON jobs
WHEN NEW.status='running' AND NEW.action IN ('backup','update') AND NOT EXISTS (
 SELECT 1 FROM eligible_actions e WHERE e.site_id=NEW.site_id AND e.host_id=NEW.host_id
 AND (NEW.action='backup' OR e.scope='full')
 AND (NEW.policy_version IS NULL OR (NEW.policy_version=e.policy_version AND
 ((NEW.actor='operator' AND EXISTS (SELECT 1 FROM manual_runs m WHERE m.job_id=NEW.id))
 OR (NEW.action='backup' AND e.backup=1) OR (NEW.action='update' AND e.maintenance=1)))))
BEGIN SELECT RAISE(ABORT,'site not eligible'); END;

DROP TRIGGER check_automatic_change;
CREATE TRIGGER check_automatic_change BEFORE INSERT ON changes
WHEN NOT EXISTS (
 SELECT 1 FROM jobs j JOIN backups b ON b.id=NEW.backup_id
 JOIN eligible_actions e ON e.site_id=j.site_id
 WHERE j.id=NEW.job_id AND j.status='running' AND e.scope='full' AND b.scope='full'
 AND (j.policy_version IS NULL OR (e.policy_version=j.policy_version AND
 (e.maintenance=1 OR (j.actor='operator' AND EXISTS (SELECT 1 FROM manual_runs m WHERE m.job_id=j.id)))
 AND b.job_id=j.id AND b.created_at>=j.started_at)))
BEGIN SELECT RAISE(ABORT,'update policy or backup mismatch'); END;
PRAGMA user_version=10;
COMMIT;
