BEGIN IMMEDIATE;
CREATE TABLE scan_reports (
 event_id INTEGER PRIMARY KEY REFERENCES events(id) ON DELETE CASCADE,
 host_id INTEGER NOT NULL REFERENCES hosts(id),
 issues TEXT NOT NULL CHECK(json_valid(issues) AND json_type(issues)='array')
) STRICT;
CREATE INDEX reports_by_host ON scan_reports(host_id,event_id DESC);
PRAGMA user_version=12;
COMMIT;
