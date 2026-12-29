"""Authenticated portable snapshots. No arbitrary archive paths or SSH directives."""
from base64 import b64decode, b64encode, urlsafe_b64encode
from datetime import datetime, timezone
from getpass import getpass
import json
from cryptography.hazmat.primitives.asymmetric.x25519 import X25519PrivateKey
import os
from pathlib import Path
import re
import secrets
import tempfile

from cryptography.fernet import Fernet, InvalidToken
from cryptography.hazmat.primitives.kdf.scrypt import Scrypt

DEST = Path("/recovery")
MAGIC = b"WP-FLEET-OPERATOR-1\n"
FILES = (".ssh/config",".ssh/control",".ssh/control.pub",".ssh/known_hosts",
         "profile/device.key","profile/device.crt","profile/database.wrap",
         "profile/port","profile/server.crt","profile/initialized")
OPTIONAL=("installation","profile/drafts.bin","profile/age.bin")
LIMIT = 1024*1024


def cipher(password, salt):
    derived = Scrypt(salt=salt, length=32, n=2**17, r=8, p=1).derive(password)
    return Fernet(urlsafe_b64encode(derived))


def load(path, password):
    if path.is_symlink() or not path.is_file() or path.stat().st_size>LIMIT:
        raise ValueError("Nieprawidłowy plik kopii.")
    with path.open("rb") as src:
        if src.read(len(MAGIC)) != MAGIC:
            raise ValueError("Nieznany format kopii.")
        salt=src.read(16)
        try:
            return cipher(password,salt).decrypt(src.read(LIMIT+1))
        except InvalidToken as exc:
            raise ValueError("Błędne hasło profilu lub uszkodzona kopia. Nie zmieniono profilu.") from exc


def snapshots():
    return sorted((p for p in DEST.glob("*.wpfleet") if not p.is_symlink()
                   and re.fullmatch(r"[a-zA-Z0-9._-]{1,120}\.wpfleet",p.name)),reverse=True)


def save(home,password):
    fields=FILES+tuple(f for f in OPTIONAL if (home/f).exists())
    payload=json.dumps({f:b64encode((home/f).read_bytes()).decode() for f in fields},
                       separators=(",",":")).encode()
    existing=snapshots()
    if existing:
        try:
            if load(existing[0],password)==payload:
                print("Kopia profilu aktualna:",existing[0].name)
                return existing[0].name
        except (ValueError,OSError):
            pass
    stamp=datetime.now(timezone.utc).strftime("%Y%m%d-%H%M%S")
    target=DEST/("operator-"+stamp+"-"+secrets.token_hex(4)+".wpfleet")
    salt=secrets.token_bytes(16)
    data=MAGIC+salt+cipher(password,salt).encrypt(payload)
    if len(data)>LIMIT:
        raise ValueError("Za duży profil.")
    with tempfile.NamedTemporaryFile(dir=DEST,delete=False,suffix=".partial") as out:
        temp=Path(out.name)
        try:
            out.write(data)
            out.flush()
            os.fsync(out.fileno())
            out.close()
            if load(temp,password)!=payload:
                raise ValueError("Błąd weryfikacji kopii.")
            temp.chmod(0o640)
            temp.replace(target)
        finally:
            temp.unlink(missing_ok=True)
    print("Zapisano szyfrowaną kopię profilu w operator-backups/"+target.name)
    return target.name


def empty(home):
    return not (home/"installation").exists() and not (home/"profile").exists() and not any((home/".ssh").iterdir())


def restore(home,source,password):
    if not empty(home):
        raise ValueError("Odtwarzanie wymaga pustego profilu.")
    try:
        record=json.loads(load(source,password))
        if not isinstance(record,dict) or not set(FILES)<=set(record)<=set(FILES+OPTIONAL):
            raise ValueError("Niekompletna kopia.")
        files={f:b64decode(record[f],validate=True) for f in record}
        if "profile/age.bin" in files:
            age_private(files["profile/age.bin"],password)
        if "installation" in files and not files["installation"].decode().isprintable():
            raise ValueError("Niepoprawna ścieżka instalacji.")
    except (TypeError,json.JSONDecodeError) as exc:
        raise ValueError("Błędny format profilu.") from exc
    # A portable snapshot must never introduce ProxyCommand, Include, Match etc.
    if not re.fullmatch(rb"Host fleet-control\n    HostName [a-zA-Z0-9:][a-zA-Z0-9.:-]*\n"
                        rb"    User [a-zA-Z0-9_][a-zA-Z0-9_.-]*\n    Port [0-9]{1,5}\n"
                        rb"    IdentityFile ~/.ssh/control\n    IdentitiesOnly yes\n"
                        rb"    ForwardAgent no\n    ConnectTimeout 12\n    ServerAliveInterval 30\n"
                        rb"    ServerAliveCountMax 3\n",files[".ssh/config"]):
        raise ValueError("Nieobsługiwana konfiguracja SSH.")
    if not 1024<=int(files["profile/port"])<=65535 or not files[".ssh/known_hosts"].strip():
        raise ValueError("Błędne dane serwera.")
    with tempfile.TemporaryDirectory(dir=home) as tmp:
        stage=Path(tmp)
        for f,content in files.items():
            dest=stage/f
            dest.parent.mkdir(exist_ok=True,mode=0o700)
            dest.write_bytes(content)
            dest.chmod(0o600)
        if not empty(home):
            raise ValueError("Istnieje profil. Przerwano.")
        (stage/".ssh").replace(home/".ssh")
        try:
            if "installation" in files:
                (stage/"installation").rename(home/"installation")
            (stage/"profile").rename(home/"profile")
        except OSError:
            if "installation" in files and (home/"installation").exists():
                (home/"installation").rename(stage/"installation")
            (home/".ssh").rename(stage/".ssh")
            (home/".ssh").mkdir(mode=0o700)
            raise
    print("Odtworzono profil. Użyj dotychczasowych haseł SSH i profilu.")


