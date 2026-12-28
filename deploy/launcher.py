"""Windows bootstrap. Run the updater separately from the operator profile."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import sys
import tempfile

BUNDLE = Path(__file__).resolve().parent
CACHE = Path('/updates')
MANIFEST = 'client-release.json'
FILES = ('client.py', 'drafts.py', 'fleetctl.py', 'recovery.py', 'update.sh',
         'updater.py', 'web/app.js', 'web/index.html', 'web/style.css')
LIMIT = 512 * 1024
RUNTIME = 1


def download(name):
    if name not in (*FILES, MANIFEST):
        raise ValueError('Nieznany plik.')
    conn = http.client.HTTPSConnection('raw.githubusercontent.com', timeout=6)
    try:
        conn.request('GET', '/kpalik/wp-fleet/main/deploy/' + name,
                     headers={'User-Agent':'WP-Fleet-Client', 'Cache-Control':'no-cache'})
        response = conn.getresponse()
        if response.status != 200:
            raise OSError('Nie można pobrać pliku.')
        data = response.read(LIMIT + 1)
        if not 0 < len(data) <= LIMIT:
            raise ValueError('Nieprawidłowy rozmiar pliku.')
        return data
    finally:
        conn.close()


def parse(data):
    doc = json.loads(data)
    if not isinstance(doc, dict) or type(doc.get('version')) is not int or not 1 <= doc['version'] <= 999999:
        raise ValueError('Nieprawidłowy numer wydania.')
    if doc.get('runtime') != RUNTIME:
        raise ValueError('Wymagana nowsza paczka startowa.')
    files = doc.get('files')
    if not isinstance(files, dict) or set(files) != set(FILES):
        raise ValueError('Niezgodny zestaw plików.')
    if not all(isinstance(d,str) and re.fullmatch('[a-f0-9]{64}',d) for d in files.values()):
        raise ValueError('Nieprawidłowa suma kontrolna.')
    return doc


def digest(data):
    return hashlib.sha256(data).hexdigest()


def validate(folder):
    doc = parse((folder/MANIFEST).read_bytes())
    for name in FILES:
        path = folder/name
        if not path.is_file() or path.is_symlink() or path.stat().st_size > LIMIT:
            raise ValueError('Nieprawidłowy plik klienta.')
        data = path.read_bytes()
        if digest(data) != doc['files'][name]:
            raise ValueError('Niezgodna suma pliku.')
        if name.endswith('.py'):
            compile(data, name, 'exec')
    return doc['version']


def installed():
    bundled = parse((BUNDLE/MANIFEST).read_bytes())['version']
    for path in sorted(CACHE.glob('release-*'),reverse=True):
        if not re.fullmatch(r'release-[0-9]{6}',path.name) or path.is_symlink():
            continue
        version = int(path.name[8:])
        if version <= bundled:
            break
        try:
            if validate(path) == version:
                return version,path
        except (ValueError,OSError,SyntaxError):
            print('Pomijam uszkodzoną wersję',version)
    return bundled,BUNDLE


def check(fetch=download,ask=input):
    current,_ = installed()
    print(f'WP Fleet · klient {current:03} · sprawdzam aktualizacje…')
    try:
        raw = fetch(MANIFEST)
        release = parse(raw)
        version = release['version']
        if version <= current:
            print('Klient jest aktualny.')
            return
        choice = ask(f'Dostępna wersja {version:03} z kpalik/wp-fleet. Zaktualizować teraz? [t/N] ')
        if choice.strip().lower() not in ('t','tak','y','yes'):
            print('Pozostaję przy bieżącej wersji.')
            return
        target = CACHE/f'release-{version:06}'
        with tempfile.TemporaryDirectory(dir=CACHE) as temporary:
            stage = Path(temporary)
            (stage/MANIFEST).write_bytes(raw)
            for name in FILES:
                path = stage/name
                path.parent.mkdir(exist_ok=True)
                path.write_bytes(fetch(name))
            validate(stage)
            if target.exists():
                target.rename(CACHE/('invalid-'+stage.name))
            stage.rename(target)
        print(f'Zainstalowano klienta {version:03}.')
    except (OSError,ValueError,SyntaxError,http.client.HTTPException,EOFError) as error:
        if isinstance(error,ValueError) and str(error)=='Wymagana nowsza paczka startowa.':
            print('Nowsze wydanie wymaga aktualizacji paczki startowej z GitHub.')
        else:
            print('Nie udało się sprawdzić lub zweryfikować wydania. Uruchamiam dotychczasową wersję.')


def manifest(version):
    doc = {'version':int(version),'runtime':RUNTIME,
           'files':{name:digest((BUNDLE/name).read_bytes()) for name in FILES}}
    (BUNDLE/MANIFEST).write_text(json.dumps(doc,indent=2)+'\n')
    validate(BUNDLE)


if __name__ == '__main__':
    if sys.argv[1:] == ['check']:
        check()
    elif sys.argv[1:] == ['run']:
        version,folder = installed()
        print(f'Uruchamiam WP Fleet {version:03}.')
        os.execv(sys.executable,[sys.executable,'-B','-u',str(folder/'client.py')])
    elif len(sys.argv)==3 and sys.argv[1]=='manifest':
        manifest(sys.argv[2])
    else:
        raise SystemExit(2)
