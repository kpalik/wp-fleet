# Architektura i decyzje

**Stan pilotażu 013.** [Klient kontenerowy](klient.md) udostępnia lokalny panel przeglądarkowy. Wolumen wp-fleet-operator przechowuje profil operatora. Szyfrowane migawki profilu trafiają do operator-backups na komputerze. Format i procedurę odtwarzania opisuje [instrukcja](klient.md). API VPS pozostaje dostępne przez SSH i mTLS. W pilotażu klucz bazy chroni lokalna koperta RSA-OAEP i prywatny klucz operatora zabezpieczony hasłem. Certyfikat urządzenia i koperta korzystają z tej samej pary RSA. To uproszczenie pilotażu. Docelowo oddzielić tożsamość mTLS od klucza koperty i przygotować rotację. Klucze SSH są niezależne. Domyślne okno instalatora to tydzień, po restarcie wymagana jest ponowna autoryzacja. Dalsza część dokumentu opisuje architekturę docelową.

[Klient 013](klient.md) utrzymuje szkice w lokalnym pliku szyfrowanym Fernet z osobną solą scrypt. Ścieżka instalacji i szkice są opcjonalnymi elementami archiwum profilu. [Wdrożenie](aktualizacja-serwera.md) jest sterowane z klienta przez SSH. Kontener API nie otrzymuje gniazda Docker.

## ADR 01 · Jeden serwis na prywatnym VPS

