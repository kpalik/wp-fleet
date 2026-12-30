"""Deployment control lives on the operator computer, outside the VPS API."""
import hashlib
from pathlib import Path
import re
import select
import shlex
import subprocess as sp
import time

import fleetctl


class UpdateError(RuntimeError):
    pass


ERRORS={
    "directory":"Sprawdź katalog instalacji i certyfikat serwera w profilu.",
    "repository":"Wymagany jest katalog główny repozytorium kpalik/wp-fleet na gałęzi main z adresem HTTPS.",
    "dirty":"Katalog Git na VPS ma lokalne zmiany. Zachowaj je przed aktualizacją.",
    "busy":"Inny operator aktualizuje lub paruje serwer.",
    "container":"Sprawdź stan kontenera i jego wolumen danych.",
    "fetch":"VPS nie pobrał wersji z GitHub. Sprawdź dostęp do sieci.",
    "diverged":"Gałąź VPS ma inną historię. Automatyczna aktualizacja wstrzymana.",
    "changed":"Wersja zmieniła się. Sprawdź aktualizacje ponownie.",
    "build":"Budowa lub testy obrazu nie powiodły się. Poprzedni serwer nadal działa.",
    "snapshot":"Nie można przygotować kopii bazy.",
    "cancelled":"Anulowano przed przełączeniem. Sprawdź blokadę bazy.",
    "rollback":"Nie potwierdzono aktualizacji. Docker uruchomił poprzedni kontener. Sprawdź połączenie.",
    "recovery":"Nie udało się wznowić poprzedniego kontenera. Sprawdź Docker na VPS.",
}


def lock_idle(api):
    if api("GET","session")["locked"]:
        return {}
    if any(row["status"]=="running" for row in api("GET","queue")):
        raise UpdateError("Trwa zadanie na VPS. Poczekaj na jego zakończenie i ponów aktualizację.")
    if any(row.get("scanning") for row in api("GET","hosts")):
        raise UpdateError("Trwa skan hostingu. Poczekaj na jego zakończenie i ponów aktualizację.")
    if api("GET","wordfence").get("running"):
        raise UpdateError("Trwa pobieranie Wordfence. Poczekaj na jego zakończenie.")
    try:
        return api("POST","lock-idle")
    except RuntimeError as err:
        if str(err)=="API HTTP 409":
            raise UpdateError("VPS właśnie rozpoczął pracę. Ponów aktualizację po zakończeniu zadania.") from err
        if str(err)!="API HTTP 404":
            raise
        # Older servers provide only the explicit lock after the checks above.
        return api("POST","lock")


def deploy(api,command,target=None):
    if target is not None and not re.fullmatch('[a-f0-9]{40}',target):
        raise UpdateError("Niepoprawna wersja.")
    def locked():
        return api('GET','session').get('locked') is True
    if target and not locked():
        raise UpdateError("Przed aktualizacją zakończ zadania i zablokuj bazę.")
    with sp.Popen(command,stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.DEVNULL,bufsize=0) as proc:
        try:
            while True:
                if not select.select([proc.stdout],[],[],1200)[0]:
                    raise UpdateError("Przekroczono czas budowania. Sprawdź stan VPS.")
                message=proc.stdout.readline(512).decode(errors="replace").strip()
                if message.startswith("ERROR "):
                    raise UpdateError(ERRORS.get(message[6:],"Błąd aktualizacji."))
                version=re.fullmatch(r"VERSION ([a-f0-9]{40}) ([a-f0-9]{40}) ([a-f0-9]{40}|unknown)",message)
                if version and not target:
                    current,latest,image=version.groups()
                    return dict(current=current,latest=latest,image=image)
                if target and message=="PREPARED":
                    proc.stdin.write(b"SWITCH\n" if locked() else b"CANCEL\n")
                elif target and message=="READY":
                    for _ in range(25):
                        try:
                            if locked():
                                proc.stdin.write(b"CONFIRM\n")
                                break
                        except (OSError,RuntimeError,ValueError):
                            pass
                        time.sleep(.5)
                    else:
                        proc.stdin.write(b"ABORT\n")
                elif target and message=="DONE "+target:
                    return dict(current=target,latest=target,image=target)
                else:
                    raise UpdateError("Brak potwierdzenia VPS. Sprawdź SSH, Git, Docker i bieżącą wersję.")
        finally:
            proc.stdin.close()
            try:
                proc.wait(timeout=45)
            except sp.TimeoutExpired:
                proc.terminate()


def controller(api,alias,shell_path):
    pending=None
    def update(action,body):
        nonlocal pending
        path=Path.home()/"installation"
        if not path.is_file():
            raise UpdateError("Ustaw katalog VPS przy ponownym uruchomieniu klienta.")
        pin=hashlib.sha256((Path.home()/"profile/server.crt").read_bytes()).hexdigest()
        script=Path(__file__).with_name("update.sh").read_text()
        target=None
        if action=="upgrade":
            target=body.decode("ascii")
            if not target or target!=pending:
                raise UpdateError("Sprawdź ponownie wersję przed wdrożeniem.")
        pending=None
        args=shlex.join(["bash","-c",script,"fleet-update","apply" if target else "check",target or "-",pin])
        command=fleetctl.ssh(alias)+["cd "+shell_path(path.read_text())+" && "+args]
        result=deploy(api,command,target)
        if not target and result["latest"]!=result["image"]:
            pending=result["latest"]
        return result
    return update
