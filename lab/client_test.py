"""Disposable SSH endpoint, synthetic bootstrap and real mTLS API, inside sbx only."""
import os
import base64
import pty
import secrets
import select
import subprocess as sp
import tempfile
import time
from pathlib import Path

prefix="panel-test-"+secrets.token_hex(5)
containers=[]
profile=prefix+"-profile"
db=prefix+"-db"
original=profile
restored=prefix+"-restored"
password=secrets.token_hex(16)

def docker(*args,data=None):
    return sp.check_output(["docker",*args],input=data).strip()

def expect(text,reply=None):
    global buf
    end=time.monotonic()+25
    while text.encode() not in buf:
        if time.monotonic()>end or proc.poll() is not None:
            raise RuntimeError("Missing prompt "+text)
        if select.select([fd],[],[],.3)[0]:
            try:buf+=os.read(fd,4096)
            except OSError:raise RuntimeError("Client stopped before "+text)
    buf=buf.split(text.encode(),1)[1]
    if reply is not None:os.write(fd,reply.encode()+b"\n")

def launch():
    global fd,buf,proc
    buf=b""
    fd,slave=pty.openpty()
    name=prefix+str(len(containers))
    containers.append(name)
    proc=sp.Popen(["docker","run","-it","--name",name,"--network",prefix,"--read-only","--tmpfs","/tmp:mode=1777","--cap-drop=ALL","-v",profile+":/home/operator","-v",str(exports)+":/recovery","wp-fleet-client-panel"],stdin=slave,stdout=slave,stderr=slave)
    os.close(slave)

def stop():
    docker("rm","-f",containers.pop())
    proc.wait(timeout=10)
    os.close(fd)

