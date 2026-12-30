BEGIN IMMEDIATE;
-- Existing jobs and plans must retain their explicitly selected components.
ALTER TABLE execution ADD COLUMN selection TEXT NOT NULL DEFAULT 'include' CHECK(selection IN ('include','exclude'));
ALTER TABLE execution ADD COLUMN excluded TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(excluded) AND json_type(excluded)='array');
ALTER TABLE jobs ADD COLUMN diagnostic TEXT;
DROP VIEW run_settings;
CREATE VIEW run_settings AS
 SELECT j.id AS job_id,s.backup_profile AS profile,x.recipient,x.health_url,x.marker,x.approved,x.night,x.selection,x.excluded
 FROM jobs j JOIN execution x ON x.site_id=j.site_id JOIN sites s ON s.id=j.site_id
 WHERE j.actor='scheduler'
 UNION ALL
 SELECT j.id,m.profile,json_extract(m.settings,'$.recipient'),json_extract(m.settings,'$.health'),
 json_extract(m.settings,'$.marker'),json_extract(m.settings,'$.approved'),0,
 coalesce(json_extract(m.settings,'$.selection'),'include'),coalesce(json_extract(m.settings,'$.excluded'),'[]')
 FROM jobs j JOIN manual_runs m ON m.job_id=j.id WHERE j.actor='operator';
PRAGMA user_version=16;
COMMIT;
