"""Runs inside the nested test runner. No host paths or production targets."""
import hashlib
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess as sp
import sys
import tarfile
import tempfile
import zipfile
import io

stage = sys.argv[1]
host = "source" if stage == "backup" else "target"
vault = Path("/backups")
marker = "Fleet-test-Polska-Zolc-2026"
sqlcmd = "wp db export - --skip-comments --order-by-primary --single-transaction --quick --quiet"


def log(*args):
    print(*args, file=sys.stderr, flush=True)


def ssh(command, data=None, stdin=None):
    return sp.run(["ssh", "-F", "/tmp/config", host,
                   "cd /var/www/html && " + command], input=data, stdin=stdin,
                  stdout=sp.PIPE, check=True).stdout


def wp(command, **kw):
    return ssh("wp " + command, **kw).decode().strip()


def http(path):
    return sp.check_output(["curl", "--noproxy", "*", "-fsS", "--max-time", "20",
                            "--connect-to", "fleet.test:80:"+host+"-www:80", "http://fleet.test/"+path])


def tree():
    rows = ssh("find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum")
    return [len(rows.splitlines()), hashlib.sha256(rows).hexdigest()]


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def backup():
    wp("core install --url=http://fleet.test --title=FleetLab --admin_user=operator --admin_email=test@example.invalid --skip-email --prompt=admin_password",
       data=(secrets.token_urlsafe(32)+"\n").encode())
    log("WP", wp("core version"), "MariaDB", wp("db query 'SELECT VERSION()' --skip-column-names"))
    post = wp("post create --post_title=Test --post_status=publish --post_content="+marker+" --porcelain")
    ssh("mkdir -p wp-content/mu-plugins && cat > wp-content/mu-plugins/wp-fleet-php.php", data=Path("deploy/wp-fleet-php.php").read_bytes())
    assert post.isdigit()
    # Exercise multiple SQL chunks without putting the fixture in process arguments.
    ssh("wp db query", data=b"INSERT INTO wp_options (option_name, option_value,autoload) VALUES ('fleet_fixture',REPEAT('abcde',1100000),'no');")
    media = secrets.token_bytes(512*1024)
    ssh("mkdir -p wp-content/uploads && cat > 'wp-content/uploads/test obraz.bin'", data=media)
    assert marker.encode() in http("?p="+post)
    assert http("wp-content/uploads/test%20obraz.bin") == media
    assert b"FleetLab" in http("")
    sp.run(["go","build","-o","/tmp/transfer","./lab/transfer"],check=True)
    sites=json.loads(sp.check_output(["/tmp/transfer"],env=dict(os.environ,LAB_DISCOVER="1")))
    assert len(sites)==1 and sites[0]["layout"]=="classic" and sites[0]["path"]=="/var/www/html"
    details=sites[0]["details"]
    assert details["home"]==details["siteurl"]=="http://fleet.test" and details["title"]=="FleetLab"
    assert details["admin_email"]=="test@example.invalid"
    assert [(a["user_login"],a["user_email"]) for a in details["admins"]]==[("operator","test@example.invalid")]
    log("PASS SSH discovery, layout, URLs, title, contact and administrators")
    runtime=details["runtime"]
    assert runtime["php_cli"].startswith("8.3.") and runtime["php_web"]["version"].startswith("8.3.")
    assert {"core","plugin","theme"} <= {item["type"] for item in runtime["components"]}
    log("PASS PHP CLI",runtime["php_cli"],"PHP WWW",runtime["php_web"]["version"],"components",len(runtime["components"]))
    sql = ssh(sqlcmd)
    assert len(sql)>4*1024*1024 and marker.encode() in sql
    result = dict(post=post, media=hashlib.sha256(media).hexdigest(),
                  files=tree(), sql=hashlib.sha256(sql).hexdigest())
    log("Before backup:", result["files"][0], "files,", len(sql), "SQL bytes")
    failed = sp.run(["/tmp/transfer"],env=dict(os.environ,LAB_FAIL_SSH="1"),capture_output=True)
    if failed.returncode==0 or b"exit status 42" not in failed.stderr:
        raise RuntimeError("expected late SSH error, got "+failed.stderr.decode()[:300])
    assert len(list(vault.iterdir()))==1
    log("PASS late SSH failure, no partial or published backup")
    result["object"] = json.loads(sp.check_output(["/tmp/transfer"]))
    obj = result["object"]
    encrypted = vault/obj["Ref"]
    assert encrypted.stat().st_size==obj["Bytes"] and digest(encrypted)==obj["SHA256"]
    with encrypted.open("rb") as src:
        assert src.readline()==b"age-encryption.org/v1\n"
    log("PASS encrypted archive", obj["Bytes"],"bytes SHA256",obj["SHA256"])
    for profile in ("uploads","media-themes"):
        result[profile]=json.loads(sp.check_output(["/tmp/transfer"],env=dict(os.environ,LAB_PROFILE=profile)))
    Path("/tmp/lab-inventory.json").write_text(json.dumps(sites))
    fixture=b"<?php\n/*\nPlugin Name: Fleet Fixture\nVersion: 1.0.0\n*/\n"
    ssh("mkdir -p wp-content/plugins/fleet-fixture && cat > wp-content/plugins/fleet-fixture/fleet-fixture.php",data=fixture)
    ssh("cat > wp-content/mu-plugins/lab-versions.php",data=Path("lab/update-fixture.php").read_bytes())
    z=io.BytesIO()
    with zipfile.ZipFile(z,"w") as archive:
        archive.writestr("fleet-fixture/fleet-fixture.php",fixture.replace(b"1.0.0",b"1.1.0"))
    ssh("cat > /tmp/fleet-fixture.zip",data=z.getvalue())
    wp("plugin activate fleet-fixture")
    assert wp("plugin get fleet-fixture --field=version")=="1.0.0"
    sp.run(["go","test","-v","-count=1","-run","TestQueueWordPress","./cmd/server"],env=dict(os.environ,WP_FLEET_LAB="1"),stdout=sys.stderr,check=True)
    assert wp("plugin get fleet-fixture --field=version")=="1.1.0"
    result["jobs"]=json.loads(Path("/tmp/queue-results").read_text())
    ssh("cat > wp-content/plugins/fleet-fixture/fleet-fixture.php",data=fixture)
    ssh("cat > /tmp/fleet-fixture.zip",data=z.getvalue())
    schema=int(wp("option get db_version"))
    wp("option update db_version "+str(schema-1))
    sp.run(["go","test","-v","-count=1","-run","TestQueueWordPress","./cmd/server"],env=dict(os.environ,WP_FLEET_LAB="1",WP_FLEET_MANUAL="1"),stdout=sys.stderr,check=True)
    assert wp("plugin get fleet-fixture --field=version")=="1.1.0"
    assert int(wp("option get db_version"))==schema
    print("PASS restored WordPress db_version via core update-db",file=sys.stderr)
    result["jobs"]+=json.loads(Path("/tmp/queue-results").read_text())
    Path("/tmp/result").write_text(json.dumps(result))


