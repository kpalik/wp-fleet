# Dziennik projektu

## 2026-12-28 · Etap 0

- Cel obejmuje obsługę wielu hostingów SSH, automatyczne wykrywanie, backup, aktualizacje, audyt, raporty i ochronę danych kluczem operatora.
- Zaproponowano Go, Wails, SQLCipher i czasowe odblokowanie. Wariant sesji oraz retencja są propozycjami do zatwierdzenia przed użyciem danych klientów.
- Przygotowano dokumentację, trzy migracje, trzy raporty i test SQLite w pamięci. Nie wdrażano usług ani nie łączono się z hostingami.
- Środowisko Windows ma docker sandbox v0.12.0. Próby utworzenia VM zostały zablokowane na gnieździe LinuxKit. Dostęp do WSL również zablokowany. Testy wykonawcze pozostają otwarte. Pliki w kopii Windows, docelowo osobny katalog ~/sandboxes/wp-fleet.
- Decyzja o kolejności prac wynika z ryzyka utraty danych. Najpierw odtworzenie i testy awarii, później zapisy na stronach.

## 2026-12-28 · Baza i pierwsza wersja serwera

- Ubuntu WSL2 dostępne. Założono ~/sandboxes/wp-fleet. Po błędzie potoku starszej wtyczki zainstalowano Docker.sbx 0.57.0 przez WinGet i utworzono lokalną VM wp-fleet-dev. Globalny profil początkowy deny-all. Usunięto pięć tymczasowych wyjątków dla Docker Hub i Alpine.
- Dodano db/store.go, cmd/server, Dockerfile, Compose, testy i [opis API](backend.md). Go 1.25.10, SQLCipher 4.6.1, SQLite 3.46.1. Test obrazu wykrył brak sqlcipher-libs i problem z rozszerzeniami certyfikatów testowych. Poprawiono oba i powtórzono test.
- Wynik pozytywny dla smoke.py, go test ./..., go vet ./..., docker compose config -q, budowy obrazu oraz container.py z prawdziwym mTLS na danych syntetycznych. Brak wdrożenia na VPS. Nie wykonano testu odtwarzania kopii ani rotacji klucza.
- Następne kroki obejmują kopię przed migracją, odtworzenie i parowanie desktopu z kopertą age. Wariant sesji 8 h pozostaje roboczy.

## 2026-12-28 · Magazyn, klucze i strumień

- Aktualizacja wymagań w [ADR 04–06 i R6](storage.md). Przyjęto zmienną ścieżkę na hoście, SSH dla desktopu z zachowaniem mTLS, tar.gz i klucze per konto z opcją dziedziczenia.
- Dodano compose.storage.yaml, deploy/, migrację 004, GET /v1/storage, internal/backup i testy. W lokalnym sbx przeszły smoke.py, testy Go, go vet, konfiguracja Compose, budowa obrazu oraz test kontenera z usuwaniem znacznika i restartem. Test SQL obejmuje rotację domyślnego klucza. Test rozmiarów 10/5 GiB używa symulacji.
- Nie użyto kluczy klientów ani zewnętrznego VPS. Kolejny krok obejmuje integrację narzędzi SSH, age i test odtworzenia w odizolowanym środowisku.

## 2026-12-28 · Odtworzenie WordPressa przez SSH

- Dodano lab/ z testowymi obrazami, orkiestracją, wykonawcą Go oraz procedurą odtworzenia. [Raport](test-restore.md) zawiera przebieg, błędy pierwszych prób i instrukcję powtórzenia.
- Dwa kolejne udane przebiegi przeprowadzone po wycofaniu sieciowych wyjątków. W każdym odtworzono 4131 plików i bazę na innym zestawie kontenerów. Sprawdzono stronę przez HTTP, negatywne przypadki SSH i age oraz regresję Go, SQLite, SQLCipher i mTLS.
- Statystyki rozmiaru tabel zaniżyły rozmiar zrzutu. Przed pilotażem trzeba poprawić planowanie miejsca, ograniczyć rozpakowywanie oraz powiązać wykonawcę z kolejką i rejestrem backups. Nie używano zewnętrznego VPS ani danych klientów.

