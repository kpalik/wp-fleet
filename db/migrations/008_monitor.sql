BEGIN IMMEDIATE;
ALTER TABLE site_details ADD COLUMN runtime TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(runtime));
CREATE TABLE host_monitor (
 host_id INTEGER PRIMARY KEY REFERENCES hosts,
 argv TEXT NOT NULL CHECK(json_valid(argv)),
 read_metadata INTEGER NOT NULL CHECK(read_metadata IN (0,1)),
 next_check INTEGER NOT NULL,
 checked_at INTEGER,
 result TEXT NOT NULL DEFAULT 'pending' CHECK(result IN ('pending','ok','partial','error'))
) STRICT;
CREATE INDEX monitor_next ON host_monitor(next_check);
PRAGMA user_version=8;
COMMIT;