| Warstwa | Propozycja | Uzasadnienie |
|---|---|---|
| Serwer | Go, net/http, REST, OpenAPI, TLS 1.3 z mTLS | Jeden proces obsługuje API, planowanie i ograniczoną pulę wykonawców. Klient odpytuje historię po ID zdarzenia. |
| Desktop | [Wails v2](https://v2.wails.io/docs/introduction/), Svelte, TypeScript, WebView2 | Mały interfejs na Windows, wspólne typy Go. Warstwa Go przechowuje klucze i wykonuje żądania. |
| Dane | [SQLCipher](https://www.zetetic.net/sqlcipher/sqlcipher-api/) z SQLite, sterownik Go przez CGO, migracje SQL osadzone w binarce | Jeden lokalny wolumen, jeden zapisujący proces. Osobny test linkowania biblioteki jest warunkiem wydania. |
| Dostęp | [golang.org/x/crypto/ssh](https://pkg.go.dev/golang.org/x/crypto/ssh), SFTP, WP-CLI | Bez stałego agenta na hostingu i bez zależności od wtyczki WP. |
| Kopie | tar.gz, [age](https://github.com/FiloSottile/age), konfigurowalny katalog na VPS | [Magazyn i tunel SSH](storage.md). S3 opcjonalnie jako druga lokalizacja. |
| Wdrożenie | Docker Compose, Linux, obraz wieloetapowy z biblioteką SQLCipher | Bez Redis i osobnej usługi bazy. Proces bez roota, read-only rootfs, tmpfs, cap_drop ALL, no-new-privileges, limit RAM i limit CPU przy obsłudze CFS. |

Wariant rezerwowy UI to Tauri 2 z Rust. Wybrałbym go przy istniejącym zespole Rust. Wails pozwala utrzymać jeden język po obu stronach API. W pierwszym etapie należy potwierdzić pakowanie Windows i integrację magazynu kluczy w odizolowanej maszynie Windows. LinuxKit nie pokrywa testu natywnego WebView2.

## ADR 02 · Kto może otworzyć bazę

Rekomendowany kompromis to odblokowanie na czas określony. Po starcie VPS ma szyfrogram bazy i kopertę z kluczem. Nie ma materiału pozwalającego samodzielnie otworzyć bazę. Po odblokowaniu może pracować przy wyłączonym komputerze tylko do końca sesji.

1. Podczas inicjalizacji desktop generuje losowy 32-bajtowy klucz bazy i szyfruje go przez age dla klucza operatora. Prywatną tożsamość age zabezpiecza hasłem w pliku age scrypt. Kopię tej samej zaszyfrowanej tożsamości przechowywać offline. Utrata wszystkich kopii lub hasła oznacza utratę danych.
2. Oddzielny certyfikat urządzenia służy do mTLS. Klucz klienta chroni magazyn Windows. Zaufanie do CA i pierwszego urządzenia ustala administrator poza API. Serwer sprawdza listę dopuszczonych urządzeń także przed otwarciem bazy. Certyfikat i lista nie zawierają nazw klientów. API dostępne tylko przez prywatną sieć lub VPN.
3. Zablokowany serwer udostępnia urządzeniu tylko stan, kopertę i jednorazowe wyzwanie. Go w desktopie odszyfrowuje kopertę lokalnie i przekazuje klucz bazy w treści żądania mTLS z wyzwaniem związanym z urządzeniem, terminem i sesją. Prywatny klucz operatora pozostaje lokalny. Bez logowania treści, reverse proxy kończącego TLS i kluczy w JavaScript.
4. Serwer otwiera SQLCipher, sprawdza dostawcę i odczyt schematu. Odrzuca zły klucz bez inicjalizowania pustej bazy. Klucze SSH per konto przechowuje wewnątrz szyfrowanego magazynu, bez plików jawnych na VPS. Certyfikat urządzenia sam nie daje prawa do odczytu danych innej sesji.
5. Przykładowy czas sesji to 8 godzin. Przed końcem nie rozpoczynać operacji, które nie zmieszczą się w oknie. Przy blokadzie zatrzymać wykonawców, oznaczyć przerwane prace jako niepewne, zamknąć bazę i zakończyć proces obsługujący sekrety. Wyłączyć core dumps i niezabezpieczony swap. Po restarcie wymagać ponownego odblokowania. Zaległe kopie scalić, aktualizacje przenieść do następnego okna.

| Wariant | Gdy komputer jest offline | Konsekwencja |
|---|---|---|
| Ścisły | Po utracie krótkiego heartbeat blokada | Najbliższy wymaganiu ciągłej obecności klucza. Długie zadania mogą zostać przerwane. |
| Czasowy | Praca do wygaśnięcia sesji | Proponowany do nocnych okien. Wymaga zgody na dostęp VPS w tym czasie. |
| 24/7 po restarcie | Niezależny KMS lub inny zawsze dostępny depozyt | Zmienia warunek wyłączności klucza desktopu. Poza zakresem domyślnym. |

**Granica ochrony.** SQLCipher chroni skradziony wolumen. Administrator przejętego VPS może odczytać dane z pamięci albo podmienić usługę przed odblokowaniem. mTLS tego nie eliminuje. Jeżeli VPS nigdy nie może poznać danych, wykonawca i baza muszą działać po stronie zaufanego urządzenia. Same kopie WP szyfrować do osobnego odbiorcy age. Wykonawca ma wyłącznie klucz publiczny kopii, więc pełny test odtworzenia wymaga osobnego odblokowania.

## ADR 03 · Powierzchnia API

Planowane zasoby to /v1/session, /hosts, /sites, /schedules, /jobs, /events i /reports pod wspólnym prefiksem /v1. Tworzenie pracy przyjmuje typ, identyfikator celu, zatwierdzone parametry i klucz idempotencji. Zwraca 202 i ID. Brak endpointu dowolnej powłoki, SQL i dowolnego URL. Desktop wyświetla kolejno stan blokady, kreator hosta, listę witryn z ostatnią kopią, kolejkę, historię i eksport raportów. Treści z hostów zawsze jako tekst. Bez zdalnych zasobów w WebView. Unieważnienie urządzenia zamyka jego sesję. Przy podejrzeniu wycieku klucza konieczna rotacja klucza DB, koperty i zagrożonych poświadczeń.
