# Magazyn kopii, transport i klucze

## ADR 04 · Magazyn niezależny od infrastruktury

Baza SQLCipher pozostaje na lokalnym dysku VPS. Archiwa trafiają do konfigurowalnego katalogu na dysku lokalnym lub zamontowanym zasobie. Zalecana jest druga kopia poza serwerem. Poniżej opisano przykład z montowaniem /storage. Przy instalacji skryptem wybierz własny katalog. Skrypt tworzy znacznik automatycznie. Kroki ręczne dotyczą wariantu Compose.

1. Na VPS przed utworzeniem katalogu sprawdzić `mountpoint -q /storage`, `findmnt -T /storage` i `df -h /storage`. Potwierdzić właściwy zasób i limit konta. Przy braku montowania przerwać. Nie tworzyć zastępczego /storage na dysku systemowym.
2. Na potwierdzonym dysku przygotować osobny prywatny katalog /storage/wp-fleet. UID 10001 procesu musi mieć prawo tworzenia, odczytu, zmiany nazw i usuwania własnych plików. Sprawdzić te operacje na testowym obiekcie. Bez nadawania wszystkim praw zapisu.
3. Umieścić w tym katalogu zwykły plik .wp-fleet-volume zawierający jedną linię z identyfikatorem magazynu, np. wp-fleet-primary. Plik powstaje ręcznie tylko przy przygotowaniu miejsca. To zabezpieczenie przed pomyłką w montowaniu, nie dowód tożsamości serwera.
4. Ustawić FLEET_BACKUP_DIR i FLEET_STORAGE_ID według [przykładu](../deploy/storage.env.example). Używać `docker compose --env-file .env -f compose.yaml -f compose.storage.yaml config -q` do walidacji. Przy wdrażaniu stosować oba pliki Compose. Źródło musi istnieć. Domyślne compose.yaml bez rozszerzenia pozostawia magazyn wyłączony.
5. Po odblokowaniu GET /v1/storage zwraca available_bytes z systemu plików. Odpowiedź 503 oznacza brak konfiguracji, niewłaściwy znacznik lub błąd odczytu. Odpowiedź 200 nie potwierdza praw zapisu ani dostępności limitu konta.
6. Przy przeprowadzce zatrzymać zapisy, przenieść bazę, dane parowania,  kopie wraz ze znacznikiem oraz ustawienia certyfikatów. Porównać sumy przed przełączeniem. Dla tej samej kolekcji zachować identyfikator, podać nowy katalog, odtworzyć kontener i powtórzyć test odczytu i zapisu. Nie uruchamiać init na istniejącej bazie. object_ref ma zawierać tylko względną nazwę obiektu. Pusty nowy magazyn nie przywraca dostępu do starych kopii.

## ADR 05 · Dwa kierunki SSH