def offer(home):
    if not empty(home):
        return
    choices=snapshots()
    if not choices:
        print("Masz już profil? Przerwij teraz i umieść kopię .wpfleet w operator-backups przed startem.")
        return
    print("Na nowym urządzeniu możesz odtworzyć profil bez ponownego parowania.")
    for i,path in enumerate(choices,1):
        print(i,path.name)
    n=int(input("Numer kopii do odtworzenia (0 = nowy profil) [1]: ") or "1")
    if n==0:
        return
    if not 1<=n<=len(choices):
        raise ValueError("Błędny numer kopii.")
    restore(home,choices[n-1],getpass("Hasło profilu z kopii: ").encode())

def bech32(prefix,raw):
    """Encode the 32-byte age X25519 key in Bech32, padding four bits."""
    if len(raw)!=32:
        raise ValueError()
    alphabet="qpzry9x8gf2tvdw0s3jn54khce6mua7l"
    bits=int.from_bytes(raw,"big")<<4
    words=[(bits>>shift)&31 for shift in range(255,-1,-5)]
    hrp=[ord(c)>>5 for c in prefix]+[0]+[ord(c)&31 for c in prefix]
    check=1
    for word in hrp+words+[0]*6:
        top=check>>25
        check=((check&0x1ffffff)<<5)^word
        for i,g in enumerate((0x3b6a57b2,0x26508e6d,0x1ea119fa,0x3d4233dd,0x2a1462b3)):
            if (top>>i)&1:
                check^=g
    check^=1
    return prefix+"1"+"".join(alphabet[w] for w in words+[(check>>i)&31 for i in range(25,-1,-5)])


def age_private(blob,password):
    return X25519PrivateKey.from_private_bytes(cipher(password,blob[:16]).decrypt(blob[16:]))


def age_settings(home,password):
    path=home/"profile/age.bin"
    cached={}
    def request(action):
        if cached:
            return cached
        if not path.exists():
            if action!="age-create":
                return {}
            salt=os.urandom(16)
            raw=X25519PrivateKey.generate().private_bytes_raw()
            data=salt+cipher(password,salt).encrypt(raw)
            # Atomic create without replacing an existing operator key.
            with tempfile.NamedTemporaryFile(dir=path.parent) as temp:
                temp.write(data)
                temp.flush()
                os.fsync(temp.fileno())
                try:
                    os.link(temp.name,path)
                except FileExistsError:
                    pass
        key=age_private(path.read_bytes(),password)
        snapshot=save(home,password)
        cached.update(recipient=bech32("age",key.public_key().public_bytes_raw()),snapshot=snapshot)
        return cached
    return request


def export_age(home,password):
    key=age_private((home/"profile/age.bin").read_bytes(),password)
    identity=bech32("age-secret-key-",key.private_bytes_raw()).upper()
    with (DEST/"fleet-restore.key").open("x") as file:
        file.write(identity+"\n")


def export_prompt(home):
    if not (home/"profile/age.bin").is_file():
        print("Brak klucza age w tym profilu. Sprawdź kopię .wpfleet z urządzenia, na którym wygenerowano klucz, lub użyj własnego klucza prywatnego.")
        return False
    if (DEST/"fleet-restore.key").exists():
        print("Plik operator-backups/fleet-restore.key już istnieje. Nie został nadpisany.")
        return False
    if input("Zapisać jawny klucz prywatny w operator-backups/fleet-restore.key? Wpisz EKSPORT: ")!="EKSPORT":
        print("Anulowano eksport.")
        return False
    try:
        export_age(home,getpass("Hasło profilu bazy: ").encode())
    except (ValueError,InvalidToken):
        print("Błędne hasło profilu lub uszkodzone dane klucza age.")
        return False
    except OSError:
        print("Nie udało się zapisać klucza. Sprawdź uprawnienia, miejsce i nazwę pliku w operator-backups.")
        return False
    print("Zapisano operator-backups/fleet-restore.key. Zabezpiecz ten plik i usuń roboczą kopię po odtworzeniu.")
    return True


if __name__=="__main__":
    import sys
    os.umask(0o077)
    if sys.argv[1:]!=["export-age"]:
        raise SystemExit("Użycie: recovery.py export-age")
    raise SystemExit(0 if export_prompt(Path.home()) else 1)
