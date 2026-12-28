BEGIN IMMEDIATE;
CREATE TABLE site_details (
 site_id INTEGER PRIMARY KEY REFERENCES sites,
 home TEXT NOT NULL, siteurl TEXT NOT NULL, title TEXT NOT NULL,
 admin_email TEXT NOT NULL,
 admins TEXT NOT NULL CHECK(json_valid(admins) AND json_type(admins)='array'),
 collected_at INTEGER NOT NULL
) STRICT;
ALTER TABLE sites ADD COLUMN backup_hours INTEGER NOT NULL DEFAULT 24 CHECK(backup_hours IN (24,48));
ALTER TABLE schedules ADD COLUMN interval_hours INTEGER CHECK(interval_hours IN (4,24,48));

-- Fixed intervals run relative to next_due. They are independent of month boundaries and DST.
CREATE TRIGGER apply_intervals AFTER UPDATE OF auto_backup,auto_update,backup_hours ON sites
BEGIN
 INSERT INTO schedules(site_id,action,cron_utc,next_due,enabled,interval_hours)
 VALUES(NEW.id,'backup','',unixepoch(),NEW.auto_backup,NEW.backup_hours),
       (NEW.id,'update','',unixepoch(),NEW.auto_update,4)
 ON CONFLICT(site_id,action) DO UPDATE SET
 next_due=CASE WHEN schedules.enabled=0 OR schedules.interval_hours IS NOT excluded.interval_hours THEN excluded.next_due ELSE schedules.next_due END,
 enabled=excluded.enabled,cron_utc='',interval_hours=excluded.interval_hours;
END;
CREATE TRIGGER refresh_interval AFTER UPDATE OF backup_hours ON sites WHEN NEW.backup_hours<>OLD.backup_hours
BEGIN
 UPDATE sites SET policy_version=OLD.policy_version+1 WHERE id=NEW.id;
 INSERT INTO events(job_id,at,actor,step,outcome,code)
 SELECT id,unixepoch(),'scheduler','interval','skipped','INTERVAL_CHANGED' FROM jobs
 WHERE site_id=NEW.id AND status='queued' AND policy_version IS NOT NULL AND action IN ('backup','update');
 UPDATE jobs SET status='cancelled',finished_at=unixepoch()
 WHERE site_id=NEW.id AND status='queued' AND policy_version IS NOT NULL AND action IN ('backup','update');
END;
UPDATE sites SET auto_backup=auto_backup WHERE auto_backup=1 OR auto_update=1;
PRAGMA user_version=7;
COMMIT;
