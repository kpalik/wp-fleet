"""Offline test of SQL only, never opens a customer file."""
import sqlite3
from pathlib import Path

root = Path(__file__).resolve().parents[1]
assert sqlite3.sqlite_version_info >= (3, 38)
db = sqlite3.connect(":memory:", isolation_level=None)
run = db.execute
run("PRAGMA foreign_keys=ON")
assert run("PRAGMA foreign_keys").fetchone() == (1,)


def migrate(limit=999):
    for path in sorted((root / "migrations").glob("*.sql")):
        version = int(path.name.split("_")[0])
        current = run("PRAGMA user_version").fetchone()[0]
        if version <= current or version > limit:
            continue
        assert version == current + 1
        db.executescript(path.read_text(encoding="utf-8"))
        assert run("PRAGMA user_version").fetchone()[0] == version


def rejected(sql):
    try:
        run(sql)
    except sqlite3.IntegrityError:
        return
    raise AssertionError(sql)


def report(name):
    sql = (root / "reports" / (name + ".sql")).read_text(encoding="utf-8")
    return run(sql, {"since": 0, "until": 100}).fetchall()


migrate(12)
run("INSERT INTO clients VALUES(1,'Demo')")
host = "INSERT INTO hosts(id,client_id,address,port,login,host_key,ssh_identity_ref,state) VALUES"
rejected(host + "(1,1,'demo.invalid',22,'wp','test','ref','verified')")
run("INSERT INTO ssh_identities VALUES('ref',x'01','fake',1)")
run(host + "(1,1,'demo.invalid',22,'wp','test','ref','verified')")
run("""INSERT INTO host_monitor(host_id,argv,read_metadata,next_check) VALUES(1,'["wp"]',1,456)""")
run("INSERT INTO scan_roots VALUES(1,'/keep')")
run("INSERT INTO wordfence(id,token,result,checked_at) VALUES(1,x'01','http_429',123)")
run("INSERT INTO wordfence_index VALUES(1,111,1,x'02')")
migrate(15)
run("INSERT INTO sites(id,host_id,path,last_seen) VALUES(99,1,'/old',1)")
run("""INSERT INTO execution(site_id,recipient,health_url,marker,approved,night) VALUES(99,'test','test','test','["core"]',0)""")
migrate()
assert run("SELECT selection,approved,excluded FROM execution WHERE site_id=99").fetchone()==('include','["core"]','[]')
run("DELETE FROM execution WHERE site_id=99")
run("DELETE FROM sites WHERE id=99")
assert run("SELECT config_version,read_metadata,next_check FROM host_monitor").fetchone()==(1,1,456)
assert run("SELECT path FROM scan_roots").fetchone()==('/keep',)
assert run("SELECT token,interval_minutes,retry_at,next_check FROM wordfence").fetchone()==(b'\x01',0,3723,0)
assert run("SELECT data FROM wordfence_index").fetchone()==(b'\x02',)
run(host + "(2,1,'other.invalid',22,'wp','test','ref','verified')")
run("UPDATE hosts SET state='pending',use_default=1,ssh_identity_ref='' WHERE id=2")
rejected("UPDATE hosts SET state='verified' WHERE id=2")
run("INSERT INTO ssh_identities VALUES('global',x'02','fake2',2)")
run("INSERT INTO ssh_defaults VALUES(1,'global')")
run("UPDATE hosts SET state='verified' WHERE id=2")
assert run("SELECT * FROM host_identity ORDER BY host_id").fetchall() == [(1,'ref'),(2,'global')]
rejected("DELETE FROM ssh_identities WHERE ref='global'")
run("UPDATE ssh_defaults SET identity_ref='ref'")
assert run("SELECT state FROM hosts ORDER BY id").fetchall() == [('verified',),('pending',)]
run("DELETE FROM ssh_defaults")
assert run("SELECT identity_ref FROM host_identity WHERE host_id=2").fetchone() == (None,)
rejected("DELETE FROM ssh_identities")
run("INSERT INTO sites(id,host_id,path,last_seen) VALUES(1,1,'/a',1),(2,1,'/b',1)")
rejected("UPDATE sites SET state='active' WHERE id=1")
run("UPDATE sites SET state='active',layout='classic',php_path='/php',wp_path='/wp',launcher='direct' WHERE id=1")
assert report("coverage")[0][-1] == "missing"
job = "INSERT INTO jobs(id,request_id,host_id,site_id,action,actor,due_at) VALUES"
rejected(job + "(1,'a',2,1,'backup','test',1)")
run(job + "(1,'a',1,1,'backup','test',1),(2,'b',1,1,'update','test',2)")
rejected(job + "(3,'a',1,1,'backup','test',1)")
start = "UPDATE jobs SET status='running',started_at=3,lease_until=30 WHERE id="
run(start + "1")
rejected(start + "2")
run("INSERT INTO events VALUES(1,1,3,'test','export','start',NULL,NULL)")
rejected("DELETE FROM events")
rejected("UPDATE events SET at=7")
run("INSERT INTO backups(id,job_id,site_id,object_ref,created_at,bytes,sha256) VALUES(1,1,1,'obj',4,10,?)", ("a"*64,))
change = "INSERT INTO changes VALUES(2,1,1,'core','1','2',NULL)"
rejected(change)
run("UPDATE backups SET verified_at=5")
run("UPDATE jobs SET status='ok',finished_at=6,lease_until=NULL WHERE id=1")
run(start.replace("started_at=3", "started_at=7") + "2")
run(change)
migrate()
assert len(report("activity")) == 2
assert len(report("changes")) == 1
assert [r[-1] for r in report("coverage")] == ["overdue", "missing"]
run("UPDATE jobs SET status='ok',finished_at=8,lease_until=NULL WHERE id=2")
run("UPDATE sites SET layout='bedrock',state='active',php_path='/php',wp_path='/wp',launcher='direct' WHERE id=2")
rejected("UPDATE sites SET auto_update=1 WHERE id=2")
rejected("UPDATE sites SET auto_backup=1 WHERE id=2")
rejected(job + "(3,'bedrock-update',1,2,'update','test',9)")
for site in (1, 2):
    for action in ('backup','update'):
        run("INSERT INTO schedules(site_id,action,cron_utc,next_due,enabled) VALUES(?,?,'0 1 * * *',10,1)",(site,action))
