BEGIN IMMEDIATE;
ALTER TABLE site_details ADD COLUMN scan_event INTEGER REFERENCES scan_reports(event_id);
-- Older partial reports cannot prove exactly which sites were read.
UPDATE site_details SET scan_event=(
 SELECT max(r.event_id) FROM sites s JOIN host_monitor m ON m.host_id=s.host_id
 JOIN scan_reports r ON r.host_id=s.host_id
 WHERE s.id=site_details.site_id AND m.result='ok' AND s.state='active'
);
CREATE VIEW site_check AS
 SELECT s.id site_id,CASE
 WHEN EXISTS(SELECT 1 FROM jobs j WHERE j.host_id=s.host_id AND j.status='unknown') THEN 'unknown'
 WHEN h.state='blocked' THEN 'blocked'
 WHEN m.read_metadata IS NOT 1 THEN 'metadata_off'
 WHEN m.result='pending' THEN 'pending'
 WHEN h.state<>'verified' OR m.result NOT IN ('ok','partial') THEN 'connection'
 WHEN s.state='paused' THEN 'paused'
 WHEN s.state='missing' THEN 'missing'
 WHEN s.layout NOT IN ('classic','bedrock') THEN 'layout'
 WHEN s.state<>'active' OR d.scan_event IS NULL OR d.scan_event<>(
   SELECT max(r.event_id) FROM scan_reports r WHERE r.host_id=s.host_id
 ) THEN 'unconfirmed'
 WHEN m.checked_at IS NULL OR m.checked_at<unixepoch()-7200 OR d.collected_at<unixepoch()-7200 THEN 'stale'
 ELSE 'ready' END AS reason
 FROM sites s JOIN hosts h ON h.id=s.host_id LEFT JOIN host_monitor m ON m.host_id=s.host_id
 LEFT JOIN site_details d ON d.site_id=s.id;
PRAGMA user_version=15;
COMMIT;
