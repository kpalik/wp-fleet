# Wymagania i kryteria odbioru

Wersja 020 wymaga zakresu obejmującego nowe składniki z trwałymi wykluczeniami, zachowania wcześniejszych zgód, weryfikacji schematu WP i rozróżnienia błędów testu HTTPS. Operator ma widzieć przebieg zadania po zakończeniu bez dostępu do plików hostingu.

Po skanie częściowym serwer 019 ma dopuszczać ręczne i automatyczne zadania wyłącznie dla witryn z potwierdzonymi metadanymi z ostatniego skanu. Odmowa podaje powód. Aktualizacja VPS ma zapisywać szkice, sprawdzać bezczynność i blokować bazę po jednej decyzji operatora.

Wersja 019 wymaga zastępowania listy katalogów bez zmiany konta SSH, możliwości zapisania niepełnej edycji lokalnie, ochrony przed równoczesnymi zmianami i ponownego skanu po zapisie. Harmonogram Wordfence ma być opcjonalny, wspólny dla wszystkich witryn, konfigurowalny w minutach i domyślnie wyłączony. Po błędzie zachowuje działający indeks. Pobieranie ręczne i okresowe mają wspólną blokadę po 429.

Wersja 018 wymaga kopiowania komendy SSH, natychmiastowego zapisu szkicu z identyfikatorem klucza i możliwością potwierdzenia wykonania, szczegółów serwera, skanowania na żądanie także w stanie pending oraz dopisywania katalogów. Błędy skanowania mają być czytelne w historii i przy serwerze. Wybór komponentów wymaga zbiorczego zaznaczania i odznaczania.

Wersja 017 wymaga tabeli komponentów i automatycznego sprawdzenia wersji po aktualizacji ręcznej i zaplanowanej. Lista witryn i kropka w menu wskazują najpilniejszą dostępną aktualizację. Brak danych nie może dawać zielonego statusu. Historia ma pokazywać do 30 zdarzeń na stronie i obsługiwać łączne filtrowanie dat, serwera, witryny, rodzaju oraz etapu.

Wersja 016 wymaga czytelnych nazw kopii i obsługi wcześniejszych archiwów, domyślnej instrukcji rozpakowania na Ubuntu, wariantu pobrania odszyfrowanego tar.gz na Windows oraz eksportu age z działającej wersji klienta. Numer klienta ma być widoczny przy logo.

Wersja 015 wymaga trwałości indeksu po odblokowaniu oraz po nieudanej ręcznej próbie. Każde pole ma instrukcję pod znakiem zapytania. Pomoc zbiera terminy i reguły. Ze szczegółów witryny można wrócić, sprawdzić wersje, wykonać kopię i dla klasycznej instalacji uruchomić aktualizację. Elementy do zmiany wybiera się z listy.

Wersja 014 wymaga lokalnej generacji domyślnej pary age, szyfrowanej kopii klucza i odtwarzania na drugim urządzeniu. Zachowujemy odbiorców istniejących planów. Lista witryn pokazuje aktualizacje zgłaszane przez WordPress. Dostęp do Wordfence wymaga jawnego potwierdzenia każdego pobrania. Status zapisu tokenu i wynik pobrania mają być rozróżnialne, w tym po HTTP 429.

Wersja 013 wymaga historii zdarzeń również bez planu, ręcznej kopii oraz ręcznej aktualizacji wybranych komponentów z kontrolą strony i pełną kopią przed zmianą. Zlecenia nie aktywują automatyki. Windows sprawdza wydanie przy starcie i wymaga zgody przed instalacją. [Zasady działania](automatyzacja.md).

Wersja 012 wymaga zapamiętania katalogu VPS, świadomej akceptacji klucza przy pierwszym połączeniu, zachowania niepełnych formularzy jako nieaktywnych szkiców oraz [wdrażania WP Fleet z panelu](aktualizacja-serwera.md). Dane uwierzytelniające nie podlegają automatycznemu zapisowi szkiców.