with tempfile.TemporaryDirectory() as tmp:
    exports=Path(tmp)/"exports"
    exports.mkdir()
    exports.chmod(0o2777)
    try:
        docker("network","create","--internal",prefix)
        for vol in (original,restored,db):docker("volume","create",vol)
        tmp=tmp+"/tls"
        tls=Path(tmp)
        tls.mkdir()
        tls.chmod(0o755)
        sp.run(["openssl","req","-new","-x509","-newkey","ec","-pkeyopt","ec_paramgen_curve:prime256v1","-nodes","-days","1","-subj","/CN=test","-addext","subjectAltName=IP:127.0.0.1","-addext","basicConstraints=critical,CA:FALSE","-addext","extendedKeyUsage=serverAuth","-keyout",tmp+"/server.key","-out",tmp+"/server.crt"],check=True)
        (tls/"server.key").chmod(0o444)
        (tls/"server.crt").chmod(0o444)
        (tls/"install.sh").write_text("""
set -e
case $1 in
pair) cat >/tmp/device.crt ;;
public) echo 8443; cat /lab/server.crt ;;
init) cat >/tmp/test-init; for i in {1..120}; do test ! -f /tmp/ready || exit 0; sleep .2; done; exit 1;;
esac
""")
        (tls/"install.sh").chmod(0o444)
        ssh=prefix+"-ssh"
        docker("run","-d","--name",ssh,"--network",prefix,"--network-alias","target","-v",tmp+":/lab:ro","--entrypoint","sh","wpf-lab-host","-ec","mkdir -p /run/sshd /home/fleet/projekty/wp-fleet; mkdir -p /home/fleet/projekty/wp-fleet/secrets/bootstrap; touch /home/fleet/projekty/wp-fleet/secrets/bootstrap/ready; cp /lab/install.sh /home/fleet/projekty/wp-fleet/; ssh-keygen -q -t ed25519 -N '' -f /tmp/host; exec /usr/sbin/sshd -D -e -h /tmp/host -o AllowTcpForwarding=local -o PermitOpen=127.0.0.1:8443 -o AllowUsers=fleet -o AuthenticationMethods=publickey -o AuthorizedKeysFile=/etc/ssh/lab.pub")
        containers.append(ssh)
        launch()
        expect("Enter passphrase",password)
        expect("same passphrase",password)
        line=base64.b64encode(b"internal\n2222\nfleet\n/home/fleet/missing\n\n").decode()
        expect("Adres VPS","WPF1:"+line)
        expect("Użyć tych ustawień","n")
        expect("Adres VPS","target")
        expect("Port SSH","22")
        expect("Login SSH","fleet")
        expect("Enter passphrase",password)
        expect("Naciśnij Enter")
        key=docker("exec",ssh,"cat","/tmp/host.pub")
        test="""import client,hashlib,base64,json,sys
public=sys.stdin.buffer.read().split()[1]
pin=hashlib.sha256(base64.b64decode(public)).digest().hex(":")
client.public_address=lambda host,port: 'target'
def check(value,port=22):
    return client.verified_host_key(json.dumps(dict(entry="sha256-ssh-ed25519@22:demo.example="+value,address="demo.example",port=port)))
assert client.read_host_key('demo.example',22)==check(pin)
assert check(pin)['key']=="ssh-ed25519 "+public.decode()
for value,port in [(pin,2222),("00:"*31+"00",22)]:
    try:check(value,port)
    except client.HostKeyError:pass
    else:raise AssertionError()
"""
        docker("exec","-i",containers[-1],"python3","-c",test,data=key)
        print("PASS MobaXterm fingerprint against isolated SSH, mismatch and wrong port denied")
        pub=docker("exec",containers[-1],"cat","/home/operator/.ssh/control.pub")
        docker("exec","-i",ssh,"sh","-c","cat >/etc/ssh/lab.pub; chmod 644 /etc/ssh/lab.pub",data=pub+b"\n")
        os.write(fd,b"\n")
        expect("yes/no","yes")
        expect("Katalog wp-fleet","")
        expect("Podać inną ścieżkę","t")
        expect("Katalog wp-fleet","/home/fleet/projekty/wp-fleet")
        expect("Nowe hasło","short")
        expect("Powtórz hasło","short")
        expect("co najmniej 12")
        stop()
        launch()
        expect("[t/N]","n")
        expect("Enter passphrase",password)
        expect("Nowe hasło",password)
        expect("Powtórz hasło",password)
        for _ in range(80):
            if docker("exec",ssh,"sh","-c","test -s /tmp/test-init && echo ok || true"):break
            time.sleep(.2)
        cert=docker("exec",ssh,"cat","/tmp/device.crt")
        for f in ("device.crt","ca.crt"):
            (tls/f).write_bytes(cert+b"\n")
            (tls/f).chmod(0o444)
        secret=sp.check_output(["docker","exec",ssh,"cat","/tmp/test-init"])
        assert len(secret)==32
        docker("run","--rm","-i","--network","none","-v",db+":/data","wp-fleet:test","init",data=secret)
        api=prefix+"-api"
        docker("run","-d","--name",api,"--network","container:"+ssh,"-v",db+":/data","-v",tmp+":/tls:ro","wp-fleet:test")
        containers.append(api)
        containers[-1],containers[-2]=containers[-2],containers[-1]
        time.sleep(1)
        docker("exec",ssh,"touch","/tmp/ready")
        expect("Otwórz http")
        stop()
        launch()
        expect("[t/N]","n")
        expect("Enter passphrase",password)
        expect("Hasło profilu",password)
        expect("Otwórz http")
        stop()
        copies=list(exports.glob("*.wpfleet"))
        assert len(copies)==1
        snapshot=copies[0]
        data=snapshot.read_bytes()
        assert password.encode() not in data and pub not in data
        profile=restored
        launch()
        expect("Numer kopii","1")
        expect("Hasło profilu z kopii","invalid")
        expect("uszkodzona kopia")
        stop()
        snapshot.unlink()
        snapshot.write_bytes(data[:-8]+b"damaged!")
        snapshot.chmod(0o644)
        launch()
        expect("Numer kopii","1")
        expect("Hasło profilu z kopii",password)
        expect("uszkodzona kopia")
        stop()
        snapshot.write_bytes(data)
        launch()
        expect("Numer kopii","1")
        expect("Hasło profilu z kopii",password)
        expect("Odtworzono profil")
        expect("[t/N]","n")
        expect("Enter passphrase",password)
        expect("Hasło profilu",password)
        expect("Otwórz http")
        assert docker("exec",containers[-1],"cat","/home/operator/installation")==b"/home/fleet/projekty/wp-fleet"
        assert docker("exec",containers[-1],"cat","/home/operator/.ssh/control.pub")==pub
        docker("exec","-i",containers[-1],"python3","-c","import sys,recovery;from pathlib import Path;recovery.age_settings(Path.home(),sys.stdin.buffer.read())('age-create')",data=password.encode())
        stop()
        launch()
        expect("[t/N]","K")
        expect("Wpisz EKSPORT","EKSPORT")
        expect("Hasło profilu bazy",password)
        expect("Zapisano operator-backups/fleet-restore.key")
        assert (exports/"fleet-restore.key").stat().st_mode & 0o077==0
        docker("exec",containers[-1],"python3","-c","from pathlib import Path;assert Path('/recovery/fleet-restore.key').read_bytes().startswith(b'AGE-SECRET-KEY-')")
        stop()
        launch()
        expect("[t/N]","k")
        expect("Nie został nadpisany.")
        stop()
        print("PASS K export from restored operator profile without SSH, refuses overwrite")
        draft_test="""from pathlib import Path
import drafts,json,tempfile
with tempfile.TemporaryDirectory() as folder:
    profile=Path(folder)
    secret=b'test-only-password'
    save=drafts.storage(profile,secret)
    data=dict(id="a"*36,kind="host",values=dict(client="private marker",address="",identity="demo-ref",install="echo demo",installed="yes"))
    save("save-draft",json.dumps(data))
    assert b"private marker" not in (profile/"drafts.bin").read_bytes()
    restored=drafts.storage(profile,secret)
    assert restored("drafts",b"")[0]["values"]==data["values"]
    data.update(kind="config",values=dict(server="42",version="3",title="demo",directories='["/old",""]',editClient="demo",editArgv="wp",editMetadata="on"))
    restored("save-draft",json.dumps(data))
    assert drafts.storage(profile,secret)("drafts",b"")[0]["values"]==data["values"]
    data["values"]["token"]="synthetic"
    try:save("save-draft",json.dumps(data))
    except ValueError:pass
    else:raise AssertionError()
    restored("delete-draft",json.dumps({"id":data["id"]}))
    assert not restored("drafts",b"")
"""
        docker("run","--rm","--network","none","--entrypoint","python3","wp-fleet-client-panel","-c",draft_test)
        print("PASS encrypted draft persistence, field restrictions and deletion")
        print("PASS SSH custom path, pairing, mTLS, restart, backup, wrong password, damage, restore on second volume")
    finally:
        for name in reversed(containers):sp.run(["docker","rm","-f",name],stdout=sp.DEVNULL)
        for vol in (original,restored,db):sp.run(["docker","volume","rm",vol],stdout=sp.DEVNULL)
        sp.run(["docker","network","rm",prefix],stdout=sp.DEVNULL)