## 2026-12-28 · Pilotaż 008

- Na podstawie wzorców dostawców rozdzielono ustawienia hostingu, wersje PHP i plany witryn. Dodano migracje 005–008, panel Tk, instalator, klienta SSH i mTLS, API kluczy, skan cykliczny oraz reguły kwalifikacji poprawek. Szczegóły w [monitoringu](monitoring.md) i [instalacji](instalacja.md).
- Przeszły testy Go, go vet, SQL, kontener mTLS, generowanie i import kluczy, ponowienie instalatora i panel Tk na Xvfb. Usunięto błąd braku użytkownika UID 10001 w obrazie. Poprawiono sprzątanie izolowanego katalogu instalatora.
- Laboratorium potwierdziło wykrycie klasycznego WP przez SSH, odczyt danych administratorów i dwóch wersji PHP. Po dodaniu raportu przeniesiono pomiar wzorcowego SQL po inwentaryzacji, ponieważ uruchamianie WordPressa może zmienić pamięć podręczną w bazie. Porównanie całego eksportu jest nadal wymagane. [Wynik](test-restore.md).
- Wyboru Wordfence v3 dokonano na podstawie oficjalnej dokumentacji. Nie skonfigurowano dostępu. Priorytety są testowane na syntetycznych komunikatach. Następne kroki to wiarygodne źródło poprawek, wykonawca harmonogramów, powiadomienia i test środowiska Bedrock oraz zewnętrznego VPS.

## Plan i warunki zakończenia

| Etap | Wynik do wykazania |
|---|---|
| 1. Izolacja i baza | Test SQL przechodzi w VM, SQLCipher odrzuca zły klucz, odtworzenie kopii wraca do poprzedniej wersji. |
| 2. Serwer i desktop | Obraz Compose startuje zablokowany, klient Wails paruje się i odblokowuje sesję, restart oraz wygaśnięcie odbierają dostęp. |
| 3. Inwentaryzacja | Dwa testowe hostingi, różne ścieżki i PHP, powtórny skan bez duplikatów, błędny host key blokuje połączenie. |
| 4. Kopie | Odtworzenie plików i bazy w izolacji, kontrola HTTP, raport braków i sprawdzenie retencji. |
| 5. Aktualizacje | Plan bez zmian, kontrolowana aktualizacja testowa, zatrzymanie po awarii i rozliczenie unknown bez podwójnego wykonania. |
| 6. Pilotaż | Zgoda na konkretny zakres, jeden host, pomiar czasu odzyskania, przegląd raportu i dopiero potem rozszerzenie zakresu. |

Kolejne wpisy powinny zawierać datę, cel, decyzję z uzasadnieniem, zmienione pliki, wykonane testy, wynik, ograniczenia i następny krok.

## Pilotaż 009

- Dodano [kolejkę i Wordfence](automatyzacja.md), migrację 009, formularz klucza, widok wykonania i demonstrację panelu.
- Pierwsza próba instalacji wersji przypiętej przez WP-CLI zatrzymała się na braku usługi katalogowej w izolacji. Stan unknown powstrzymał dalszą pracę. W laboratorium dodano lokalną odpowiedź katalogu i ponowiono próbę z sukcesem.
- Kolejne etapy obejmują próbę z autoryzowanym dostępem do Wordfence, odzyskiwanie z kopii kolejki, ręczne rozstrzyganie stanu unknown i pomiar opóźnień na wielu kontach.
- Przygotowano pierwsze publiczne wydanie pilotażowe w repozytorium kpalik/wp-fleet. Test kontenera potwierdził przez mTLS zapis, odczyt statusu i usunięcie syntetycznego tokenu.

## Pilotaż 010