Klient pilotażowy zestawia [lokalny tunel SSH](https://man.openbsd.org/ssh) do portu 127.0.0.1:8443 na VPS. Klient kontenerowy tworzy konfigurację automatycznie. Dla starszego klienta Tk uzupełnij [ssh-config](../deploy/ssh-config.example) według [instrukcji instalacji](instalacja.md). Początkowe parowanie wymaga konta wdrożeniowego. Po sparowaniu można ograniczyć dostęp do przekierowania na port API. Bez przekazywania agenta. API nadal sprawdza mTLS i certyfikat urządzenia. Dostęp SSH sam nie odszyfrowuje SQLCipher.

W przeciwnym kierunku VPS wybiera jedną tożsamość z widoku host_identity. Konto dziedziczy wskazanie globalne albo używa klucza klienta. Brak lub odrzucenie wybranego klucza kończy próbę. Nie próbować automatycznie pozostałych kluczy. Zmiana klucza wymaga ponownego testu zainteresowanych kont. Klucz serwera SSH używany do weryfikacji jego tożsamości pozostaje osobnym polem. Nie mieszać tych kluczy z kluczem bazy ani odbiorcą age.

## ADR 06 · Jeden tar.gz bez zdalnego pliku tymczasowego

Planowany wykonawca otworzy dwa kolejne kanały na jednym połączeniu SSH bez PTY. Pierwszy prześle stdout [wp db export -](https://developer.wordpress.org/cli/commands/db/export/) po potwierdzeniu zakresu tabel. Drugi prześle stdout tar z zatwierdzonego katalogu. Zdalny tar czyta pliki lokalnie. Brak osobnego żądania sieciowego na każdy plik. Niekompresowany tar przez SSH może wymagać transferu zbliżonego do rozmiaru strony. Opcja kompresji na źródle wymaga pomiaru kosztu CPU i osobnego dekodera po stronie odbiorcy.

Pakiet internal/backup generuje jeden gzip zawierający tar. Pliki są w files/, a mały dump w database/dump.sql. Przy dużych dumpach wpisy database/dump.sql.part-000000000000 i kolejne mają po 4 MiB poza końcówką. Rozmiar wpisu tar musi być znany przed nagłówkiem. Fragmenty pozwalają uniknąć buforowania całego SQL. Przy odtwarzaniu należy sprawdzić ciągłość numeracji i złączyć części bajtowo w kolejności nazw przed importem. Nie importować części osobno. Archiwizator odrzuca linki i pliki specjalne. Prawa są normalizowane do 0600/0700. Przed produkcją konieczny profil odtworzenia uprawnień, konfiguracji poza katalogiem i spójności plików z bazą.

Docelowy przepływ to Archive → szyfrowanie age → Volume.Save. Po odszyfrowaniu pozostaje standardowy tar.gz. Zapis przyjmuje już zaszyfrowane bajty. Nie podłączać Archive bezpośrednio do Save. Rozszerzenie .age samo niczego nie szyfruje. Od 016 zadania zapisują np. backup-strona.pl-2026-12-29_01-08Z-z42.tar.gz.age. Z oznacza czas UTC rozpoczęcia zapisu, z42 numer zadania. Nazwa ujawnia domenę i czas osobom widzącym katalog. Nieprawidłowy adres zastępuje identyfikator witryny. Losowy plik .partial jest synchronizowany i sprawdzany przez ponowny odczyt SHA-256. Po kontroli powstaje dowiązanie twarde pod nazwą docelową. Kolizja lub brak obsługi dowiązań skutkuje dodatkowym losowym przyrostkiem. Starszych nazw nie zmieniamy. [Instrukcja rozpakowania](klient.md#rozpakowanie-kopii). Sprawdzić zachowanie tych operacji na docelowym dysku sieciowym. Po awarii procesu potrzebna procedura sprzątania nieaktywnych .partial. Pełny test odtworzenia jest osobną operacją.

## R6 · Pojemność i zachowanie w razie awarii

Przed każdą pracą zebrać dostępne miejsce i limity użytkownika na źródle oraz celu. Oszacować rozmiar logiczny plików, rozmiar eksportu SQL, narzut tar, szyfrowania i zapas. Uwzględnić limity na pliki, inode i katalogi tymczasowe. Nie zakładać, że obrazy JPEG lub wideo skompresują się dwukrotnie. Dla równoległych operacji wymagana wspólna rezerwacja miejsca. Przy przerwanym strumieniu, błędzie wyjścia któregoś procesu, braku miejsca lub niepewnym stanie zapisu zablokować aktualizację.

| Wariant | Wymagania na hostingu | Decyzja |
|---|---|---|
| Strumień | Rezerwa operacyjna i ewentualne pliki tymczasowe narzędzi | Domyślny. Po zerwaniu trzeba ponowić próbę. |
| Tymczasowy dump SQL | Rezerwa i miejsce tylko na SQL | Awaryjnie przy braku możliwości eksportu na stdout, poza WWW. |
| Pełne archiwum | Rezerwa i miejsce na cały wynik | Tylko gdy potwierdzono pojemność i jest potrzeba wznowienia pobierania. |
| Za mały magazyn na VPS | Bez znaczenia | Wstrzymać zadanie. Zmienić cel lub zwiększyć pojemność. Nie kasować ostatniej sprawnej kopii. |

Test modelowy 10 GiB danych, 5 GiB wolnego na źródle, rezerwa 1 GiB, oszacowanie wyjścia 12 GiB, cel 20 GiB z rezerwą 2 GiB dopuszcza strumień i odrzuca pełne archiwum na źródle. Przy 13 GiB wolnego na celu odrzuca obie metody. To test rachunku, bez faktycznego transferu 10 GiB.

## Stan wdrożenia

Wersja 009 zapisuje wyniki w backups i uruchamia kopie z [kolejki](automatyzacja.md).
