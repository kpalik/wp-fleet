# WP Fleet

Pilotaż 009 dla własnych witryn testowych. Go i SQLCipher w Dockerze, panel Tk w WSL, mTLS przez SSH. Zapisany plan może uruchomić rzeczywistą zmianę na serwerze. Przed włączeniem przeczytaj [zasady automatyzacji](docs/automatyzacja.md).

[Witryny](preview/sites.png) · [Kolejka](preview/queue.png) · [Wordfence](preview/wordfence.png) · [Demo z danymi fikcyjnymi](deploy/demo.py)

## Od czego zacząć

- [Instalacja na VPS i uruchomienie panelu](docs/instalacja.md)
- [Praca operatora, monitoring i poprawki bezpieczeństwa](docs/monitoring.md)
- [Kontrakt API](docs/backend.md)

[Wyniki i instrukcja testu odtwarzania WordPressa](docs/test-restore.md) obejmują SSH, tar.gz, age, import SQL i kontrolę HTTP. [Mikrus i tunel SSH](docs/storage.md) opisuje aktualny model przechowywania.

1. [Architektura i dostęp do danych](docs/architektura.md) wyjaśnia, kiedy serwer może działać autonomicznie.
2. [Wymagania i przebieg operacji](docs/operacje.md) określają warunki dopuszczenia witryny do aktualizacji.
3. [Schemat i migracje](docs/baza.md) opisują relacje, odpowiedzialność aplikacji i raporty.
4. [Środowisko i praktyki](docs/rozwoj.md) opisują Windows, Ubuntu i Docker Sandboxes.
5. [Dziennik i plan](docs/dziennik.md) rozdzielają zakres wykonany od planowanego.

## Układ repozytorium

Kod API jest w `cmd/server`, obsługa SQLCipher, migracje, raporty i testy w `db/`. Dockerfile i compose.yaml leżą w katalogu głównym. Pakiety współdzielone są w `internal/`. Plany obejmują `apps/desktop` dla Wails oraz `api/` dla OpenAPI.

Zasady dalszej pracy są w [AGENTS.md](AGENTS.md).
