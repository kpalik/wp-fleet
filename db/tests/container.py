"""Run inside sbx only, with the nested Docker engine and synthetic data."""
import http.client
import json
import os
from pathlib import Path
import secrets
import ssl
import subprocess
import tempfile
import time

image = "wp-fleet:test"
volume = "fleet-test-" + secrets.token_hex(8)
key = secrets.token_bytes(32)


def docker(*args, data=None):
    return subprocess.check_output(["docker", *args], input=data).decode().strip()


def cert(name):
    args = ["openssl", "req", "-x509", "-newkey", "ec",
            "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes", "-days", "1",
            "-subj", "/CN=" + name, "-keyout", name + ".key", "-out", name + ".crt"]
    if name == "ca":
        args += ["-addext", "keyUsage=critical,keyCertSign,cRLSign"]
    else:
        args += ["-CA", "ca.crt", "-CAkey", "ca.key",
                 "-addext", "basicConstraints=critical,CA:FALSE",
                 "-addext", "keyUsage=critical,digitalSignature",
                 "-addext", "subjectAltName=IP:127.0.0.1",
                 "-addext", "extendedKeyUsage=" + ("serverAuth" if name == "server" else "clientAuth")]
    subprocess.run(args, check=True)


def call(path, status, client="device", data=None, token="", method=None):
    ctx = ssl.create_default_context(cafile="ca.crt")
    if client:
        ctx.load_cert_chain(client + ".crt", client + ".key")
    conn = http.client.HTTPSConnection("127.0.0.1", port, context=ctx, timeout=5)
    try:
        conn.request(method or ("GET" if data is None else "POST"), "/v1/" + path,
                     body=data, headers={"X-Challenge": token})
        response = conn.getresponse()
        assert response.status == status, (path, response.status)
        body = response.read()
        return json.loads(body) if body else {}
    finally:
        conn.close()


def wait_ready():
    for _ in range(50):
        try:
            assert call("session", 200)["locked"]
            return
        except (ConnectionError, http.client.RemoteDisconnected):
            time.sleep(.1)
    raise RuntimeError("no response")


