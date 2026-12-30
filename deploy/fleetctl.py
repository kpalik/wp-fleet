"""Local pilot client for Python 3, OpenSSL and OpenSSH on Ubuntu/WSL."""
import argparse
import getpass
import http.client
import json
import os
from pathlib import Path
import re
import secrets
import socket
import ssl
import subprocess as sp
import tempfile
import time
from contextlib import contextmanager


def ssh(alias):
    return ["ssh","-o","StrictHostKeyChecking=yes","-o","ForwardAgent=no",
            "-o","BatchMode=yes","-o","ClearAllForwardings=yes","-T",alias]


def remote(alias, action, payload=b""):
    return sp.check_output(ssh(alias)+["bash wp-fleet/install.sh "+action],input=payload)


def decrypt(where, password):
    return sp.check_output(["openssl","pkeyutl","-decrypt","-inkey",str(where/"device.key"),
        "-passin","stdin","-in",str(where/"database.wrap"),"-pkeyopt","rsa_padding_mode:oaep",
        "-pkeyopt","rsa_oaep_md:sha256"],input=password+b"\n")


def pair(alias, where, password, run=None):
    run = run or remote
    if len(password)<12:
        raise ValueError("Użyj co najmniej 12 znaków.")
    where.mkdir(parents=True,mode=0o700,exist_ok=True)
    key=where/"device.key"
    cert=where/"device.crt"
    wrapped=where/"database.wrap"
    if not key.exists() and not cert.exists() and not wrapped.exists():
        sp.run(["openssl","req","-new","-x509","-newkey","rsa:3072","-days","365",
                "-passout","stdin","-subj","/CN=fleet-operator","-addext","basicConstraints=critical,CA:FALSE",
                "-addext","keyUsage=critical,digitalSignature","-addext","extendedKeyUsage=clientAuth",
                "-keyout",str(key),"-out",str(cert)],input=password+b"\n",check=True,stderr=sp.DEVNULL)
        sp.run(["openssl","pkeyutl","-encrypt","-certin","-inkey",str(cert),
                "-pkeyopt","rsa_padding_mode:oaep","-pkeyopt","rsa_oaep_md:sha256",
                "-out",str(wrapped)],input=secrets.token_bytes(32),check=True)
    secret=decrypt(where,password)
    if not (where/"server.crt").exists():
        run(alias,"pair",cert.read_bytes())
        port,server=run(alias,"public").split(b"\n",1)
        if not 1024<=int(port)<=65535 or not server.startswith(b"-----BEGIN CERTIFICATE-----"):
            raise ValueError("Błędna odpowiedź serwera.")
        (where/"port").write_text(str(int(port)))
        (where/"server.crt").write_bytes(server)
    if not (where/"initialized").exists():
        run(alias,"init",secret)
        (where/"initialized").touch()


@contextmanager
def tunnel(alias, remote_port):
    with socket.socket() as test:
        test.bind(("127.0.0.1",0))
        port=test.getsockname()[1]
    command=["ssh","-NT","-o","BatchMode=yes","-o","StrictHostKeyChecking=yes","-o","ForwardAgent=no",
             "-o","ExitOnForwardFailure=yes","-L",f"127.0.0.1:{port}:127.0.0.1:{remote_port}",alias]
    with sp.Popen(command) as proc:
        try:
            for _ in range(80):
                if proc.poll() is not None:
                    raise RuntimeError("Tunel SSH nie wystartował.")
                try:
                    with socket.create_connection(("127.0.0.1",port),timeout=.3):
                        break
                except OSError:
                    time.sleep(.15)
            else:
                raise TimeoutError("Brak tunelu SSH.")
            yield port
        finally:
            proc.terminate()


def request(port,where,password):
    ctx=ssl.create_default_context(cafile=str(where/"server.crt"))
    ctx.load_cert_chain(where/"device.crt",where/"device.key",password=password)
    def call(method,path,body=None,token=""):
        conn=http.client.HTTPSConnection("127.0.0.1",port,context=ctx,timeout=35)
        try:
            conn.request(method,"/v1/"+path,body=body,headers={"X-Challenge":token})
            resp=conn.getresponse()
            data=resp.read()
            if path=="manual" and resp.status==409 and data:
                reason=json.loads(data).get("reason","")
                if re.fullmatch("[a-z_]{1,32}",reason):
                    raise RuntimeError("manual_"+reason)
            if resp.status>=400:
                raise RuntimeError(f"API HTTP {resp.status}")
            return json.loads(data) if data else {}
        finally:
            conn.close()
    return call


def read_identity(path):
    # Work on an isolated copy in RAM. Never rewrite the operator's key.
    if not Path("/dev/shm").is_dir():
        raise RuntimeError("Wymagany Linux z /dev/shm.")
    if path.stat().st_size>65536:
        raise ValueError("Nieprawidłowy rozmiar klucza.")
    with tempfile.TemporaryDirectory(dir="/dev/shm") as temp:
        copy=Path(temp)/"identity"
        copy.write_bytes(path.read_bytes())
        copy.chmod(0o600)
        probe=sp.run(["ssh-keygen","-y","-P","","-f",str(copy)],capture_output=True)
        if probe.returncode:
            sp.run(["ssh-keygen","-p","-N","","-f",str(copy)],check=True)
        sp.run(["ssh-keygen","-y","-P","","-f",str(copy)],stdout=sp.DEVNULL,check=True)
        return copy.read_bytes()


def main():
    os.umask(0o077)
    parser=argparse.ArgumentParser()
    parser.add_argument("action",choices=["pair","status","unlock","lock","sites","hosts","generate","import","ui"])
    parser.add_argument("alias")
    parser.add_argument("--key",type=Path)
    parser.add_argument("--default",action="store_true")
    args=parser.parse_args()
    if not re.fullmatch("[a-zA-Z0-9][a-zA-Z0-9._-]*",args.alias):
        parser.error("Podaj alias z ~/.ssh/config")
    where=Path.home()/".local/share/wp-fleet"/args.alias
    password=getpass.getpass("Hasło lokalnego profilu WP Fleet: ").encode()
    if args.action=="pair":
        if password!=getpass.getpass("Powtórz hasło: ").encode():
            parser.error("Hasła nie są identyczne")
        pair(args.alias,where,password)
    with tunnel(args.alias,int((where/"port").read_text())) as port:
        call=request(port,where,password)
        if args.action=="ui":
            from panel import show
            show(call,lambda:decrypt(where,password),read_identity)
            return
        if args.action=="unlock":
            token=call("POST","challenge")["challenge"]
            call("POST","unlock",decrypt(where,password),token)
        elif args.action=="lock":
            call("POST","lock")
        elif args.action in ("import","generate"):
            if args.action=="import" and not args.key:
                parser.error("Podaj --key PLIK")
            body=read_identity(args.key) if args.action=="import" else b""
            scope="default" if args.default else "individual"
            info=call("POST","keys?mode="+args.action+"&scope="+scope,body)
            print(info["ref"],info["fingerprint"],info["public_key"],info["install"],sep="\n")
            return
        print(json.dumps(call("GET",args.action if args.action in ("sites","hosts") else "session"),indent=2))


if __name__=="__main__":
    main()
