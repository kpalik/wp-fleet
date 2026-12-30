"""Interactive operator container. Only the local browser talks to this bridge."""
import getpass
import base64
import hashlib
import ipaddress
import socket
import json
import os
from pathlib import Path
import re
import secrets
import subprocess as sp
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import quote

import fleetctl
import updater
import shlex

HOST = "127.0.0.1:18765"
ALIAS = "fleet-control"
BUNDLE = Path(__file__).resolve().parent
WEB = BUNDLE / "web"
CLIENT_VERSION = int(json.loads((BUNDLE / "client-release.json").read_bytes())["version"])
CLIENT_LABEL = f"Klient {CLIENT_VERSION:03}"
CLIENT_SOURCE = "Aktualizacja z wolumenu Docker" if BUNDLE.parent == Path("/updates") else "Wersja z paczki startowej"


def connection_info(line):
    if len(line)>8192:
        raise ValueError("Za długi kod konfiguracji.")
    try:
        values=base64.b64decode(line[5:],validate=True).decode().split("\n")
        host,port,user,directory,fingerprint,end=values
        if (end or not directory.startswith("/") or not all(v.isprintable() for v in values if v)
                or (fingerprint and not re.fullmatch(r"SHA256:[a-zA-Z0-9+/]{43}",fingerprint))):
            raise ValueError()
        return host,int(port),user,directory,fingerprint
    except ValueError as exc:
        raise ValueError("Niepoprawna linia WPF1. Skopiuj ją ponownie z zaufanej sesji SSH.") from exc


def configure(folder):
    stored=folder.parent/"installation"
    directory=stored.read_text() if stored.exists() else None
    fingerprint=None
    change_path=False
    config = folder / "config"
    identity = folder / "control"
    if not identity.exists():
        print("Utwórz klucz SSH tego urządzenia. Ustaw silne hasło klucza.")
        sp.run(["ssh-keygen","-t","ed25519","-C","wp-fleet-panel","-f",str(identity)],check=True)
    def unprotected():
        return sp.run(["ssh-keygen","-y","-P","","-f",str(identity)],capture_output=True).returncode==0
    if unprotected():
        print("Klucz SSH wymaga hasła. Ustaw je teraz.")
        sp.run(["ssh-keygen","-p","-f",str(identity)],check=True)
        if unprotected():
            raise ValueError("Brak hasła klucza SSH.")
    modify=not config.exists()
    if not modify:
        print("Zapisany katalog VPS:", directory or "do ustalenia")
        print("K – eksport prywatnego klucza age bez połączenia z VPS. Enter – uruchom panel.")
        mode=input("Zmienić konfigurację WP Fleet? [t/N] lub K dla eksportu: ").strip().lower()
        if mode=="k":
            import recovery
            ok=recovery.export_prompt(folder.parent)
            input("Naciśnij Enter, aby zakończyć.")
            raise SystemExit(0 if ok else 1)
        if mode=="t":
            choice=input("1 – katalog, 2 – dane SSH, 3 – oba [1]: ").strip() or "1"
            if choice not in ("1","2","3"):
                raise ValueError("Niepoprawny wybór.")
            modify=choice in ("2","3")
            change_path=choice in ("1","3")
    if modify:
        host=input("Adres VPS lub linia WPF1 z instalatora: ").strip()
        if host.startswith("WPF1:"):
            host,port,user,directory,fingerprint=connection_info(host)
            change_path=True
            print(f"Konto {user} na {host}, SSH {port}, katalog {directory}")
            print("Sprawdź adres i port z zewnątrz, szczególnie przy NAT.")
            if input("Użyć tych ustawień? [t/N] ").lower()!="t":
                host=input(f"Adres VPS [{host}]: ").strip() or host
                port=int(input(f"Port SSH [{port}]: ") or port)
                user=input(f"Login SSH [{user}]: ").strip() or user
        else:
            port=int(input("Port SSH [22]: ") or "22")
            user=input("Login SSH konta instalującego WP Fleet: ").strip()
        if not (re.fullmatch(r"[a-zA-Z0-9:][a-zA-Z0-9.:-]*",host)
                and re.fullmatch(r"[a-zA-Z0-9_][a-zA-Z0-9_.-]*",user) and 1<=port<=65535):
            raise ValueError("Sprawdź adres, login i port.")
        config.write_text(f"""Host {ALIAS}
    HostName {host}
    User {user}
    Port {port}
    IdentityFile ~/.ssh/control
    IdentitiesOnly yes
    ForwardAgent no
    ConnectTimeout 12
    ServerAliveInterval 30
    ServerAliveCountMax 3
""")
    if sp.run(["ssh-add",str(identity)]).returncode:
        raise RuntimeError("Nie udało się odblokować klucza SSH. Sprawdź hasło klucza.")


    return directory,fingerprint,change_path