- Uogólniono instrukcję wdrożenia na VPS. Dodano [kontener operatora](klient.md), skrypty dla Windows i systemów Unix, kreator klucza SSH oraz panel przeglądarkowy. Schemat bazy pozostaje w wersji 009.
- W Docker Sandbox test lab/client_test.py sprawdził interaktywny kreator, prawdziwy SSH, mTLS z API, SQLCipher i drugi start. Testowy host zastępował polecenia bootstrap prostym skryptem. Rzeczywisty instalator przeszedł oddzielną próbę lab/install_test.py.
- Test lab/browser_test.py na Chromium w izolowanej sieci sprawdził blokadę obcego Origin i złego kodu, sesję, witryny, Bedrock, kolejkę oraz widok Wordfence na danych demonstracyjnych. Nie testowano bezpośrednio pulpitu Windows ani macOS.
- Próbna kopia katalogów profilu przez Compose i tar została odczytana na drugim, pustym wolumenie. Użyto pliku testowego.

## Pilotaż 011

- Oddzielono logowanie SSH od walidacji ścieżki instalacji. Dla parowania, public i init klient wybiera katalog operatora. Instalator podaje linię WPF1 z podpowiedziami. W razie NAT użytkownik poprawia widoczny z zewnątrz adres i port.
- Dodano [szyfrowane kopie profilu i odtwarzanie na nowym urządzeniu](klient.md). Gniazdo agenta SSH przeniesiono do tymczasowego systemu plików, by agent nie zapisywał danych w pustym profilu. Schemat SQL pozostaje 009.
- W Docker Sandbox wykonano test kreatora z błędną i poprawną ścieżką, danymi WPF1, korektą hosta i portu, mTLS i drugim logowaniem. Na osobnym wolumenie sprawdzono odrzucenie niewłaściwego hasła oraz zmienionego szyfrogramu, potem przywrócono profil z zachowaniem tożsamości SSH i połączono się z API. Oddzielny test instalatora sprawdził generowanie parametrów z SSH_CONNECTION i bez tej zmiennej. Przeszedł też test Chromium. Użyto wyłącznie danych testowych. Nie wykonano testu na fizycznym drugim komputerze ani na serwerze użytkownika.

## Poprawka 011.1

