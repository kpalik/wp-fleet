# Środowisko programistyczne

Docelowe miejsce w Ubuntu to `~/sandboxes/wp-fleet`. Katalog `~/dev` pozostaje prywatny. WSL2 może służyć do przechowywania źródeł i obsługi CLI. Izolację wykonania zapewnia osobna microVM [Docker Sandboxes](https://docs.docker.com/sandboxes/). Dostępność folderu WSL przez konkretną wersję CLI trzeba najpierw sprawdzić na nieszkodliwym pliku. Jeśli udostępnianie nie działa, użyć dedykowanej kopii roboczej Windows. Nie udostępniać całego katalogu domowego.

## Działające środowisko

Używamy osobnego [sbx](https://docs.docker.com/sandboxes-cli/install/) 0.57.0 na Windows. Instrukcja jest w [backend.md](backend.md). Lokalny sandbox wp-fleet-dev udostępnia tylko projekt Windows. W Ubuntu znajduje się osobna kopia ~/sandboxes/wp-fleet. Kopie nie synchronizują się automatycznie. Przed kolejnymi zmianami sprawdzić różnice i nie nadpisywać lokalnej pracy.

## Archiwalna próba z docker sandbox v0.12.0

To składnia odczytana z lokalnego --help. Nowsze wydania mogą używać sbx. Nie mieszać obu interfejsów. Z katalogu głównego tej kopii projektu w PowerShell, po sprawdzeniu braku sekretów i nieistnienia VM o tej samej nazwie, użyć kolejno poniższych poleceń. Po każdym błędzie przerwać.

```powershell
docker sandbox version
docker sandbox ls
docker sandbox create --name wp-fleet-dev shell (Get-Location).Path
docker sandbox network proxy wp-fleet-dev --policy deny
docker sandbox exec wp-fleet-dev pwd
docker sandbox exec wp-fleet-dev python3 -I -B db/tests/smoke.py
docker sandbox stop wp-fleet-dev
```

Przed testem potwierdzić katalog roboczy wewnątrz VM. W razie potrzeby użyć exec --workdir ze ścieżką projektu w VM. Szablon musi zawierać Python 3 z SQLite ≥ 3.38. Test ma działać offline, bez realnych kluczy. Jeśli brakuje narzędzi, przygotować osobny zaufany szablon i przypiąć digest. Nie uruchamiać skryptu na hoście. Współdzielony katalog jest zapisywalny, więc przeglądać zmiany także w plikach konfiguracyjnych i skryptach.

## Diagnostyka tej sesji

Demon uruchomił się po udzieleniu dostępu do katalogów stanu i pobrania obrazu. LinuxKit nie mógł wykonać bind dla transport.sock_1998. Zmiana nazwy maszyny nie pomogła. Windows zwrócił też Wsl/E_ACCESSDENIED przy wyliczaniu dystrybucji. Nie potwierdzono nazwy dystrybucji ani możliwości współdzielenia ścieżki WSL.

Po przyznaniu dostępu potwierdzono Ubuntu na WSL2. Stare CLI nadal zgłaszało błąd potoku Windows. Osobne sbx rozwiązało problem. Nie trzeba resetować Docker Desktop.

## Standard zmian

- W każdej zmianie uzupełnić dziennik, decyzje, kryteria odbioru i wynik testów. Opisać też testy pominięte.
- Wersjonować go.sum, lockfile frontendu, obrazy po digestach i migracje. Przed wydaniem sprawdzać licencje, podatności, SBOM i brak sekretów.
- Testy integracyjne na atrapach SSH i jednorazowym WP z syntetycznymi danymi. Symulować błędny klucz, zerwanie po wykonaniu komendy, brak miejsca, niekompletną kopię, timeout i restart z zablokowaną bazą.
- Na VPS nie montować socketu Dockera. Oddzielić sieć administracyjną od ruchu do hostingów i magazynu kopii. Healthcheck nie może ujawniać klientów ani uznawać stanu locked za awarię wymagającą restartu.

## Wydania klienta Windows

Po zmianie plików z FILES w deploy/launcher.py zwiększ numer wydania i w sandboxie wykonaj `python3 -IB deploy/launcher.py manifest 14` (przykład dla następcy 013), potem `python3 -IB lab/launcher_test.py`. Zatwierdź manifest i pliki razem. Sprawdź oba pliki Compose z opcjami -f compose.client.yaml -f compose.windows.yaml. Przy zmianach zależności, programu startowego lub zestawu plików zwiększ RUNTIME, zaktualizuj tag bootstrap w client.cmd i compose.windows.yaml i opublikuj nową paczkę. Kontener checker zapisuje sprawdzone wydania w wp-fleet-client-updates przez zmianę nazwy katalogu. Panel montuje ten wolumen tylko do odczytu. Checker nie dostaje profilu ani kopii.
