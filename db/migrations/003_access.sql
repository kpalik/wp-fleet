BEGIN IMMEDIATE;
UPDATE hosts SET state='pending' WHERE state='verified';
CREATE TABLE ssh_identities (
 ref TEXT PRIMARY KEY,
 private_key BLOB NOT NULL CHECK(length(private_key)>0),
 fingerprint TEXT NOT NULL UNIQUE,
 created_at INTEGER NOT NULL
) STRICT;
CREATE TRIGGER require_identity_insert BEFORE INSERT ON hosts
WHEN NEW.state='verified' AND NOT EXISTS(SELECT 1 FROM ssh_identities WHERE ref=NEW.ssh_identity_ref)
BEGIN SELECT RAISE(ABORT,'missing ssh identity'); END;
CREATE TRIGGER require_identity_update BEFORE UPDATE OF state,ssh_identity_ref ON hosts
WHEN NEW.state='verified' AND NOT EXISTS(SELECT 1 FROM ssh_identities WHERE ref=NEW.ssh_identity_ref)
BEGIN SELECT RAISE(ABORT,'missing ssh identity'); END;
CREATE TRIGGER protect_identity BEFORE DELETE ON ssh_identities
WHEN EXISTS(SELECT 1 FROM hosts WHERE ssh_identity_ref=OLD.ref)
BEGIN SELECT RAISE(ABORT,'identity in use'); END;
CREATE TRIGGER fixed_identity_ref BEFORE UPDATE OF ref ON ssh_identities
BEGIN SELECT RAISE(ABORT,'immutable reference'); END;
CREATE TABLE site_policies (
 site_id INTEGER PRIMARY KEY REFERENCES sites,
 health_url TEXT NOT NULL CHECK(health_url LIKE 'https://%'),
 expected_marker TEXT NOT NULL,
 key_recipient TEXT NOT NULL,
 allow_core_patch INTEGER NOT NULL DEFAULT 0 CHECK(allow_core_patch IN (0,1)),
 window_minutes INTEGER NOT NULL CHECK(window_minutes BETWEEN 1 AND 1440)
) STRICT;
CREATE TABLE allowed_components (
 site_id INTEGER NOT NULL REFERENCES site_policies,
 kind TEXT NOT NULL CHECK(kind IN ('plugin','theme')),
 slug TEXT NOT NULL,
 PRIMARY KEY(site_id,kind,slug)
) STRICT;
PRAGMA user_version=3;
COMMIT;