def restore():
    result=json.loads(Path("/tmp/result").read_text())
    obj=result["object"]
    encrypted=vault/obj["Ref"]
    assert digest(encrypted)==obj["SHA256"]
    assert ssh("ls -A")==b""
    with tempfile.TemporaryDirectory() as folder:
        folder=Path(folder)
        for job in result["jobs"]:
            bundle=folder/("queued-"+job["actor"]+job["action"]+".tar.gz")
            sp.run(["age","-d","-i","/tmp/identity","-o",str(bundle),str(vault/job["object"])],check=True)
            with tarfile.open(bundle) as src:
                if job["action"]=="update":
                    assert b"Version: 1.0.0" in src.extractfile("files/wp-content/plugins/fleet-fixture/fleet-fixture.php").read()
                else:
                    assert "uploads/test obraz.bin" in src.getnames()
                assert any(n.startswith("database/dump.sql") for n in src.getnames())
        log("PASS scheduled and manual archives decrypted including original pre-update plugin")
        bad=folder/"bad.age"
        shutil.copyfile(encrypted,bad)
        with bad.open("r+b") as output:
            output.seek(-1,2)
            val=output.read(1)[0]
            output.seek(-1,2)
            output.write(bytes([val^1]))
        sp.run(["age-keygen","-o",str(folder/"other")],check=True,stderr=sp.DEVNULL)
        for key,source in [(folder/"other",encrypted),("/tmp/identity",bad)]:
            proc=sp.run(["age","-d","-i",str(key),str(source)],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
            assert proc.returncode!=0
        log("PASS age rejects wrong identity and modified ciphertext")
        archive=folder/"site.tar.gz"
        data_only=result["uploads"]
        limited=vault/data_only["Ref"]
        assert digest(limited)==data_only["SHA256"]
        data_archive=folder/"data.tar.gz"
        sp.run(["age","-d","-i","/tmp/identity","-o",str(data_archive),str(limited)],check=True)
        with tarfile.open(data_archive,"r:gz") as src:
            parts=sorted(n for n in src.getnames() if n.startswith("database/dump.sql.part-"))
            assert parts==[f"database/dump.sql.part-{i:012d}" for i in range(len(parts))]
            assert hashlib.sha256(b"".join(src.extractfile(n).read() for n in parts)).hexdigest()==result["sql"]
            names=[n for n in src.getnames() if n not in parts]
            assert all(n.startswith("uploads/") for n in names)
            assert hashlib.sha256(src.extractfile("uploads/test obraz.bin").read()).hexdigest()==result["media"]
        log("PASS data-only backup contains matching SQL and uploads without code")
        selected=result["media-themes"]
        assert digest(vault/selected["Ref"])==selected["SHA256"]
        custom=folder/"custom.tar.gz"
        sp.run(["age","-d","-i","/tmp/identity","-o",str(custom),str(vault/selected["Ref"])],check=True)
        with tarfile.open(custom,"r:gz") as src:
            names=src.getnames()
            roots=("files/wp-content/uploads","files/wp-content/themes")
            assert all(n.startswith("database/") or any(n==r or n.startswith(r+"/") for r in roots) for n in names)
            assert any(n.startswith(roots[1]+"/") and n.endswith(".php") for n in names)
            assert hashlib.sha256(src.extractfile(roots[0]+"/test obraz.bin").read()).hexdigest()==result["media"]
            parts=sorted(n for n in names if n.startswith("database/dump.sql.part-"))
            assert hashlib.sha256(b"".join(src.extractfile(n).read() for n in parts)).hexdigest()==result["sql"]
        log("PASS two-directory profile contains only uploads, themes and matching SQL")
        sp.run(["age","-d","-i","/tmp/identity","-o",str(archive),str(encrypted)],check=True)
        sp.run(["gzip","-t",str(archive)],check=True)
        # Rebuild a plain tar containing only validated site paths. No extraction on the host.
        files=folder/"files.tar"
        dump=folder/"dump.sql"
        names=set()
        parts=0
        single=False
        with tarfile.open(archive,"r|gz") as src, tarfile.open(files,"w") as dst, dump.open("wb") as sql:
            for item in src:
                name=item.name
                if name in names or not (item.isfile() or item.isdir()):
                    raise ValueError("unexpected member")
                names.add(name)
                if name.startswith("database/") and item.isfile():
                    if name=="database/dump.sql" and parts==0:
                        single=True
                    elif single or name!=f"database/dump.sql.part-{parts:012d}":
                        raise ValueError("invalid SQL sequence")
                    parts+=1
                    shutil.copyfileobj(src.extractfile(item),sql)
                elif name.startswith("files/"):
                    path=name[6:]
                    if any(s in ("",".","..") for s in path.split("/")) or "\\" in path:
                        raise ValueError("invalid file path")
                    clean=tarfile.TarInfo(path)
                    clean.mode=0o700 if item.isdir() else 0o600
                    clean.type=item.type
                    clean.size=item.size
                    dst.addfile(clean,src.extractfile(item) if item.isfile() else None)
                else:
                    raise ValueError("unknown entry")
        assert parts>=2 and digest(dump)==result["sql"] and "files/wp-config.php" in names
        log("PASS SQL reconstructed from",parts,"parts")
        with files.open("rb") as inp:
            ssh("tar xf - --no-same-owner && cat >/dev/null",stdin=inp)
        assert not wp("db query 'SHOW TABLES' --skip-column-names")
        with dump.open("rb") as inp:
            wp("db import -",stdin=inp)
        sql=ssh(sqlcmd)
        assert hashlib.sha256(sql).hexdigest()==result["sql"],"SQL dump mismatch"
        assert tree()==result["files"],"file content mismatch"
        log("PASS all file paths and content hashes, complete SQL re-export")
        wp("core is-installed")
        assert marker.encode() in http("?p="+result["post"])
        assert b"FleetLab" in http("")
        assert hashlib.sha256(http("wp-content/uploads/test%20obraz.bin")).hexdigest()==result["media"]
        log("PASS HTTP home, restored post and binary upload")
        log("RESTORE OK")


if stage=="backup":
    backup()
elif stage=="restore":
    restore()
else:
    raise ValueError(stage)
