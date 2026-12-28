# Test odtworzenia WordPressa przez SSH

## Kolejka 009

Na WordPressie 7.2 z PHP 8.3.38 i MariaDB 11.4.14 wykonano przez procedury API zapis testowego tokenu i planu. Odpowiedź Wordfence, katalog wtyczek i paczka są lokalne. Wywołano trzy cykle wykonawcy. Dwa zadania wykonały kopię uploadów z SQL i pełną kopię przed zmianą, następnie WP-CLI przez SSH zaktualizował fleet-fixture 1.0.0 do 1.1.0. Sprawdzono stronę przez HTTP przed i po oraz odczytano wersję. Oba archiwa odszyfrowano, w pełnym sprawdzono starą wersję wtyczki. Odtworzenie na pustym celu używa oddzielnej kopii bazowej. Test nie obejmuje TLS witryny, rzeczywistego feedu ani przejścia przez wszystkie ekrany panelu do WordPressa w jednym procesie.

## Rozszerzenie w wersji 008

W ostatniej próbie testowa wtyczka MU zwiększyła liczbę plików do 4132. Odczytano PHP CLI i WWW 8.3.38 oraz 7 komponentów. Zrzut miał 5 611 281 B. Pełne archiwum po zaszyfrowaniu miało 42 904 844 B i SHA-256 `9df33872844e88bc3a732eee00a7a8c241e284eeade1826601976647b201fd47`. Zgodne były sumy wszystkich plików, eksportu SQL i odpowiedzi HTTP. Odszyfrowano też profile uploads i media-themes oraz porównano ich zakresy i zrzuty. Tylko profil pełny został zaimportowany do drugiego WordPressa. Układ Bedrock sprawdzono na syntetycznej strukturze plików.

## Wcześniejsza próba 005

**Wynik z 28 grudnia 2026 r.** Dwa kolejne pełne przebiegi zakończyły się komunikatem RESTORE OK. Każdy przebieg tworzył nową stronę, klucze i bazę. Poniżej pomiary drugiego przebiegu.

| Parametr | Wynik |
|---|---|
| Środowisko | Lokalny Docker Sandbox wp-fleet-dev, prywatne sieci Dockera, bez publikacji portów |
| Oprogramowanie | WordPress 7.2, PHP 8.3, MariaDB 11.4.14, age 1.2.1 |
| Źródło | 4131 plików, rozmiar logiczny drzewa według du 137 999 638 B |
| Zrzut SQL | 5 610 912 B, dwa wpisy w tar.gz |
| Zaszyfrowany obiekt | 42 904 048 B |
| SHA-256 obiektu | `e10e273dd785f3ed04e101b91ece5354d1c611dd6d61776754a2599199e95425` |
| Integralność | Zgodne ścieżki i SHA-256 wszystkich zwykłych plików, identyczny ponowny eksport SQL |
| Kontrola aplikacji | wp core is-installed, strona główna, treść testowego wpisu oraz identyczna binarna zawartość pliku 512 KiB pobranego przez HTTP |

## Przebieg

1. [Orkiestrator](../lab/run.py) tworzy dwa niezależne zestawy Apache, MariaDB i WP-CLI z OpenSSH. Dostęp do SSH odbywa się przez testowy klucz Ed25519. Klucze hostów są pobierane niezależnie przez lokalny Docker w VM. Weryfikacja StrictHostKeyChecking jest włączona. Klucze age powstają w oddzielnym kontenerze bez sieci. Wykonawca otrzymuje początkowo tylko odbiorcę publicznego.
2. [Scenariusz](../lab/site.py) instaluje WordPress, dodaje wpis, binarny plik ze spacją w nazwie i dużą wartość w wp_options. Pobiera dane odniesienia do porównania.
3. [Wykonawca Go](../lab/transfer/main.go) sprawdza miejsce, pobiera zrzut WP-CLI i strumień tar przez dwa kolejne wywołania SSH. Używa pakietu internal/backup. Strumień tar.gz płynie do age i następnie do Volume.Save. Źródło nie tworzy archiwum na dysku. Plik .partial staje się gotową kopią po sprawdzeniu kodów zakończenia i odczycie kontrolnym SHA-256.
4. Orkiestrator zatrzymuje wszystkie trzy kontenery źródłowe i odłącza wykonawcę od ich sieci. Podłącza go do sieci celu i dopiero teraz przekazuje prywatny klucz age. Cel ma pusty katalog i osobną bazę bez tabel.
5. Odtwarzanie w prywatnym katalogu tymczasowym zaczyna się od weryfikacji sumy i pełnego odszyfrowania. Test sprawdza gzip, typy i nazwy wpisów, kolejność części dumpu oraz sumę SQL. Przesyła pliki przez SSH do pustego katalogu, a SQL do wp db import przez stdin. Porównuje dane przed pierwszym żądaniem HTTP.
6. Po próbie usuwa testowe kontenery, wolumeny, prywatne klucze i archiwum. Zostają obrazy oraz kod do ponownego uruchomienia. Kolejna próba wytworzy inną sumę szyfrogramu.

