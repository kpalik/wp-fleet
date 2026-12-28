BEGIN IMMEDIATE;
CREATE TABLE wordfence (
 id INTEGER PRIMARY KEY CHECK(id=1),
 token BLOB NOT NULL,
 checked_at INTEGER, next_check INTEGER NOT NULL DEFAULT 0,
 result TEXT NOT NULL DEFAULT 'pending', releases INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE TABLE execution (
 site_id INTEGER PRIMARY KEY REFERENCES sites,
 recipient TEXT NOT NULL,
 health_url TEXT NOT NULL,
 marker TEXT NOT NULL,
 approved TEXT NOT NULL CHECK(json_valid(approved) AND json_type(approved)='array'),
 night INTEGER NOT NULL CHECK(night IN(0,1))
) STRICT;
-- Plans saved in older previews are not permission to run on real hosts.
UPDATE sites SET auto_backup=0,auto_update=0 WHERE auto_backup=1 OR auto_update=1;
-- The original interval_hours check permits 4,24,48. Keep the 4h cadence
-- for maintenance, use a separate hourly security clock.
ALTER TABLE execution ADD COLUMN security_due INTEGER NOT NULL DEFAULT 0;
PRAGMA user_version=9;
COMMIT;
