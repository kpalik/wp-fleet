# WP Fleet

WP Fleet zarządza WordPressami przez SSH. Serwer Go w Dockerze przechowuje stan w SQLCipher. Lokalny klient łączy się z API przez tunel SSH i mTLS. Pilotaż 020 jest przeznaczony do prób na własnych witrynach testowych.

## Szybki start

1. **Na VPS** zainstaluj serwer [według instrukcji](docs/instalacja.md). Jeżeli masz już przygotowany serwer 009, pomiń ten krok.
2. **Na komputerze** uruchom Docker z Compose. Pobierz i rozpakuj [ZIP](https://github.com/kpalik/wp-fleet/archive/refs/heads/main.zip). Na Windows kliknij **client.cmd**, na macOS lub Linuksie uruchom `sh client.sh`. [Kreator krok po kroku](docs/klient.md) prowadzi przez parowanie i zabezpieczenie profilu.
3. Przy pierwszym parowaniu wklej linię WPF1 z instalatora albo wpisz parametry SSH oraz katalog instalacyjny ręcznie. [Szyfrowana kopia profilu](docs/klient.md#na-drugim-komputerze) umożliwia przeniesienie panelu na drugi komputer.
4. Po starcie otwórz panel pod adresem `http://127.0.0.1:18765`. Wklej kod z terminala i odblokuj bazę. Przed włączeniem planu sprawdź [zasady automatyzacji](docs/automatyzacja.md).

**Przejście na 020.** W Windows uruchom `client.cmd` z wersji 013 lub nowszej i zaakceptuj aktualizację. Przy starszym kliencie rozpakuj nowy ZIP. [Zaktualizuj VPS z panelu](docs/aktualizacja-serwera.md) przez **Sprawdź wersję → Zablokuj i zaktualizuj**. Po odblokowaniu na kontach z wcześniejszym wynikiem partial użyj **Serwery → Szczegóły → Skanuj teraz**. Poprawnie rozpoznane witryny mogą pracować mimo błędu w innym katalogu. Przy kolejnych uruchomieniach Windows zapyta o zgodę na dostępne aktualizacje klienta.

W 020 nowe plany klasycznego WordPressa obejmują również przyszłe wtyczki i motywy. W [zakresie aktualizacji](docs/klient.md#wybór-komponentów) zaznacz tylko wyjątki. Stare listy zgód pozostają aktywne. W **Historii** rozwiń dziennik przy zakończonym zadaniu, aby sprawdzić wyniki poleceń i testu HTTPS.

Domyślnie pobierasz dane Wordfence ręcznie. W 019 możesz [ustawić odstęp w minutach](docs/automatyzacja.md#harmonogram-wordfence) w zakładce Wordfence. Od 015 SQLCipher zachowuje ostatni udany indeks. Po przejściu z 014 pobierz go raz po odnowieniu limitu. W **Witryny → Edytuj plan** wygeneruj [domyślny klucz age](docs/klient.md#domyślny-klucz-age). Zabezpiecz wskazaną kopię profilu na osobnym nośniku.

Numer działającego klienta znajdziesz przy logo. W zakładce **Kopie → Jak rozpakować?** są [instrukcje dla Linuksa i Windows](docs/klient.md#rozpakowanie-kopii). Przy starcie wybierz **K**, aby wyeksportować klucz age bez logowania na VPS.

Po skanie otwórz **Historię**. W **Witryny → Szczegóły** możesz sprawdzić dostępne wersje, wykonać kopię lub zlecić aktualizację bez aktywowania planu. [Instrukcja i wymagania](docs/automatyzacja.md).

W **Serwery → Szczegóły → Edytuj serwer** popraw lub usuń błędne katalogi, potem wybierz **Zapisz i skanuj**. [Formularz edycji](preview/edit-server.png) · [Harmonogram Wordfence](preview/wordfence.png)

[Szczegóły serwera i skan](preview/server.png) · [Podgląd szczegółów witryny](preview/details.png) · [Historia z filtrami](preview/history.png) · [Przykład wyboru aktualizacji](preview/plan.png)

![Panel lokalny z przykładowymi witrynami](preview/browser.png)

## Dokumentacja

- [Aktualizacja serwera z panelu](docs/aktualizacja-serwera.md)
- [Pierwsze połączenie SSH i szkice](docs/klient.md#pierwsze-połączenie-z-hostingiem-wordpress)

- [Instalacja na VPS i uruchomienie panelu](docs/instalacja.md)
- [Praca operatora, monitoring i poprawki bezpieczeństwa](docs/monitoring.md)
- [Kontrakt API](docs/backend.md)

[Wyniki i instrukcja testu odtwarzania WordPressa](docs/test-restore.md) obejmują SSH, tar.gz, age, import SQL i kontrolę HTTP. [Magazyn kopii i tunel SSH](docs/storage.md) opisuje aktualny model przechowywania.

1. [Architektura i dostęp do danych](docs/architektura.md) wyjaśnia, kiedy serwer może działać autonomicznie.
2. [Wymagania i przebieg operacji](docs/operacje.md) określają warunki dopuszczenia witryny do aktualizacji.
3. [Schemat i migracje](docs/baza.md) opisują relacje, odpowiedzialność aplikacji i raporty.
4. [Środowisko i praktyki](docs/rozwoj.md) opisują Windows, Ubuntu i Docker Sandboxes.
5. [Dziennik i plan](docs/dziennik.md) rozdzielają zakres wykonany od planowanego.

## Układ repozytorium

Kod API jest w `cmd/server`, obsługa SQLCipher, migracje, raporty i testy w `db/`. Dockerfile i compose.yaml leżą w katalogu głównym. Klient kontenerowy to `deploy/client.py` i `deploy/web/`. Pakiety współdzielone są w `internal/`. Plany obejmują `apps/desktop` dla Wails oraz `api/` dla OpenAPI.

Zasady dalszej pracy są w [AGENTS.md](AGENTS.md).