### Próby negatywne

- Zdalny tar przesłał poprawny fragment, po czym polecenie SSH zakończyło się kodem 42. Wykonawca odrzucił wynik. Nie pozostał obiekt ani plik .partial.
- Obcy klucz age nie odszyfrował obiektu. Zmiana ostatniego bajtu również spowodowała błąd odszyfrowania. W obu przypadkach wynik skierowano do urządzenia pustego, przed importem do WordPressa.
- Wczesne próby wykryły nieakceptowanego właściciela pliku klucza publicznego, inicjalizację wolumenu przez Docker oraz konflikt argumentów stdin w Pythonie. Poprawiono właściciela, włączono nocopy i zmieniono przekazywanie strumienia. Nie wyłączono weryfikacji kluczy.

## Jak powtórzyć

W istniejącym środowisku z obrazami uruchomić w PowerShell następujące polecenie.

```powershell
sbx exec wp-fleet-dev python3 -I -B lab/run.py
```

Dla nowej maszyny najpierw przygotować obraz fleet-tools zgodnie z [procedurą](backend.md). Poniższe polecenia wykonuje się w katalogu repozytorium wewnątrz Docker Sandbox z jego własnym Dockerem. Na czas pobierania potrzeba dostępu do Docker Hub i CDN Alpine, w tym cdn.alpinelinux.org.

```sh
docker pull wordpress:php8.3-apache@sha256:02ef7e6591ddaf2d34d17412c4b2119a49097a125739e59ff4cac4c7866e47e8
docker pull mariadb:11.4@sha256:a106fece95d9c406df814614fb6c7922df0687a04b38810c794223e12758eca0
docker build -t wpf-lab-host -f lab/Host.Dockerfile lab
docker build -t wpf-lab-runner -f lab/Runner.Dockerfile lab
```

Po pobraniu wycofać wyjątki sieciowe. Test nie potrzebuje dostępu do Internetu. Standardowy wynik kończy się RESTORE OK i potwierdzeniem usunięcia środowiska. Nie włączać optymalizacji Python wyłączającej asercje.

## Ograniczenia przed wdrożeniem

- Przywracanie pozostaje operacją laboratoryjną.
- Dane są syntetyczne. WordPress używa tej samej domeny testowej. Hasło DB pochodzi z pliku spoza witryny przygotowanego oddzielnie dla każdego środowiska. Test nie obejmuje zmiany domeny, konfiguracji zewnętrznych klientów, poczty, multisite, ruchu sklepu ani odtworzenia praw i właścicieli.
- Zasilenie tabeli tuż przed pomiarem dało statystyki 671 744 B wobec 5 610 912 B eksportu SQL. W laboratorium wystarczył zapas 32 MiB i kontrola w trakcie zapisu. Nie traktować statystyk information_schema jako górnej granicy. Potrzebne są pomiary quota i bezpieczna rezerwacja dla współbieżnych kopii.
- Dla celów porównania test trzyma eksport wzorcowy w pamięci. Przy odtwarzaniu tymczasowo zajmuje miejsce na odszyfrowany tar.gz, tar i SQL wewnątrz kontenera. Przed produkcją dodać limity rozpakowania, kontrolę miejsca na celu i bezpieczny katalog roboczy. Odtwarzanie nie było próbą transferu 10 GiB ani testem rzeczywistego /storage Mikrusa.