def authorize(folder,fingerprint):
    key=(folder/"control.pub").read_text().strip()
    if not re.fullmatch(r"ssh-ed25519 [A-Za-z0-9+/=]+ wp-fleet-panel",key):
        raise ValueError("Nieprawidłowy klucz publiczny.")
    print("W istniejącej sesji VPS wykonaj poniższą komendę na koncie instalacji:")
    print(f"(umask 077; mkdir -p ~/.ssh && touch ~/.ssh/authorized_keys && (grep -qxF '{key}' ~/.ssh/authorized_keys || printf '\\n%s\\n' '{key}' >> ~/.ssh/authorized_keys))")
    if fingerprint:
        print("Oczekiwany odcisk z instalatora:",fingerprint)
    print("Sprawdź odcisk hosta na VPS poleceniem: ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub")
    input("Naciśnij Enter. Przy pierwszym połączeniu wpisz yes tylko gdy odcisk SHA256 jest zgodny. ")
    result=sp.run(["ssh","-o","StrictHostKeyChecking=ask","-o","HostKeyAlgorithms=ssh-ed25519",
            "-o","PreferredAuthentications=publickey","-T",ALIAS,"true"])
    if result.returncode:
        raise RuntimeError(f"Test logowania SSH nie powiódł się (kod {result.returncode}). Sprawdź konto, klucz i odcisk hosta.")
    print("Logowanie SSH działa.")


def shell_path(directory):
    if directory.startswith("~/"):
        directory=directory[2:]
    if not directory or not directory.isprintable():
        raise ValueError("Nieprawidłowy katalog.")
    return ('' if directory.startswith('/') else '"$HOME"/')+shlex.quote(directory)


def remember(directory):
    temp=Path.home()/"installation.new"
    temp.write_text(directory)
    temp.replace(Path.home()/"installation")


def installation(default=None,ask=True):
    command=fleetctl.ssh(ALIAS)
    def check(directory):
        prefix=shell_path(directory)
        probe='cd '+prefix+' 2>/dev/null && test -r ./install.sh && test -f ./secrets/bootstrap/ready'
        status=sp.run(command+[probe],stdout=sp.DEVNULL).returncode
        if status==255:
            raise RuntimeError("Przerwano połączenie SSH podczas sprawdzania katalogu.")
        return prefix if status==0 else None

    while True:
        directory=default
        if ask or not directory:
            directory=input(f"Katalog wp-fleet na VPS [{default or '~/wp-fleet'}]: ").strip() or default or "~/wp-fleet"
        ask=True
        prefix=check(directory)
        if prefix:
            remember(directory)
            print("Znaleziono gotową instalację:",directory)
            break
        print("Brak dostępu do install.sh lub secrets/bootstrap/ready. Na VPS wykonaj pwd w katalogu instalacji.")
        if input("Podać inną ścieżkę? [T/n] ").lower()=="n":
            raise RuntimeError("Anulowano parowanie.")
    def run(alias,action,payload=b""):
        if action not in ("pair","public","init"):
            raise ValueError("Nieobsługiwana operacja.")
        try:
            return sp.check_output(fleetctl.ssh(alias)+['cd '+prefix+' && bash ./install.sh '+action],input=payload)
        except sp.CalledProcessError as e:
            raise RuntimeError(f"VPS: etap {action} nie powiódł się (kod {e.returncode}). Zachowaj profil. Sprawdź komunikat VPS powyżej.") from e
    return run


