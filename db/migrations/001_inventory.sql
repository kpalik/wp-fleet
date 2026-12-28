BEGIN IMMEDIATE;
CREATE TABLE clients (
 id INTEGER PRIMARY KEY,
 label TEXT NOT NULL UNIQUE
) STRICT;
CREATE TABLE hosts (
 id INTEGER PRIMARY KEY,
 client_id INTEGER NOT NULL REFERENCES clients,
 address TEXT NOT NULL,
 port INTEGER NOT NULL DEFAULT 22 CHECK(port BETWEEN 1 AND 65535),
 login TEXT NOT NULL CHECK(login <> 'root'),
 host_key TEXT NOT NULL,
 ssh_identity_ref TEXT NOT NULL,
 state TEXT NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','verified','blocked')),
 UNIQUE(address,port,login)
) STRICT;
CREATE TABLE scan_roots (
 host_id INTEGER NOT NULL REFERENCES hosts,
 path TEXT NOT NULL CHECK(substr(path,1,1)='/' AND path <> '/'),
 PRIMARY KEY(host_id,path)
) STRICT;
CREATE TABLE sites (
 id INTEGER PRIMARY KEY,
 host_id INTEGER NOT NULL REFERENCES hosts,
 path TEXT NOT NULL CHECK(substr(path,1,1)='/'),
 php_path TEXT CHECK(substr(php_path,1,1)='/'),
 wp_path TEXT CHECK(substr(wp_path,1,1)='/'),
 launcher TEXT CHECK(launcher IN ('php','direct')),
 wp_version TEXT,
 last_seen INTEGER NOT NULL,
 state TEXT NOT NULL DEFAULT 'candidate' CHECK(state IN ('candidate','active','paused','missing')),
 CHECK(state <> 'active' OR (php_path IS NOT NULL AND wp_path IS NOT NULL AND launcher IS NOT NULL)),
 UNIQUE(host_id,path), UNIQUE(id,host_id)
) STRICT;
CREATE TABLE schedules (
 id INTEGER PRIMARY KEY,
 site_id INTEGER NOT NULL REFERENCES sites,
 action TEXT NOT NULL CHECK(action IN ('inventory','backup','update','verify')),
 cron_utc TEXT NOT NULL,
 next_due INTEGER NOT NULL,
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 UNIQUE(site_id,action)
) STRICT;
PRAGMA user_version=1;
COMMIT;
