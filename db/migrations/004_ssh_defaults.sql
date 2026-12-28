BEGIN IMMEDIATE;
CREATE TABLE ssh_defaults (
 id INTEGER PRIMARY KEY CHECK(id=1),
 identity_ref TEXT NOT NULL REFERENCES ssh_identities(ref)
) STRICT;
ALTER TABLE hosts ADD COLUMN use_default INTEGER NOT NULL DEFAULT 0 CHECK(use_default IN (0,1));

-- Keep existing explicit key references intact. In default mode store an empty sentinel.
DROP TRIGGER require_identity_insert;
DROP TRIGGER require_identity_update;
CREATE VIEW host_identity AS
 SELECT h.id AS host_id,
 CASE WHEN h.use_default=1 THEN d.identity_ref ELSE h.ssh_identity_ref END AS identity_ref
 FROM hosts h LEFT JOIN ssh_defaults d ON d.id=1;

CREATE TRIGGER check_host_insert AFTER INSERT ON hosts
WHEN (NEW.use_default=1 AND NEW.ssh_identity_ref<>'') OR
 (NEW.state='verified' AND NOT EXISTS (
 SELECT 1 FROM host_identity a JOIN ssh_identities i ON i.ref=a.identity_ref
 WHERE a.host_id=NEW.id AND i.ref<>''))
BEGIN SELECT RAISE(ABORT,'invalid identity'); END;

CREATE TRIGGER check_host_update AFTER UPDATE OF state,use_default,ssh_identity_ref ON hosts
WHEN (NEW.use_default=1 AND NEW.ssh_identity_ref<>'') OR
 (NEW.state='verified' AND NOT EXISTS (
 SELECT 1 FROM host_identity a JOIN ssh_identities i ON i.ref=a.identity_ref
 WHERE a.host_id=NEW.id AND i.ref<>''))
BEGIN SELECT RAISE(ABORT,'invalid identity'); END;

CREATE TRIGGER reset_host_identity AFTER UPDATE OF use_default,ssh_identity_ref ON hosts
WHEN NEW.state='verified' AND (OLD.use_default<>NEW.use_default OR OLD.ssh_identity_ref<>NEW.ssh_identity_ref)
BEGIN UPDATE hosts SET state='pending' WHERE id=NEW.id; END;

CREATE TRIGGER reset_default_update AFTER UPDATE OF identity_ref ON ssh_defaults
WHEN NEW.identity_ref<>OLD.identity_ref
BEGIN UPDATE hosts SET state='pending' WHERE use_default=1 AND state='verified'; END;
CREATE TRIGGER reset_default_delete AFTER DELETE ON ssh_defaults
BEGIN UPDATE hosts SET state='pending' WHERE use_default=1 AND state='verified'; END;
CREATE TRIGGER reset_default_insert AFTER INSERT ON ssh_defaults
BEGIN UPDATE hosts SET state='pending' WHERE use_default=1 AND state='verified'; END;
CREATE TRIGGER reset_key_material AFTER UPDATE OF private_key,fingerprint ON ssh_identities
BEGIN UPDATE hosts SET state='pending' WHERE state='verified' AND id IN
 (SELECT host_id FROM host_identity WHERE identity_ref=NEW.ref); END;
PRAGMA user_version=4;
COMMIT;
