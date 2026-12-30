# Prototyp backendu

Pilot 009 używa [instalatora](instalacja.md) i nie wymaga Compose. Poniższe ręczne przygotowanie jest wariantem deweloperskim. Domyślna sesja instalatora to 168 h. W Compose bez zmiennej FLEET_SESSION_HOURS domyślnie 8 h.

| API mTLS po odblokowaniu | Działanie |
|---|---|
| POST /v1/keys | mode=generate lub import, scope=individual lub default. Import przyjmuje surowe bajty odblokowanej tożsamości. Zwraca publiczny klucz, odcisk, identyfikator i komendę. |
| GET /v1/hosting?hostname=... | Podpowiedź SSH i WP-CLI. |
| GET /v1/profiles | Profile katalogów. |
| PUT /v1/hosts | Pełna lista roots oraz id, config_version, client, argv, read_metadata. 202 po zapisie i zleceniu skanu. 409 przy konflikcie wersji lub blokadzie. Pola SSH niedozwolone. |
| POST /v1/hosts | Rejestracja i zlecenie skanu. Pola client, address, login, port, host_key, identity, roots, argv, read_metadata. |
| GET /v1/hosts | Konfiguracja, publiczny klucz hosta, identyfikator tożsamości SSH, stan, scanning, terminy i issues ostatniego zakończonego skanu. |
| POST /v1/scan | JSON z id serwera i opcjonalnym root. Kod 202 potwierdza zlecenie. Kod 400 oznacza błędne dane, 409 m.in. skan w toku, blokadę konta, zadanie unknown lub przekroczenie 12 katalogów. |
| GET /v1/sites oraz GET /v1/details?id=... | Lista i szczegóły. |
| PUT /v1/automation | site_id, version, backup, update, profile, backup_hours. Kod 409 przy konflikcie wersji lub braku uprawnień profilu. |

Obraz działa jako UID 10001. Compose ogranicza nasłuch hosta do 127.0.0.1 na porcie 8443. Nie skonfigurowano dostępu z Internetu. Przed użyciem Compose trzeba dostarczyć w secrets/tls pliki ca.crt, device.crt, server.crt i server.key czytelne dla procesu. Klucz prywatny klienta i CA pozostają poza serwerem. Test integracyjny tworzy własne tymczasowe certyfikaty wewnątrz VM.

Polecenie init obrazu wymaga 32 losowych bajtów na standardowym wejściu zakończonym EOF. Tworzy wyłącznie nową /data/fleet.db w prywatnym wolumenie. Nie generuje koperty ani kopii klucza. SQLCipher przyjmuje bajty przez sqlite3_key jako materiał wejściowy do KDF. Nie używać kluczy produkcyjnych.

## API jednego urządzenia

Wymagany TLS 1.3, certyfikat podpisany przez zaufane CA i zgodny z device.crt. Stan sesji znajduje się w pamięci. Przy zmianie przypisanego urządzenia zrestartować usługę.

| Metoda i ścieżka | Działanie |
|---|---|
| GET /v1/session | locked i expires. Przy blokadzie expires ma wartość zerową czasu Go. |
| POST /v1/challenge | Zwraca challenge ważne minutę. Kolejne zastępuje poprzednie. |
| POST /v1/unlock | Nagłówek X-Challenge i dokładnie 32 bajty klucza w ciele. Próba zużywa wyzwanie. Sukces zwraca 204. |
| GET /v1/summary | Liczba witryn w polu sites lub 423 przy blokadzie. |
| GET /v1/storage | [Dostępna przestrzeń magazynu](storage.md), 423 przy blokadzie, 503 przy braku poprawnego znacznika. |
| POST /v1/lock | Zamyka połączenie z bazą. |

Ograniczenia względem ADR 02 obejmują brak automatycznego backupu przed migracją, pełnego audytu i oddzielnego procesu dla sekretów. Blokada zamyka uchwyt SQLCipher, bez gwarancji wyzerowania wszystkich kopii w pamięci. Otwieranie starszego schematu uruchamia migracje. Przed testami na istniejącej bazie wymagana jest jej zabezpieczona kopia. Nie wdrażać u klientów.

## Powtórzenie testów

W istniejącym sbx z gotowymi obrazami, z terminala Windows z dostępnym sbx, wykonać kolejno poniższe polecenia. Po zmianie kodu przebudować obraz przed testem kontenera.

```powershell
sbx exec wp-fleet-dev python3 -I -B db/tests/smoke.py
sbx exec wp-fleet-dev sh -lc 'docker run --rm --network none -v "$PWD:/src:ro" fleet-tools go test -count=1 ./...'
sbx exec wp-fleet-dev sh -lc 'docker run --rm --network none -v "$PWD:/src:ro" fleet-tools go vet ./...'
sbx exec wp-fleet-dev docker compose config -q
sbx exec wp-fleet-dev python3 -I -B db/tests/container.py
```

Dla nowej VM z katalogu projektu wykonać `sbx create --name wp-fleet-dev --static-mcp none --skills off shell .` przy globalnym deny-all. Do pobrania obrazu i pakietów użyto tymczasowych wyjątków dla rejestru obrazów i repozytorium pakietów. Usunąć wyjątki po budowie. Polecenia budowy wewnątrz VM to `docker build --target tools -t fleet-tools .` oraz `docker build -t wp-fleet:test .`. Docker działa wewnątrz microVM. Test tworzy tylko tymczasowy wolumen i kontener w tej maszynie. Komunikat SQLite „file is not a database” w teście odmowy odczytu jest oczekiwany.

