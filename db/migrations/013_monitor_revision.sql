BEGIN IMMEDIATE;
ALTER TABLE host_monitor ADD COLUMN config_version INTEGER NOT NULL DEFAULT 1 CHECK(config_version>0);
PRAGMA user_version=13;
COMMIT;
