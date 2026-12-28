"""Disposable SSH endpoint, synthetic bootstrap and real mTLS API, inside sbx only."""
import os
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
    proc=sp.Popen(["docker","run","-it","--name",name,"--network",prefix,"--read-only","--tmpfs","/tmp:mode=1777","--cap-drop=ALL","-v",profile+":/home/operator","wp-fleet-client-panel"],stdin=slave,stdout=slave,stderr=slave)
    os.close(slave)

def stop():
    docker("rm","-f",containers.pop())
    proc.wait(timeout=10)
    os.close(fd)

with tempfile.TemporaryDirectory() as tmp:
    try:
        docker("network","create","--internal",prefix)
        for vol in (profile,db):docker("volume","create",vol)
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
        docker("run","-d","--name",ssh,"--network",prefix,"--network-alias","target","-v",tmp+":/lab:ro","--entrypoint","sh","wpf-lab-host","-ec","mkdir -p /run/sshd /home/fleet/wp-fleet; cp /lab/install.sh /home/fleet/wp-fleet/; ssh-keygen -q -t ed25519 -N '' -f /tmp/host; exec /usr/sbin/sshd -D -e -h /tmp/host -o AllowTcpForwarding=local -o PermitOpen=127.0.0.1:8443 -o AllowUsers=fleet -o AuthenticationMethods=publickey -o AuthorizedKeysFile=/etc/ssh/lab.pub")
        containers.append(ssh)
        launch()
        expect("Enter passphrase",password)
        expect("same passphrase",password)
        expect("Adres VPS","target")
        expect("Port SSH","22")
        expect("Login SSH","fleet")
        expect("Enter passphrase",password)
        expect("Naciśnij Enter")
        pub=docker("exec",containers[-1],"cat","/home/operator/.ssh/control.pub")
        docker("exec","-i",ssh,"sh","-c","cat >/etc/ssh/lab.pub; chmod 644 /etc/ssh/lab.pub",data=pub+b"\n")
        os.write(fd,b"\n")
        expect("yes/no","yes")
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
        print("PASS interactive SSH setup, pairing, SQLCipher init, mTLS, second login")
    finally:
        for name in reversed(containers):sp.run(["docker","rm","-f",name],stdout=sp.DEVNULL)
        for vol in (profile,db):sp.run(["docker","volume","rm",vol],stdout=sp.DEVNULL)
        sp.run(["docker","network","rm",prefix],stdout=sp.DEVNULL)