## Automatyzacja 009

Po odblokowaniu przez mTLS GET /v1/queue zwraca 100 ostatnich zadań, GET /v1/execution?id=1 ustawienia witryny. PUT /v1/automation zapisuje plan z kontrolą wersji. Przykład w cmd/server/flow_test.go. PUT /v1/wordfence przyjmuje surowe bajty tokenu (8–4096 drukowalnych znaków ASCII bez spacji), DELETE usuwa go, GET zwraca stan, czas, licznik oraz od 014 manual_only, running oraz od 015 index_at i index_count zamiast valid_until. POST /v1/wordfence/sync zleca pobranie ręczne (202). Brak klucza, trwające pobieranie lub blokada po 429 daje 409. PUT /v1/wordfence/schedule przyjmuje {"minutes":60}, a 0 wyłącza automat. GET /v1/wordfence udostępnia interval_minutes, next_check i retry_at (czasy Unix). GET sprawdza jedynie stan na VPS, w tym wynik http_429. Usunięcie lub zmiana tokenu oraz blokada bazy anulują pobieranie. [Zasady wykonania](automatyzacja.md).

## Operacje jednorazowe i dziennik (013)

Po odblokowaniu bazy GET /v1/history?before=0 zwraca do 30 zdarzeń malejąco według id. Kolejną stronę pobierz z before ustawionym na ostatnie id. POST /v1/manual przyjmuje site_id, version, request_id (UUID), action (backup lub update), profile i recipient. Dla update podaj też health, marker i approved z ustawień automatyzacji. Ponowienie tego samego request_id dla tej samej witryny i akcji daje identyfikator pierwotnego zadania. HTTP 202 oznacza przyjęcie. HTTP 409 oznacza konflikt, np. istniejące zadanie, stary skan lub niewłaściwy profil. Wynik pobierz z GET /v1/queue.

## Sprawdzenie wersji (015)

POST /v1/manual z action inventory wymaga site_id, version i request_id. Używa tych samych zabezpieczeń hosta i skanu co kopia, bez klucza age i zgody na zmiany. Dotyczy też Bedrock. Zadanie przez SSH i WP-CLI wywołuje kontrole WordPressa, po czym aktualizuje runtime witryny. Dostęp do Wordfence jest odrębną operacją. Przerwane sprawdzanie jest anulowane przy odzyskaniu sesji.

## Katalog kopii (016)

GET /v1/backups?before=0&site=0 zwraca folder magazynu na hoście z FLEET_BACKUP_DIR i do 100 niewygasłych wpisów rows z SHA-256. Dodatnie site ogranicza wyniki do jednej witryny. Ustaw before na ostatnie id, aby pobrać starsze wpisy. Lista pochodzi z SQLCipher. Dostęp wymaga odblokowania. API nie zwraca klucza prywatnego ani odszyfrowanej treści.

## Historia i oceny wydań (017)

GET /v1/history-page zwraca rows (do 30 zdarzeń malejąco po id) i more (czy są starsze). Parametr before wyklucza podane id i nowsze. Opcjonalne filtry host i site to identyfikatory, kind to rodzaj zdarzenia, step to etap. Czas w sekundach Unix od from włącznie do until wyłącznie. Zero pomija filtr liczbowy. Serwer stosuje filtry przed podziałem na strony.

GET /v1/sites uzupełnia runtime.components o cvss i cve na podstawie lokalnego indeksu dla proponowanej wersji. Pole runtime.refresh_failed sygnalizuje błąd ponownego odczytu. Schemat bazy pozostaje w wersji 011.

W 019 GET /v1/sites zwraca readiness. Pole ready oznacza, że ostatni skan potwierdził witrynę. POST /v1/manual przy HTTP 409 zwraca reason, np. unconfirmed, stale, metadata_off, duplicate, version, unknown lub profile. POST /v1/lock-idle zwraca 204 po zamknięciu bazy i 409, gdy trwa skan, wykonanie zadania lub pobieranie Wordfence.

## Zakres i diagnostyka (020)

PUT /v1/automation i POST /v1/manual dla update przyjmują pola `"selection":"exclude","excluded":[],"approved":[]` dla wszystkich elementów. Wyjątki trafiają do excluded. Tryb include lub brak selection zachowuje wcześniejszą listę approved. Aktywna lista mieści do 100 identyfikatorów. W trybie exclude trzeba jawnie przesłać tablicę excluded. GET /v1/execution zwraca tryb i obie listy.

GET /v1/history-page i GET /v1/history zwracają log w zdarzeniu finish. Zawiera czas UTC, skróty poleceń, kod wyjścia, rozmiar odpowiedzi i rozpoznane wyniki. Brak danych oznacza wcześniejsze zadanie lub brak zapisu. Dziennik zajmuje do 12 000 bajtów. Przy przekroczeniu limitu widoczna jest końcówka. Po przerwaniu procesu przed zakończeniem zadania dziennik może być niedostępny.
