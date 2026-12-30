# Baza operacyjna

[016](../db/migrations/016_selection.sql) dodaje do execution tryb selection i tablicę JSON excluded. Dotychczasowe zgody approved zachowują tryb include. Widok run_settings obsługuje także wcześniejsze zlecenia ręczne. jobs.diagnostic przechowuje ograniczony dziennik w SQLCipher, zapisany w transakcji zakończenia zadania. Stare zadania mają NULL.

[015](../db/migrations/015_site_scan.sql) wiąże site_details.scan_event z raportem skanu. Widok site_check wyznacza gotowość poszczególnych witryn. Migracja odtwarza powiązanie tylko dla aktywnych witryn z pełnym raportem ok.

[014](../db/migrations/014_feed_schedule.sql) dodaje do wordfence odstęp w minutach (0 wyłącza automat), termin końca blokady retry_at, licznik kolejnych odpowiedzi 429 i źródło próby. next_check określa kolejne pobranie. Migracja zachowuje token i indeks.

[013](../db/migrations/013_monitor_revision.sql) dodaje host_monitor.config_version. Zapis zastępujący konfigurację i dopisanie nowego katalogu podnoszą numer wersji.

[012](../db/migrations/012_scan.sql) w wersji 018 dodaje scan_reports. Jeden zakończony skan ma raport powiązany z jego zdarzeniem. Pole issues zawiera tablicę obiektów path i reason. Pusta lista oznacza brak szczegółowych problemów. Starsze wpisy nie mają raportu. Indeks po host_id i event_id służy do odczytu ostatniego wyniku. Wartość 0 w host_monitor.next_check oznacza ręczne zlecenie oczekujące na wykonanie.

[011](../db/migrations/011_index.sql) w wersji 015 dodaje pojedynczy rekord wordfence_index. BLOB zawiera indeks par komponent–wersja z metadanymi CVE i CVSS w JSON. Nowy indeks i status sukcesu zapisywane są w jednej transakcji. Data i licznik indeksu są niezależne od ostatniej próby. Zmiana klucza zachowuje indeks, usunięcie czyści obie tabele. Wyzwalacz dopuszcza ręczne zadanie inventory z wersją polityki.

Wydanie 014 zachowuje schemat 010. W wydaniach 014–018 pole wordfence.next_check nie steruje pobieraniem. Klucz prywatny age znajduje się w zaszyfrowanym profilu operatora poza SQLCipher.

[010](../db/migrations/010_manual.sql) dodaje manual_runs (jednorazowy profil i ustawienia JSON przypisane do jobs), widok run_settings i reguły rozpoczęcia oraz rejestracji zmiany. Wspólny mechanizm kontroluje wersję polityki i pełną kopię. Historia korzysta z istniejących events, jobs, backups i changes. Nazwy hosta i ścieżki są odczytywane z bieżącej inwentaryzacji.

[009](../db/migrations/009_queue.sql) dodaje singleton wordfence (token i stan synchronizacji) oraz execution (odbiorca age, test strony, lista komponentów, tryb nocny i zegar godzinny). Migracja wyłącza wcześniejsze plany. Po aktualizacji sprawdź i zatwierdź je ponownie. Wykonawca korzysta z jobs, events, backups i changes. [Reguły](automatyzacja.md).

[005](../db/migrations/005_automation.sql) dodaje wybór automatyki, typ instalacji, wersję decyzji i zakres kopii. [006](../db/migrations/006_profiles.sql) wprowadza profile i ścieżki kopii. [007](../db/migrations/007_inventory_schedule.sql) przechowuje metadane witryny i interwały. [008](../db/migrations/008_monitor.sql) zapisuje stan monitoringu, wersje oprogramowania i termin następnego skanu. Widok due_automation zwraca prace dopuszczone przez politykę. Nie uruchamia ich.

[004](../db/migrations/004_ssh_defaults.sql) dodaje opcjonalny singleton ssh_defaults, hosts.use_default i widok host_identity. Dotychczasowe konta zachowują własne klucze. Dla dziedziczenia wymagane są use_default=1 i pusty ssh_identity_ref. Przy zmianach konfiguracji stosować UPDATE lub UPSERT i ponawiać weryfikację kont w stanie pending.

[001](../db/migrations/001_inventory.sql) wprowadza inwentaryzację, [002](../db/migrations/002_operations.sql) kolejkę i historię, [003](../db/migrations/003_access.sql) tożsamości i ustawienia ochrony. Tabele STRICT, czas jako całkowite sekundy Unix UTC. Dla testów wymagane SQLite ≥ 3.38. Produkcyjnie wyłącznie SQLCipher z odpowiednio nowym SQLite.

