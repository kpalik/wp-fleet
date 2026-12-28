"""Interactive operator container. Only the local browser talks to this bridge."""
import getpass
import json
import os
from pathlib import Path
import re
import secrets
import subprocess as sp
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import quote

import fleetctl

HOST = "127.0.0.1:18765"
ALIAS = "fleet-control"
WEB = Path(__file__).parent / "web"


def configure(folder):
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
        host=input("Adres VPS (bez ssh:// i portu): ").strip()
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
    sp.run(["ssh-add",str(identity)],check=True)


def authorize(folder):
    key=(folder/"control.pub").read_text().strip()
    if not re.fullmatch(r"ssh-ed25519 [A-Za-z0-9+/=]+ wp-fleet-panel",key):
        raise ValueError("Nieprawidłowy klucz publiczny.")
    print("W istniejącej sesji VPS wykonaj poniższą komendę na koncie instalacji:")
    print(f"(umask 077; mkdir -p ~/.ssh && touch ~/.ssh/authorized_keys && (grep -qxF '{key}' ~/.ssh/authorized_keys || printf '\\n%s\\n' '{key}' >> ~/.ssh/authorized_keys))")
    print("Sprawdź odcisk hosta na VPS poleceniem: ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub")
    input("Naciśnij Enter. Przy pierwszym połączeniu wpisz yes tylko gdy odcisk SHA256 jest zgodny. ")
    sp.run(["ssh","-o","StrictHostKeyChecking=ask","-o","HostKeyAlgorithms=ssh-ed25519",
            "-o","PreferredAuthentications=publickey","-T",ALIAS,"test -f wp-fleet/install.sh"],check=True)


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
    os.umask(0o077)
    home=Path.home()
    profile=home/"profile"
    folder=home/".ssh"
    configure(folder)
    if not (profile/"initialized").exists():
        print("Parowanie dotyczy nowej instalacji. Przy istniejącej bazie odzyskaj oryginalny profil.")
        authorize(folder)
        password=getpass.getpass("Nowe hasło profilu bazy (min. 12 znaków): ").encode()
        if password!=getpass.getpass("Powtórz hasło profilu: ").encode():
            raise ValueError("Hasła różnią się.")
        fleetctl.pair(ALIAS,profile,password)
    else:
        password=getpass.getpass("Hasło profilu bazy: ").encode()
    with fleetctl.tunnel(ALIAS,int((profile/"port").read_text())) as port:
        api=fleetctl.request(port,profile,password)
        api("GET","session")
        code=secrets.token_urlsafe(24)
        with HTTPServer(("0.0.0.0",18765),handler(api,lambda:fleetctl.decrypt(profile,password),code)) as server:
            print("Otwórz http://"+HOST+" i wklej kod tej sesji:",code)
            print("Zatrzymanie klienta: Ctrl+C. Zachowaj kopię wolumenu wp-fleet-operator.")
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