class HostKeyError(RuntimeError):
    pass


def public_address(host,port):
    records=socket.getaddrinfo(host,port,type=socket.SOCK_STREAM)
    for record in records:
        addr=ipaddress.ip_address(record[4][0])
        if (addr.is_global and not addr.is_multicast and not addr.is_reserved
                and str(addr)!="168.63.129.16"):
            return str(addr)
    raise HostKeyError("Wymagany jest publiczny adres hostingu SSH.")


def verified_host_key(body):
    """Match one SSH endpoint to a previously trusted MobaXterm fingerprint."""
    data=json.loads(body)
    entry=re.fullmatch(r"sha256-ssh-ed25519@([0-9]{1,5}):([a-z0-9][a-z0-9.-]{0,252})=([a-f0-9]{2}(?::[a-f0-9]{2}){31})",
                       data["entry"].strip(),re.I)
    if not entry:
        raise HostKeyError("Wklej jedną linię sha256-ssh-ed25519@ z sekcji SSH_Hostkeys.")
    host=entry[2].lower()
    port=int(entry[1])
    if host!=data["address"].strip().lower() or port!=data["port"] or not 1<=port<=65535:
        raise HostKeyError("Adres lub port w MobaXterm nie zgadza się z formularzem.")
    return read_host_key(host,port,bytes.fromhex(entry[3].replace(":","")))


def read_host_key(host,port,expected=None):
    if (not re.fullmatch(r"[a-z0-9][a-z0-9.-]{0,252}",host)
            or type(port) is not int or not 1<=port<=65535):
        raise HostKeyError("Podaj adres hostingu i prawidłowy port SSH.")
    try:
        addr=public_address(host,port)
        result=sp.run(["ssh-keyscan","-T","6","-t","ed25519","-p",str(port),addr],
                      capture_output=True,timeout=10,stdin=sp.DEVNULL,check=True)
        row,=[r for r in result.stdout.splitlines() if r.strip() and not r.startswith(b"#")]
        _,kind,key=row.split()
        raw=base64.b64decode(key,validate=True)
        if kind!=b"ssh-ed25519" or len(raw)!=51 or not raw.startswith(b"\0\0\0\x0bssh-ed25519\0\0\0\x20"):
            raise ValueError()
    except (OSError,ValueError,sp.SubprocessError) as exc:
        raise HostKeyError("Nie udało się odczytać publicznego klucza Ed25519 z tego komputera. Sprawdź adres, port i dostęp SSH.") from exc
    if expected is not None and not secrets.compare_digest(hashlib.sha256(raw).digest(),expected):
        raise HostKeyError("Niezgodny odcisk SSH! Nie zapisano klucza. Sprawdź tożsamość hosta niezależnym kanałem.")
    return {"key":"ssh-ed25519 "+key.decode("ascii")}