assert not run("SELECT * FROM due_automation").fetchall()
run("UPDATE sites SET auto_backup=1,uploads_path='/shared/uploads' WHERE id=2")
run("UPDATE sites SET auto_update=1 WHERE id=1")
assert run("SELECT site_id,action,scope FROM due_automation ORDER BY site_id").fetchall()==[(1,'update','full'),(2,'backup','uploads_db')]
run("INSERT INTO jobs(request_id,host_id,site_id,action,actor,due_at,policy_version) SELECT 'auto-'||site_id,host_id,site_id,action,'scheduler',next_due,policy_version FROM due_automation ORDER BY site_id")
run("UPDATE sites SET last_seen=15 WHERE id=2")
assert run("SELECT status FROM jobs WHERE id=4").fetchone()==('queued',)
run("UPDATE sites SET auto_backup=0 WHERE id=2")
assert run("SELECT status FROM jobs WHERE id=4").fetchone()==('cancelled',)
assert run("SELECT code FROM events WHERE job_id=4").fetchone()==('POLICY_CHANGED',)
rejected("UPDATE jobs SET status='running',started_at=16,finished_at=NULL,lease_until=30 WHERE id=4")
run("UPDATE jobs SET status='running',started_at=16,lease_until=30 WHERE id=3")
rejected("INSERT INTO changes VALUES(3,1,1,'core','1','2',NULL)")
run("INSERT INTO backups(id,job_id,site_id,object_ref,created_at,bytes,sha256,verified_at) VALUES(2,3,1,'fresh',17,12,?,18)",('b'*64,))
run("INSERT INTO changes VALUES(3,1,2,'core','1','2',NULL)")
run("UPDATE sites SET auto_update=0 WHERE id=1")
rejected("INSERT INTO changes VALUES(3,1,2,'plugin:test','1','2',NULL)")
assert not run("SELECT * FROM due_automation").fetchall()
assert not run("PRAGMA foreign_key_check").fetchall()
assert run("PRAGMA integrity_check").fetchall() == [("ok",)]
print("OK: migrations, constraints, reports; SQLite", sqlite3.sqlite_version)