Wersja 011.1 wymaga obsługi VPS bez limitów CFS oraz wznowienia przerwanego parowania wyłącznie dla tego samego certyfikatu przed utworzeniem kontenera i bazy. [Procedura](instalacja.md#przerwane-parowanie-i-błąd-nanocpus).

Wersja 011 dodaje ręcznie wybierany katalog VPS, przekazanie parametrów po instalacji, szyfrowany eksport zmienionego profilu i odtwarzanie na pustym urządzeniu. Błędne hasło lub naruszona kopia muszą zatrzymać odtworzenie bez nadpisywania danych.

Wersja 010 wymaga lokalnego klienta dla Windows, macOS i Linuksa, parowania przez SSH bez montowania katalogu użytkownika oraz zachowania profilu między uruchomieniami. [Instrukcja klienta](klient.md) opisuje obsługiwany wariant.

Zakres wdrożony w 009 opisuje [automatyzacja](automatyzacja.md). Poniższe wymagania docelowe obejmują też funkcje planowane.

R1–R5 opisują docelowe kryteria. Częściową realizację opisuje [monitoring](monitoring.md). Po starcie serwer wymaga zaufanego certyfikatu, jednorazowego wyzwania oraz klucza bazy, zanim zwróci liczbę witryn. Restart, ręczna blokada i upływ terminu odbierają dostęp. [Zakres testów](backend.md).

Zakładamy hosting Unix z SSH i WordPress single-site. Jedno konto SSH należy do jednego klienta. Kilka kont może wskazywać ten sam serwer. Multisite, Bedrock, współdzielone tabele i nietypowe katalogi danych wymagają osobnego profilu, do tego czasu tylko inwentaryzacja.

## R1 · Dodawanie konta

Operator podaje host, port, użytkownika, klucz, oczekiwany klucz publiczny hosta lub potwierdzony niezależnie odcisk SHA-256 oraz dozwolone katalogi. Klucz hosta porównać przed uwierzytelnieniem, przy zmianie zablokować konto. Używać wyłącznie logowania kluczem, bez roota, sudo, przekazywania agenta i tuneli. Ograniczyć adresy docelowe do zatwierdzonych hostów, blokować adresy metadanych i połączenia lokalne. Zapisać próbę, wynik, czasy i kody błędów. Odróżnić DNS, timeout, zmianę klucza i brak autoryzacji.

## R2 · Automatyczne wykrywanie

1. Po udanym teście odczytać katalog domowy i możliwości SFTP, powłoki, PHP CLI, WP-CLI, tar i narzędzi MySQL. Przy braku korzeni zaproponować katalog domowy do zatwierdzenia. Skan tylko w zatwierdzonych korzeniach po kanonizacji, bez podążania za symlinkami. Limity głębokości, czasu, plików i wyników. Raportować pominięcia.
2. Wyszukać zestaw wp-load.php, wp-includes/version.php i wp-admin. Dopuścić wp-config.php poziom wyżej w dozwolonym zakresie. Nie pobierać jego treści na potrzeby skanu. Unikalność według konta i ścieżki kanonicznej. Nie oznaczać witryn jako zaginionych po niepełnym skanie.
3. Znaleźć PHP i wp przez command -v, profile dostawców i jawne nadpisania. Sprawdzić właściciela, uprawnienia i pochodzenie przed wykonaniem. Nie uruchamiać znalezionych w drzewie WWW plików PHAR. Rozróżnić PHP + PHAR i wykonywalny wrapper. Sprawdzić rzeczywiste PHP przez wp --info. Zachować działającą parę per witryna. Brak pary daje kandydata z przyczyną. Nie instalować automatycznie binariów.
4. Dla zatwierdzonego środowiska użyć [core is-installed](https://developer.wordpress.org/cli/commands/core/is-installed/), core version i list komponentów JSON. Wskazywać --path, ograniczać rozmiar danych, wyłączyć ładowanie zwykłych wtyczek i motywów tam, gdzie możliwe. WP-CLI może wykonać kod konfiguracji i mu-plugins. Pierwsze uruchomienie na niezaufanej stronie wymaga akceptacji. Ograniczyć konfigurację WP-CLI i środowisko procesu.
5. SSH exec zwykle przekazuje ciąg do powłoki. Używać stałych szablonów, walidacji parametrów i cytowania każdego argumentu POSIX. Odrzucać znaki sterujące, opcje w nazwach komponentów i wyjście poza korzeń. Testować spacje, apostrofy, znaki dolara i Unicode. Ponowny skan aktualizuje rekordy bez duplikatów i zachowuje ręczne ustawienia.

## R3 · Kopia przed zmianą

[Test odtworzenia](test-restore.md) potwierdził działanie strumienia i odtworzenie pojedynczej witryny bez ruchu zewnętrznego. Warunkiem odbioru jest zgodność ścieżek i treści plików, eksportu SQL oraz wyniku kontroli HTTP po odłączeniu źródła. Pozostałe warunki produkcyjne nadal obowiązują.

- Ustalić zakres plików, dodatkowe katalogi, konfigurację i własność tabel. Przy współdzielonej DB nie eksportować całej bazy. Sprawdzić uprawnienia, przestrzeń, zgodność narzędzi oraz poprzedni stan HTTP. Dla aktywnych sklepów wymagać uzgodnionego zatrzymania zapisów lub spójnego snapshotu. Sam tryb konserwacji WP nie gwarantuje spójności.
- Strumieniować [wp db export](https://developer.wordpress.org/cli/commands/db/export/) i tar osobnymi kanałami SSH. Osobno kontrolować stderr i kody wyjścia. Nie zapisywać dumpu w public_html. Dołączyć manifest wersji i sum. Złożyć tar.gz, zaszyfrować age i zapisać w katalogu podłączonym do VPS zgodnie z [R6](storage.md). Druga kopia może trafić poza VPS.
- Sprawdzić liczbę bajtów i SHA-256 szyfrogramu niezależnym odczytem. Dopiero wtedy ustawić verified_at. ETag nie zastępuje sumy. Osobno oznaczać próbne odtworzenie w izolacji bez poczty i ruchu wychodzącego. Propozycja retencji to 14 dziennych i 8 tygodniowych, bez usuwania ostatniej dobrej kopii ani kopii używanej przez zadanie.
- Odtwarzanie wymaga wyboru zakresu, udostępnienia klucza kopii w zaufanym środowisku i potwierdzenia celu. Sprawdzić manifest, zablokować niebezpieczne ścieżki archiwum, odtworzyć do pustego katalogu i osobnej DB, przetestować, dopiero potem przełączyć. Nie nadpisywać automatycznie nowych zamówień.

## R4 · Aktualizacje

Domyślnie podgląd planu. Po akceptacji polityki automatyzować wybrane poprawki rdzenia i dozwolone komponenty w oknie UTC. Duże wersje, zmiana PHP i płatne rozszerzenia bez pewnego źródła wymagają decyzji. Jedna próbna witryna przed większą partią. Pierwszy błąd wstrzymuje partię.

Przed zmianą sprawdzić zdrowie HTTP na zatwierdzonym adresie, stan wersji, dostępność pakietu, zgodność PHP, świeżą zweryfikowaną kopię z tego zadania i blokadę hosta. Zapisać zamiar przed wywołaniem. Aktualizować pojedynczo do zapisanej wersji przez [core update](https://developer.wordpress.org/cli/commands/core/update/), plugin update lub theme update. W razie potrzeby wykonać core update-db. Porównać wersje, [sumy rdzenia](https://developer.wordpress.org/cli/commands/core/verify-checksums/), stan konserwacji i ustalony znacznik strony przez HTTPS. Nie wyłączać weryfikacji TLS. Po błędzie zatrzymać zmiany i pokazać procedurę odzyskania. Nie powtarzać w ciemno poleceń zmieniających stan.

## R5 · Harmonogram i audyt

Jedna aktywna operacja na konto, proponowany limit globalny 3. Harmonogram inicjalnie wyłączony. Klucz powtórzeń składa się z harmonogramu i terminu UTC. Transakcja rezerwuje zadanie i zapisuje zdarzenie. Pracownik odnawia dzierżawę. Gdy wygasa, zadanie przechodzi w unknown i blokuje kolejne do weryfikacji stanu. Ponawiać tylko bezpieczne odczyty z limitem i rosnącą przerwą. Dwa konta z dostępem do tej samej witryny wymagają wykluczenia duplikatu przed aktywacją.

Każdy krok ma początek i wynik, aktora, czas oraz kod z zamkniętego słownika. Dotyczy też eksportów, zmian konfiguracji i odtworzeń. Bez surowego stdout i stderr, haseł i pełnych komend powłoki. Gdy nie można zapisać zamiaru, nie podejmować operacji. Przed odblokowaniem dostępny jest tylko oddzielny techniczny dziennik bez danych klientów. Raporty okresowe w UI i CSV z ochroną przed formułami arkusza. Eksport jest jawną kopią danych i wymaga świadomego wyboru lokalizacji.