def handler(api, unlock, code, update=None, drafts=None, age=None):
    class Panel(BaseHTTPRequestHandler):
        def log_message(self,*args):
            pass

        def send(self,status,data=b"",mime="application/json"):
            self.send_response(status)
            self.send_header("Content-Type",mime+"; charset=utf-8")
            self.send_header("Cache-Control","no-store")
            self.send_header("Content-Security-Policy","default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
            self.send_header("X-Content-Type-Options","nosniff")
            self.send_header("Referrer-Policy","no-referrer")
            self.send_header("Content-Length",str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        def do_GET(self):
            if self.headers.get("Host")!=HOST:
                return self.send(403)
            page={"/":("index.html","text/html"),"/app.js":("app.js","text/javascript"),"/style.css":("style.css","text/css")}.get(self.path)
            if not page:
                return self.send(404)
            content=(WEB/page[0]).read_bytes()
            if page[0]=="index.html":
                content=content.replace(b"{{client_label}}",CLIENT_LABEL.encode()).replace(b"{{client_source}}",CLIENT_SOURCE.encode())
            self.send(200,content,page[1])

        def do_POST(self):
            if (self.headers.get("Host")!=HOST or self.headers.get("Origin")!="http://"+HOST
                    or not secrets.compare_digest(self.headers.get("Authorization","").encode(),("Bearer "+code).encode())):
                return self.send(403)
            try:
                size=int(self.headers.get("Content-Length","0"))
                if not 0<=size<=65536:
                    return self.send(413)
                body=self.rfile.read(size)
                action=self.path[1:]
                if action in ("sites","hosts","queue","session","profiles","wordfence"):
                    value=api("GET",action)
                elif re.fullmatch(r"(?:details|execution)\?id=[1-9][0-9]*|history\?before=[0-9]{1,19}|backups\?before=[0-9]{1,19}&site=[0-9]{1,19}",action):
                    value=api("GET",action)
                elif re.fullmatch(r"history-page\?before=[0-9]{1,19}&from=[0-9]{1,19}&until=[0-9]{1,19}&host=[0-9]{1,19}&site=[0-9]{1,19}&kind=[a-z_]{0,40}&step=[a-z_]{0,40}",action):
                    value=api("GET",action)
                elif action in ("version","upgrade") and update:
                    value=update(action,body)
                elif action in ("verify-host","first-contact"):
                    if api("GET","session")["locked"]:
                        return self.send(403)
                    if action=="first-contact":
                        data=json.loads(body)
                        value=read_host_key(data["address"].strip().lower(),data["port"])
                    else:
                        value=verified_host_key(body)
                elif action in ("drafts","save-draft","delete-draft") and drafts:
                    if api("GET","session")["locked"]:
                        return self.send(423,b'{"error":"Odblokuj najpierw baze."}')
                    try:
                        value=drafts(action,body)
                    except Exception:
                        return self.send(409,json.dumps({"error":"Nie udało się odczytać lub zapisać szkiców. Sprawdź rozmiar danych i profil."}).encode())
                elif action in ("age-status","age-create") and age:
                    if api("GET","session")["locked"]:
                        return self.send(423,b'{"error":"Odblokuj najpierw baze."}')
                    try:
                        value=age(action)
                    except Exception:
                        return self.send(409,json.dumps({"error":"Nie potwierdzono kopii klucza age. Sprawdź profil i zapis do operator-backups. Ponów próbę z tym samym profilem."}).encode())
                elif action=="suggest":
                    value=api("GET","hosting?hostname="+quote(body.decode(),safe=""))
                elif action=="feed-schedule":
                    value=api("PUT","wordfence/schedule",body)
                elif action=="sync-feed":
                    value=api("POST","wordfence/sync",b"")
                elif action=="manual":
                    value=api("POST","manual",body)
                elif action=="unlock":
                    value=api("POST","unlock",unlock(),api("POST","challenge")["challenge"])
                elif action=="lock-idle":
                    value=updater.lock_idle(api)
                elif action=="lock":
                    value=api("POST","lock")
                elif action=="edit-host":
                    value=api("PUT","hosts",body)
                elif action=="scan":
                    value=api("POST","scan",body)
                elif action=="generate":
                    value=api("POST","keys?scope=individual&mode=generate",b"")
                elif action in ("add","automation","set-key","forget"):
                    method,path={"add":("POST","hosts"),"automation":("PUT","automation"),
                                 "set-key":("PUT","wordfence"),"forget":("DELETE","wordfence")}[action]
                    value=api(method,path,body)
                else:
                    return self.send(404)
                self.send(200,json.dumps(value).encode())
            except (updater.UpdateError,HostKeyError) as exc:
                self.send(409,json.dumps({"error":str(exc)}).encode())
            except Exception as exc:
                message=str(exc) if re.fullmatch(r"API HTTP [0-9]{3}|manual_[a-z_]{1,32}",str(exc)) else "Sprawdź połączenie z VPS i ustawienia."
                self.send(502,json.dumps({"error":message}).encode())
    return Panel


def main():
    import recovery
    import drafts
    os.umask(0o077)
    home=Path.home()
    profile=home/"profile"
    folder=home/".ssh"
    recovery.offer(home)
    directory,fingerprint,ask=configure(folder)
    if not (profile/"initialized").exists():
        print("Parowanie dotyczy nowej instalacji. Przy istniejącej bazie odzyskaj oryginalny profil.")
        if ask or not directory or not (folder/"known_hosts").exists():
            authorize(folder,fingerprint)
        runner=installation(directory,ask)
        password=getpass.getpass("Nowe hasło profilu bazy (min. 12 znaków): ").encode()
        if password!=getpass.getpass("Powtórz hasło profilu: ").encode():
            raise ValueError("Hasła różnią się.")
        fleetctl.pair(ALIAS,profile,password,runner)
    else:
        if ask:
            installation(directory)
        elif not directory:
            # 011 stored only the API port. Identify its installation by the TLS mount.
            query="""docker inspect -f '{{range .Mounts}}{{if eq .Destination "/tls"}}{{.Source}}{{end}}{{end}}' wp-fleet-local"""
            try:
                result=sp.run(fleetctl.ssh(ALIAS)+[query],capture_output=True,timeout=25)
                mount=result.stdout.decode(errors="replace").strip() if result.returncode==0 else ""
            except sp.TimeoutExpired:
                mount=""
            suffix="/secrets/bootstrap/tls"
            if mount.startswith("/") and mount.endswith(suffix) and mount.isprintable():
                remember(mount[:-len(suffix)])
                print("Zapamiętano katalog z konfiguracji VPS:",mount[:-len(suffix)])
            else:
                print("Brak ścieżki do aktualizacji. Ustaw ją przy kolejnym starcie wybierając zmianę konfiguracji.")
        password=getpass.getpass("Hasło profilu bazy: ").encode()
    try:
        if len(fleetctl.decrypt(profile,password))!=32:
            raise ValueError("Błędny klucz bazy.")
    except sp.CalledProcessError as exc:
        raise RuntimeError("Sprawdź hasło profilu bazy i integralność plików profilu.") from exc
    try:
        recovery.save(home,password)
    except (OSError,ValueError) as exc:
        print("UWAGA: kopia profilu nie została zapisana. Sprawdź miejsce i uprawnienia operator-backups.",type(exc).__name__)
    with fleetctl.tunnel(ALIAS,int((profile/"port").read_text())) as port:
        api=fleetctl.request(port,profile,password)
        api("GET","session")
        code=secrets.token_urlsafe(24)
        with HTTPServer(("0.0.0.0",18765),handler(api,lambda:fleetctl.decrypt(profile,password),code,updater.controller(api,ALIAS,shell_path),drafts.storage(profile,password),recovery.age_settings(home,password))) as server:
            print("Otwórz http://"+HOST+" i wklej kod tej sesji:",code)
            print("Zatrzymanie klienta: Ctrl+C. Przechowuj kopię profilu również poza tym komputerem.")
            server.serve_forever()


if __name__=="__main__":
    try:
        main()
    except KeyboardInterrupt:
        pass
    except (OSError,ValueError,RuntimeError,sp.CalledProcessError,EOFError) as exc:
        print(type(exc).__name__,getattr(exc,"reason",""))
        print("Nie uruchomiono panelu.",str(exc) if isinstance(exc,(ValueError,RuntimeError)) else "Sprawdź hasła, dostęp SSH i katalog ~/wp-fleet na VPS.")
        raise SystemExit(1)