```mermaid
erDiagram
  scan_reports o|--o{ site_details : potwierdza
  events ||--o| scan_reports : diagnostyka
  hosts ||--o{ scan_reports : wyniki
  scan_reports {
    INTEGER event_id PK,FK
    INTEGER host_id FK
    TEXT issues
  }
  execution {
    INTEGER site_id PK,FK
    TEXT selection
    TEXT approved
    TEXT excluded
  }
  jobs {
    INTEGER id PK
    TEXT diagnostic
  }
  sites ||--o| execution : ustawienia
  wordfence_index {
    INTEGER id PK
    INTEGER fetched_at
    INTEGER releases
    BLOB data
  }
  host_monitor {
    INTEGER host_id PK,FK
    INTEGER config_version
    INTEGER next_check
  }
  wordfence {
    INTEGER interval_minutes
    INTEGER retry_at
    INTEGER strikes
    TEXT source
    BLOB token
    INTEGER next_check
    TEXT result
  }
  clients ||--o{ hosts : posiada
  ssh_identities o|..o{ hosts : wskazanie
  ssh_identities ||--o| ssh_defaults : domyslny
  ssh_defaults o|..o{ hosts : dziedziczenie
  hosts ||--o{ scan_roots : ogranicza
  hosts ||--o| host_monitor : monitoruje
  sites ||--o| site_details : opisuje
  hosts ||--o{ sites : zawiera
  sites ||--o{ schedules : planuje
  sites ||--o| site_policies : ustawia
  site_policies ||--o{ allowed_components : dopuszcza
  hosts ||--o{ jobs : obsluguje
  sites o|--o{ jobs : cel
  jobs o|--o{ events : rejestruje
  jobs ||--o| manual_runs : ustawienia
  jobs ||--o{ backups : tworzy
  sites ||--o{ backups : chroni
  jobs ||--o{ changes : zmienia
  backups ||--o{ changes : zabezpiecza
  sites ||--o{ changes : dotyczy
```

| Dane | Reguła |
|---|---|
| clients, hosts, ssh_identities | Host oznacza konto. Wskazanie klucza kontrolują wyzwalacze przy weryfikacji. BLOB klucza znajduje się wewnątrz SQLCipher. Nigdy nie wystawiać tej tabeli w API. |
| scan_roots, sites | Zapis ścieżek absolutnych po kanonizacji. Brak narzędzi dopuszczalny tylko przed aktywacją lub po wstrzymaniu. |
| site_policies, allowed_components, schedules | Okno zaczyna się o terminie cron UTC. Brak polityki blokuje modyfikacje. Odbiorca kopii jest publiczny. |
| jobs, events | request_id deduplikuje. status unknown zatrzymuje konto. Zdarzenie bez zadania służy np. do audytu eksportu. Wyzwalacze ograniczają UPDATE i DELETE, nie chronią przed administratorem bazy. |
| backups, changes | Rekord kopii wskazuje zaszyfrowany obiekt. Zmiana zapisuje wersje i kopię tej samej strony. Wiersz planu wstawić przed aktualizacją. |

Aplikacja sprawdza poprawność przejść stanów, kompletność zakresu backupu, jego świeżość i zgodność z bieżącym zadaniem. Weryfikuje je ponownie przed zapisem zdalnym. Sam INSERT do changes sprawdza tylko typ zadania, relacje, weryfikację i brak wygaśnięcia. Wyłączyć usuwanie aktywnych kopii przy równoległej retencji. Zakazać REPLACE w dzienniku i unikać zmian kluczy głównych.

## Otwarcie i migracje

1. Jedno połączenie zapisujące na lokalnym dysku. Podać klucz przez API biblioteki przed odczytem stron. Sprawdzić niepusty wynik PRAGMA cipher_version oraz odczyt sqlite_master. Brak szyfru kończy start. Dla każdego połączenia włączyć i sprawdzić [foreign_keys](https://www.sqlite.org/foreignkeys.html), recursive_triggers, busy_timeout, synchronous=FULL i temp_store=MEMORY. Nie logować ustawienia klucza.
2. Przy zatrzymanych wykonawcach zamknąć połączenia po checkpoint WAL i wykonać spójną kopię bazy oraz odpowiadającej koperty poza VPS. Zweryfikować odczyt kopii. Nie kopiować samego pliku aktywnej bazy.
3. Odczytać user_version. Odrzucić nowszy nieznany schemat lub lukę. Wykonać kolejne pliki bez dodatkowego BEGIN, każdy ma własną transakcję. Przy błędzie ROLLBACK i zatrzymanie startu. Migracja 003 ustawia dotychczasowe zweryfikowane hosty na pending. Po przypisaniu kluczy powtórzyć test połączenia.
4. Sprawdzić foreign_key_check, integrity_check oraz cipher_integrity_check zgodnie z [API SQLCipher](https://www.zetetic.net/sqlcipher/sqlcipher-api/). Przy awarii wrócić do poprzedniego obrazu i kompletnej kopii sprzed migracji. Brak destrukcyjnych migracji w dół.
5. Test produkcyjny musi oddzielnie wykazać odmowę odczytu bez klucza, z błędnym kluczem i przez zwykłe SQLite, odczyt poprawny po restarcie i odtworzenie po rotacji. Test w pamięci nie sprawdza kryptografii.

## Raporty

- [Pokrycie kopiami](../db/reports/coverage.sql) pokazuje każdą witrynę, ostatnią weryfikację i test odtworzenia. Próg wynika z wyboru 24 lub 48 h. Raport nie rozróżnia jeszcze zakresów historycznych kopii.
- [Operacje](../db/reports/activity.sql) grupują zadania według terminu, klienta, typu i wyniku. Średnia obejmuje prace z oboma czasami.
- [Historia aktualizacji](../db/reports/changes.sql) pokazuje plan, wynik i kopię odniesienia według początku zadania.

W dwóch ostatnich zapytaniach wiązać liczby :since i :until jako przedział lewostronnie domknięty. Na etapie MVP raporty zakładają jednego operatora uprawnionego do wszystkich klientów.