- Po zgłoszeniu błędu 125 podczas pair uzależniono limit CPU od obsługi CFS i umożliwiono [wznowienie z pierwotnym certyfikatem](instalacja.md#przerwane-parowanie-i-błąd-nanocpus). Obraz API, klient i schemat bazy bez zmian.
- W Docker Sandbox lab/install_test.py przeszedł dla TEST_CFS=yes, no oraz reject. Odpowiedź o braku CFS i błąd NanoCPUs zasymulowano przez lokalny wrapper CLI. Kontenery, limity sprawdzone przez inspect, SQLCipher i mTLS były rzeczywiste. Potwierdzono odmowę przy innym certyfikacie, istniejącym kontenerze lub bazie oraz brak ponowienia przy niezwiązanym błędzie 125. Nie zmieniano konfiguracji zewnętrznego VPS.

## Pilotaż 012

- [Aktualizacja VPS](aktualizacja-serwera.md) korzysta z SSH, sprawdza Git, zatrzymuje poprzednią usługę po budowie, zapisuje kopię wolumenu i wymaga potwierdzenia mTLS. Dodano zapamiętanie katalogu w profilu i jego kopii. Schemat SQL pozostaje 009.
- [Panel](klient.md) pozwala akceptować lub odrzucać pierwszy klucz SSH, obsługuje zapis OpenSSH i wybrane formaty Ed25519 MobaXterm. Dodano lokalne szyfrowane szkice hostów i planów.
- Testy w Docker Sandbox objęły automatyczny i ręczny zapis, powrót do szkiców, weryfikację odcisku na izolowanym SSH, zmianę portu, odmowę przy niezgodnym odcisku oraz odtworzenie profilu ze ścieżką. Chromium pracowało na atrapach usług. TEST_UPGRADE=1 w lab/install_test.py korzystało z lokalnego Git i Bash zamiast GitHub oraz transportu SSH. Sprawdzono rzeczywiste obrazy, odmowę po zmianie wersji i przy lokalnych plikach, przywrócenie poprzedniego kontenera po wymuszonej awarii, udane wdrożenie i odblokowanie SQLCipher.

## Pilotaż 013

- Dodano historię, zlecenia jednorazowe, migrację 010 i pomoc dotyczącą ścieżek. Klient Windows sprawdza dostępność wydań za zgodą operatora na instalację.
- Docker Sandbox obejmował testy Go, SQLite, SQLCipher, SSH, mTLS, Chromium, Compose oraz symulację aktualizacji klienta z odmową, błędem integralności, brakiem sieci i naprawą uszkodzonej wersji. Sam skrypt CMD wymaga próby na Windows.
- W izolowanym WordPressie sprawdzono wykonanie automatyczne z atrapą Wordfence i ręczne bez aktywnego planu. Testowa wtyczka przeszła z 1.0.0 na 1.1.0. Sprawdzono cztery zaszyfrowane archiwa kolejki i odtworzenie osobnego pełnego archiwum na pustym celu. Bez połączeń z hostingami klientów.

## Pilotaż 014

- Wyłączono automatyczny dostęp do Wordfence na VPS. Dodano ręczne pobieranie oraz komunikaty o zapisie, wyniku i limicie. Lista aktualizacji korzysta ze skanu witryny.
- Klient generuje domyślny klucz age. Kopia .wpfleet obejmuje zaszyfrowaną tożsamość. Schemat SQL pozostaje 010.
- W Docker Sandbox sprawdzono przejście klienta 013 → 014 z lokalnym kanałem, Chromium, testy Go, symulowane HTTP 429 i blokadę równoległego pobierania, mTLS oraz WordPress z atrapą Wordfence. Test lab/age_test.py potwierdził odtworzenie pary z kopii i odszyfrowanie danych przez age po przeniesieniu. Nie używano rzeczywistego klucza API.

## Pilotaż 015

- Migracja 011 dodaje trwały indeks Wordfence w SQLCipher i ręczne sprawdzanie wersji. Ręczne pobieranie indeksu pozostaje jedynym kontaktem z API Wordfence.
- Dodano szczegóły z operacjami, wybór elementów, instrukcje testu strony, pomoc przy polach i słownik.
- Docker Sandbox obejmował test odblokowania z dawnym indeksem, zachowanie danych po 429, mTLS, migracje, sprawdzenie wersji przez SSH w testowym WordPressie, kopie i odtworzenie. Chromium sprawdza podpowiedzi i przepływ ze szczegółów. Usługi aktualizacyjne w laboratorium były symulowane.

## Pilotaż 016

- Dodano katalog kopii, czytelne nazwy, instrukcje rozpakowania i weryfikację SHA-256 w poleceniach. Baza pozostaje w wersji 011.
- Eksport age przez K korzysta z uruchomionego klienta. Numer przy logo pokazuje wersję z aktywnego manifestu. Starsza paczka startowa może pozostać na dysku.
- W Docker Sandbox zweryfikowano kolizje nazw, instalację i aktualizację serwera, WordPress przez SSH i odtworzenie, przejście klienta 013 → 016, ekran Chromium oraz eksport na testowym profilu. Wykonano wygenerowane polecenia listy, odszyfrowania i ekstrakcji na Linuksie z age i GNU tar oraz test odrzucenia uszkodzonej kopii. Nie uruchamiano poleceń na rzeczywistym VPS ani natywnego klienta Windows.

## 017 · Aktualność witryn i historia

- Tabela wersji, kolory witryn i kropka menu korzystają z lokalnego indeksu Wordfence oraz danych WordPressa. Po zmianach pracownik odświeża dane przed zakończeniem zadania.
- Dodano stronicowanie i filtry po stronie SQL. Bez migracji bazy.
- W Docker Sandbox przeszły testy Go, go vet, SQLite, API mTLS, automatycznej i ręcznej aktualizacji WordPressa przez SSH, odtworzenia kopii oraz przejścia klienta 013 → 017. Chromium na danych demonstracyjnych potwierdził zmianę oznaczeń, tabelę, filtry i stronicowanie. Nie wykonywano operacji na witrynach klientów.

## 018 · Rejestracja i inwentaryzacja serwera

- Dodano kopiowanie komendy SSH, potwierdzanie wykonania oraz wznawianie szkicu z istniejącą tożsamością. Zbiorczy wybór komponentów działa w planie i jednorazowej aktualizacji.
- Szczegóły serwera pokazują konfigurację i wyniki. Operator może dopisać katalog i zlecić skan. Migracja 012 dodaje diagnostykę w historii.
- W Docker Sandbox przeszły testy Go, go vet, SQL, mTLS, klienta 013 → 018, Chromium na danych demonstracyjnych z atrapą schowka oraz inwentaryzacja, aktualizacja i odtworzenie testowego WordPressa przez SSH. Nie wykonywano operacji na rzeczywistych hostingach.

## 019 · Edycja serwerów i pobieranie Wordfence

- Formularz edycji zastępuje listę katalogów, pozwala zmienić etykietę klienta, polecenie i zgodę na WP-CLI. Zachowuje tożsamość SSH i zapisuje lokalne szkice. Migracja 013 chroni przed nadpisaniem równoległych zmian.
- Migracja 014 dodaje opcjonalny harmonogram pobierania na VPS i trwałą przerwę po HTTP 429. Pobieranie ręczne i okresowe korzystają ze wspólnej blokady i ostatniego udanego indeksu.
- W Docker Sandbox zweryfikowano migrację z 012, testy Go i go vet, mTLS, ochronę pól SSH, zmianę katalogów, szyfrowane szkice, aktualizację klienta 013 → 019, interfejs w Chromium, aktualizację WordPressa przez SSH i odtworzenie kopii. Harmonogram przetestowano z symulowanym czasem i odpowiedziami 429 oraz 200 bez użycia prawdziwego klucza API. Nie wdrażano na serwerach użytkownika.
- Migracja 015 pozwala rozróżnić aktualne i pominięte witryny przy partial. W laboratorium przeszły ręczne i automatyczne kopie, aktualizacja WP-CLI oraz odtworzenie przy zasymulowanym błędzie sąsiedniego katalogu. Sprawdzono pomijanie niepotwierdzonej witryny i poprawne dane mimo błędu find.
- Dodano blokadę przed wdrożeniem jednym przyciskiem, ochronę zajętego serwera i utrzymanie terminu pobrania Wordfence po odblokowaniu. W Chromium przeszła ponowna próba po zajętości bez kolejnego sprawdzania wersji. Test instalatora potwierdził kontrolę wersji, kopię wolumenu i przywrócenie poprzedniego kontenera po błędzie wdrożenia.

## 020 · Zakres aktualizacji i diagnostyka

- Wdrożono domyślną listę wyjątków w nowych planach i zadaniach ręcznych. Migracja 016 zachowuje wcześniejsze listy zgód. Dodano sprawdzenie zaległego schematu, kontrolę po core update-db i wybór pakietów językowych z uwzględnieniem wykluczeń.
- Historia udostępnia dziennik zakończonego zadania z wynikami kontroli HTTPS, kodami wyjścia i rozpoznanymi komunikatami. Nie przechowujemy pełnych strumieni ani treści odpowiedzi strony.
- W Docker Sandbox przeszły testy Go, go vet, migracje SQLite, kontener SQLCipher z mTLS, aktualizacja klienta 013 → 020 oraz Chromium z przełączaniem trybu i dziennikiem. Test jednostkowy zasymulował HTTP 301 przed zmianami i potwierdził pominięcie danych prywatnych. Sprawdzono filtrowanie listy tłumaczeń na danych syntetycznych.
- W izolowanym WordPressie 7.2 po inwentaryzacji dodano testową wtyczkę. Aktualizacje przez SSH z harmonogramu i ręczna zainstalowały wersję 1.1.0. Po celowym obniżeniu db_version o jeden WP-CLI przywrócił oczekiwaną wartość. Sprawdzono szyfrowane kopie i odtworzenie na pustym celu. Nie wymieniano plików rdzenia, nie pobierano rzeczywistych pakietów językowych i nie testowano witryn klientów.
