BEGIN IMMEDIATE;
CREATE TABLE wordfence_index (
 id INTEGER PRIMARY KEY CHECK(id=1),
 fetched_at INTEGER NOT NULL,
 releases INTEGER NOT NULL CHECK(releases>0),
 data BLOB NOT NULL CHECK(length(data)>0)
) STRICT;

DROP TRIGGER require_queued_automation;
CREATE TRIGGER require_queued_automation BEFORE INSERT ON jobs
WHEN NEW.policy_version IS NOT NULL AND (NEW.status<>'queued' OR
 (NEW.action NOT IN ('backup','update') AND NOT (NEW.action='inventory' AND NEW.actor='operator')))
BEGIN SELECT RAISE(ABORT,'invalid scheduled job'); END;
PRAGMA user_version=11;
COMMIT;