with tempfile.TemporaryDirectory() as tmp:
    os.chdir(tmp)
    for name in ("ca", "server", "device", "other"):
        cert(name)
    Path("tls").mkdir()
    for name in ("ca.crt", "server.crt", "server.key", "device.crt"):
        target = Path("tls") / name
        target.write_bytes(Path(name).read_bytes())
        target.chmod(0o444)  # disposable certs inside private temp directory
    docker("volume", "create", volume)
    cid = None
    opts = ["--cap-drop=ALL", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "-v", volume + ":/data"]
    try:
        docker("run", "-i", "--rm", "--network=none", *opts, image, "init", data=key)
        docker("run", "--rm", "--network=none", "-v", volume + ":/data:ro", "fleet-tools",
               "sh", "-ec", "test -s /data/fleet.db && ! sqlite3 /data/fleet.db 'PRAGMA integrity_check'")
        Path("backup").mkdir(mode=0o755)
        cid = docker("run", "-d", *opts, "-p", "127.0.0.1::8443",
                     "-e", "FLEET_STORAGE_ID=demo", "-v", tmp + "/backup:/backups:ro",
                     "-v", tmp + "/tls:/tls:ro", image)
        port = int(docker("port", cid, "8443/tcp").split(":")[-1])
        wait_ready()
        try:
            call("session", 200, client=None)
        except (ssl.SSLError, ConnectionError):
            pass
        else:
            raise AssertionError("missing client certificate accepted")
        call("session", 403, client="other")
        call("storage", 423)
        call("summary", 423)
        call("wordfence", 423)
        call("history-page",423)
        token = call("challenge", 200, data=b"")["challenge"]
        call("unlock", 204, data=key, token=token)
        assert call("summary", 200) == {"sites": 0}
        assert call("history-page?before=0&from=0&until=0&host=0&site=0&kind=&step=",200)==dict(rows=[],more=False)
        call("history-page?from=2&until=1",400)
        call("history-page?host=-1",400)
        call("wordfence",400,data=b"bad",method="PUT")
        call("wordfence",204,data=b"synthetic-only",method="PUT")
        assert call("wordfence",200)==dict(interval_minutes=0,next_check=0,retry_at=0,index_at=0,index_count=0,manual_only=True,running=False,result="pending",checked=None,count=0)
        call("wordfence/schedule",400,data=b'{"minutes":-1}',method="PUT")
        call("wordfence/schedule",204,data=b'{"minutes":60}',method="PUT")
        cfg=call("wordfence",200)
        assert cfg["interval_minutes"]==60 and cfg["next_check"]>=int(time.time())+3595 and not cfg["manual_only"]
        call("wordfence/schedule",204,data=b'{"minutes":0}',method="PUT")
        call("wordfence",204,method="DELETE")
        call("wordfence/sync",409,data=b"")
        assert call("wordfence",200)==dict(interval_minutes=0,next_check=0,retry_at=0,index_at=0,index_count=0,manual_only=True,running=False) and call("queue",200)==[]
        print("PASS Wordfence mTLS save, status, delete, queue")
        new=call("keys?mode=generate&scope=individual",200,data=b"")
        assert new["public_key"].startswith("ssh-ed25519 ") and "PRIVATE" not in str(new)
        call("keys?mode=import&scope=default",422,data=b"not a private key")
        subprocess.run(["ssh-keygen","-q","-t","ed25519","-N","","-f","demo"],check=True)
        saved=call("keys?mode=import&scope=default",200,data=Path("demo").read_bytes())
        assert Path("demo.pub").read_text().startswith(saved["public_key"])
        assert saved["ref"]!=new["ref"]
        tmp_home=Path(tmp)/"home"
        tmp_home.mkdir()
        for _ in range(2):
            subprocess.run(["sh","-ec",new["install"]],env=dict(os.environ,HOME=str(tmp_home)),check=True)
        assert (tmp_home/".ssh/authorized_keys").read_text().count(new["public_key"])==1
        host=dict(client="Lab",address="demo.invalid",port=22,login="demo",host_key=new["public_key"],identity=new["ref"],roots=["/home/demo"],argv=["wp"])
        hid=call("hosts",202,data=json.dumps(host).encode())["id"]
        call("scan",400,data=json.dumps(dict(id=hid,root="/home/../tmp")).encode())
        call("scan",202,data=json.dumps(dict(id=hid,root="/other/wp")).encode())
        assert sorted(call("hosts",200)[0]["roots"])==["/home/demo","/other/wp"]
        edit=dict(id=hid,config_version=2,client="Demo",roots=["/other/wp"],argv=["wp"],read_metadata=True)
        for k in ("login","address","host_key","identity","port"):
            call("hosts",400,method="PUT",data=json.dumps({**edit,k:host[k]}).encode())
        assert call("hosts",202,method="PUT",data=json.dumps(edit).encode())["config_version"]==3
        call("hosts",409,method="PUT",data=json.dumps(edit).encode())
        changed=call("hosts",200)[0]
        assert changed["roots"]==edit["roots"] and changed["identity"]==host["identity"]
        reason=call("manual",409,data=json.dumps(dict(site_id=999,version=1,request_id="a"*36,action="inventory")).encode())
        assert reason=={"reason":"missing"}
        print("PASS manual discovery, edit, protected fields, version conflict")
        call("storage", 503)
        marker = Path("backup/.wp-fleet-volume")
        marker.write_text("demo\n")
        marker.chmod(0o444)
        assert call("storage", 200)["available_bytes"] > 0
        marker.unlink()
        call("storage", 503)
        docker("restart", cid)
        port = int(docker("port", cid, "8443/tcp").split(":")[-1])
        wait_ready()
        call("summary", 423)
        print("OK: container, SQLite refusal, mTLS, pin, unlock, restart")
    finally:
        if cid:
            docker("rm", "-f", cid)
        docker("volume", "rm", volume)
