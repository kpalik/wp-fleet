BEGIN IMMEDIATE;
CREATE TABLE jobs (
 id INTEGER PRIMARY KEY,
 request_id TEXT NOT NULL UNIQUE,
 host_id INTEGER NOT NULL REFERENCES hosts,
 site_id INTEGER,
 action TEXT NOT NULL CHECK(action IN ('connect','discover','inventory','backup','update','verify','restore')),
 actor TEXT NOT NULL,
 due_at INTEGER NOT NULL,
 status TEXT NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','running','ok','failed','blocked','unknown','cancelled')),
 started_at INTEGER, finished_at INTEGER, lease_until INTEGER,
 CHECK(site_id IS NOT NULL OR action IN ('connect','discover')),
 CHECK((status='running') = (lease_until IS NOT NULL)),
 CHECK((status IN ('queued','running')) = (finished_at IS NULL)),
 CHECK(status <> 'running' OR started_at IS NOT NULL),
 FOREIGN KEY(site_id,host_id) REFERENCES sites(id,host_id),
 UNIQUE(id,site_id)
) STRICT;
CREATE UNIQUE INDEX one_worker_per_host ON jobs(host_id) WHERE status IN ('running','unknown');
CREATE INDEX ready_jobs ON jobs(status,due_at);
CREATE TABLE events (
 id INTEGER PRIMARY KEY,
 job_id INTEGER REFERENCES jobs,
 at INTEGER NOT NULL,
 actor TEXT NOT NULL,
 step TEXT NOT NULL,
 outcome TEXT NOT NULL CHECK(outcome IN ('start','ok','failed','blocked','unknown','skipped')),
 code TEXT,
 elapsed_ms INTEGER CHECK(elapsed_ms>=0)
) STRICT;
CREATE INDEX job_events ON events(job_id,id);
CREATE TRIGGER immutable_events_update BEFORE UPDATE ON events
BEGIN SELECT RAISE(ABORT,'append only'); END;
CREATE TRIGGER immutable_events_delete BEFORE DELETE ON events
BEGIN SELECT RAISE(ABORT,'append only'); END;
CREATE TABLE backups (
 id INTEGER PRIMARY KEY,
 job_id INTEGER NOT NULL,
 site_id INTEGER NOT NULL,
 object_ref TEXT NOT NULL UNIQUE,
 created_at INTEGER NOT NULL,
 bytes INTEGER NOT NULL CHECK(bytes>0),
 sha256 TEXT NOT NULL CHECK(length(sha256)=64 AND sha256 NOT GLOB '*[^0-9a-f]*'),
 verified_at INTEGER CHECK(verified_at>=created_at),
 restored_test_at INTEGER CHECK(restored_test_at>=verified_at AND verified_at IS NOT NULL OR restored_test_at IS NULL),
 expired_at INTEGER,
 FOREIGN KEY(job_id,site_id) REFERENCES jobs(id,site_id),
 UNIQUE(id,site_id)
) STRICT;
CREATE INDEX site_backups ON backups(site_id,verified_at);
CREATE TABLE changes (
 job_id INTEGER NOT NULL,
 site_id INTEGER NOT NULL,
 backup_id INTEGER NOT NULL,
 component TEXT NOT NULL,
 old_version TEXT NOT NULL,
 target_version TEXT NOT NULL,
 actual_version TEXT,
 PRIMARY KEY(job_id,component),
 FOREIGN KEY(job_id,site_id) REFERENCES jobs(id,site_id),
 FOREIGN KEY(backup_id,site_id) REFERENCES backups(id,site_id)
) STRICT;
CREATE TRIGGER check_change BEFORE INSERT ON changes
WHEN NOT EXISTS (
 SELECT 1 FROM backups b JOIN jobs j ON j.id=NEW.job_id
 WHERE b.id=NEW.backup_id AND b.site_id=NEW.site_id AND j.action='update'
 AND b.verified_at IS NOT NULL AND b.expired_at IS NULL
)
BEGIN SELECT RAISE(ABORT,'verified backup required'); END;
PRAGMA user_version=2;
COMMIT;
