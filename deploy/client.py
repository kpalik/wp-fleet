"""Interactive operator container. Only the local browser talks to this bridge."""
import getpass
import base64
import json
import os
from pathlib import Path
import re
import secrets
import subprocess as sp
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import quote

import fleetctl
import shlex

HOST = "127.0.0.1:18765"
ALIAS = "fleet-control"
WEB = Path(__file__).parent / "web"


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
    directory=None
    fingerprint=None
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
    if not config.exists() or input("Zmienić adres, port lub login tego samego VPS? [t/N] ").lower()=="t":
        host=input("Adres VPS lub linia WPF1 z instalatora: ").strip()
        if host.startswith("WPF1:"):
            host,port,user,directory,fingerprint=connection_info(host)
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


    return directory,fingerprint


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


def installation(default=None):
    command=fleetctl.ssh(ALIAS)
    def check(directory):
        if directory.startswith("~/"):
            directory=directory[2:]
        if not directory or any(ord(c)<32 for c in directory):
            raise ValueError("Nieprawidłowy katalog.")
        prefix=('' if directory.startswith('/') else '"$HOME"/')+shlex.quote(directory)
        probe='cd '+prefix+' 2>/dev/null && test -r ./install.sh && test -f ./secrets/bootstrap/ready'
        status=sp.run(command+[probe],stdout=sp.DEVNULL).returncode
        if status==255:
            raise RuntimeError("Przerwano połączenie SSH podczas sprawdzania katalogu.")
        return prefix if status==0 else None

    while True:
        directory=input(f"Katalog wp-fleet na VPS [{default or '~/wp-fleet'}]: ").strip() or default or "~/wp-fleet"
        prefix=check(directory)
        if prefix:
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


def handler(api, unlock, code):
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
            self.send(200,(WEB/page[0]).read_bytes(),page[1])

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
                elif re.fullmatch(r"(details|execution)\?id=[1-9][0-9]*",action):
                    value=api("GET",action)
                elif action=="suggest":
                    value=api("GET","hosting?hostname="+quote(body.decode(),safe=""))
                elif action=="unlock":
                    value=api("POST","unlock",unlock(),api("POST","challenge")["challenge"])
                elif action=="lock":
                    value=api("POST","lock")
                elif action=="generate":
                    value=api("POST","keys?scope=individual&mode=generate",b"")
                elif action in ("add","automation","set-key","forget"):
                    method,path={"add":("POST","hosts"),"automation":("PUT","automation"),
                                 "set-key":("PUT","wordfence"),"forget":("DELETE","wordfence")}[action]
                    value=api(method,path,body)
                else:
                    return self.send(404)
                self.send(200,json.dumps(value).encode())
            except Exception as exc:
                message=str(exc) if re.fullmatch(r"API HTTP [0-9]{3}",str(exc)) else "Sprawdź połączenie z VPS i ustawienia."
                self.send(502,json.dumps({"error":message}).encode())
    return Panel


def main():
    import recovery
    os.umask(0o077)
    home=Path.home()
    profile=home/"profile"
    folder=home/".ssh"
    recovery.offer(home)
    directory,fingerprint=configure(folder)
    if not (profile/"initialized").exists():
        print("Parowanie dotyczy nowej instalacji. Przy istniejącej bazie odzyskaj oryginalny profil.")
        authorize(folder,fingerprint)
        runner=installation(directory)
        password=getpass.getpass("Nowe hasło profilu bazy (min. 12 znaków): ").encode()
        if password!=getpass.getpass("Powtórz hasło profilu: ").encode():
            raise ValueError("Hasła różnią się.")
        fleetctl.pair(ALIAS,profile,password,runner)
    else:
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
        with HTTPServer(("0.0.0.0",18765),handler(api,lambda:fleetctl.decrypt(profile,password),code)) as server:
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
