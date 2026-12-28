# Instalacja pilotażu 013

**Jeśli serwer jest już przygotowany, przejdź do [instalacji klienta na Windows, macOS lub Linux](klient.md).**

Na początku użyj własnego testowego hostingu. Zapisanie [planu](automatyzacja.md) może uruchomić zadania w ciągu kilku sekund. Nie wyłączaj obecnych zabezpieczeń ani istniejących backupów.

## 1. Ubuntu na VPS

Wymagane są Bash, Git, OpenSSL, mountpoint, flock, cmp, mktemp, realpath, lokalny Docker Engine z BuildKit oraz dostęp do niego dla użytkownika wdrażającego. Dostęp do Dockera daje bardzo szerokie uprawnienia. Użyj dedykowanego zaufanego konta. Instalator korzysta z docker run i nie wymaga Compose. Z katalogu domowego konta wdrożeniowego wykonaj poniższe polecenia.

```bash
git clone https://github.com/kpalik/wp-fleet.git wp-fleet
cd wp-fleet
bash install.sh
```

Przy instalacji offline użyj lokalnego pakietu Git zamiast URL w poleceniu clone. Katalog instalacyjny może być dowolny. Wybierz go przed instalacją. Po instalacji zachowaj ścieżkę, bo Docker używa jej do montowania certyfikatów. Skrypt nie instaluje systemowych pakietów, nie edytuje sshd i nie modyfikuje firewalla.

| Pytanie | Domyślnie | Znaczenie |
|---|---|---|
| Katalog kopii | /storage/wp-fleet | Nowy podkatalog na zamontowanym zasobie. Na innym VPS można wskazać np. /srv/wp-fleet-backups. |
| Port API | 8443 | Dostęp tylko na 127.0.0.1 serwera. |
| Czas sesji | 168 godzin | Po siedmiu dniach lub restarcie wymaga odblokowania. Dopuszczalne 1–720 h. |

Wymagane są prawa tworzenia katalogu oraz ustawienia UID 10001 przez Dockera. Jeśli zamontowany dysk tego nie obsługuje, instalator zgłosi błąd. Nie nadawaj praw 777. Gdy /storage nie jest zamontowany, procedura się zatrzyma. Sprawdź również `findmnt -T /storage`. Na świeżym VPS bez dodatkowego dysku wskaż inną ścieżkę. Używaj wolnego portu. Obraz buduje się na VPS i wymaga pobrania pakietów. Przy bardzo małej pamięci budowa Go może wymagać innej maszyny.

Etap setup buduje obraz, testuje zapis, przygotowuje TLS i wolumen. Serwer wystartuje dopiero podczas parowania. Powtórzenie setup nie aktualizuje obrazu i nie usuwa danych.

### Przerwane parowanie i błąd NanoCPUs

Jeśli klient zgłosił błąd 125 na etapie pair z tekstem `NanoCPUs can not be set`, wejdź na VPS do katalogu użytego przy instalacji i wykonaj `git pull --ff-only origin main`. Poprawka 011.1 jest w skrypcie instalatora. Nie wymaga ponownego setup ani przebudowy obrazu.

Uruchom ponownie dotychczasowy klient 011 z tym samym wolumenem wp-fleet-operator. Zachowaj klucz SSH, wpisz dotychczasowy katalog i to samo hasło profilu bazy, nawet gdy kreator pyta o nowe. Wznowienie wymaga zgodności obu zapisanych certyfikatów z certyfikatem klienta, pierwotnego wolumenu i braku kontenera oraz pliku bazy. Gdy sprawdzenie się nie powiedzie, zachowaj dane do diagnostyki.

Skrypt sprawdza obsługę [limitu CPU](https://docs.docker.com/engine/containers/resource_constraints/) w Dockerze. Na obsługiwanych systemach żąda limitu jednego CPU. Przy braku CFS pomija ten limit i wypisuje ostrzeżenie. Pozostawia żądanie limitu pamięci 512 MiB i dotychczasowe zabezpieczenia kontenera. Jeżeli używasz ręcznego wariantu Compose bez CFS, ustaw FLEET_CPUS=0. Ustawienie dotyczy serwera.

### Przekazanie ustawień do klienta

Po udanej instalacji zachowaj otwarte okno SSH. Na komputerze operatora uruchom klienta i wklej linię **WPF1:…** w pole adresu. Zawiera nazwę hosta, port SSH widoczny na VPS, login, pełny katalog i, gdy jest dostępny, odcisk Ed25519. Porównaj je z danymi używanymi przy logowaniu. Kreator pozwala poprawić wartości. Klucz prywatny operatora powstaje lokalnie. Dane WPF1 są zakodowane, nie są tajnym tokenem dostępu.

W wersji 011 ponownie pokażesz instrukcję poleceniem `bash install.sh client` w katalogu instalacji. Na starszym serwerze po prostu wpisz parametry ręcznie. Aktualizacja VPS nie jest wymagana. Przy już sparowanym urządzeniu użyj [kopii profilu](klient.md#na-drugim-komputerze).

## 2. Komputer operatora

Na Windows uruchom **client.cmd**, na macOS lub Linux **sh client.sh**. Zobacz [kompletną instrukcję klienta kontenerowego](klient.md). Poniższe kroki dotyczą tylko wcześniejszego wariantu Tk.

### Klient Tk

Dla istniejącego profilu Tk na Windows użyj Ubuntu WSL2 z WSLg. Potrzebne są python3, python3-tk, openssl, openssh-client i Git. Klient pilotażowy ma interfejs Tk. Wails pozostaje wariantem na później. Na komputerze użyj kopii tego samego projektu. W ~/.ssh/config skonfiguruj alias wp-fleet zgodnie z [wzorem](../deploy/ssh-config.example). Wpisz konto wdrożeniowe, adres i rzeczywisty port SSH serwera. Zweryfikuj klucz hosta niezależnym kanałem. Klient używa BatchMode. Dla klucza z hasłem odblokuj go lokalnie w ssh-agent. Nie przekazuj agenta na serwer.

```bash
ssh wp-fleet true
python3 deploy/fleetctl.py pair wp-fleet
python3 deploy/fleetctl.py ui wp-fleet
```

Pierwszy krok wymaga już zaufanego wpisu known_hosts. W parowaniu wybierz silne, unikatowe hasło. Klient tworzy lokalnie certyfikat, zaszyfrowany klucz prywatny oraz losowy sekret SQLCipher zabezpieczony RSA-OAEP. Przesyła publiczny certyfikat i jednorazowo podaje klucz bazy na stdin polecenia init przez SSH. Nie przesyła hasła profilu. Para certyfikatów ma ważność 365 dni. Automatyczna rotacja jest do wykonania.

Zabezpiecz offline kopię całego katalogu ~/.local/share/wp-fleet/wp-fleet i hasło przechowuj osobno. Na serwerze zachowaj secrets/bootstrap oraz spójną kopię wolumenu wp-fleet-local-data. Nie usuwaj profilu, nie inicjalizuj ponownie istniejącej bazy. Identyfikator SSH w tej procedurze jest też nazwą lokalnego profilu.

Kliknij **Odblokuj**. Po zamknięciu panelu tunel znika, a odblokowanie pozostaje ważne do wskazanego terminu. Przycisk **Zablokuj** zamyka bazę i anuluje pracę monitoringu. Gdy kończysz pracę na współdzielonym komputerze, zamknij też okno. Po wygaśnięciu odśwież panel. Po restarcie usługa uruchamia się zablokowana.

## 3. Klucze do hostingów

W panelu 013 wystarczy zaakceptować [odcisk hosta](klient.md#pierwsze-połączenie-z-hostingiem-wordpress). Dane można uzupełniać w szkicu. [Aktualizację samego serwera](aktualizacja-serwera.md) uruchamia się z panelu.

Domyślnie generuj osobny Ed25519 na konto. W zakładce Dodaj serwer wklej otrzymaną komendę do już zalogowanej powłoki konta hostingowego. Polecenie dopisuje część publiczną z restrict i nie duplikuje istniejącego klucza. Restrict blokuje m.in. przekierowania i PTY, ale nadal pozwala uruchamiać polecenia konta. Jeżeli dostawca zarządza kluczami przez panel, skorzystaj z jego mechanizmu. Nie wklejaj prywatnych kluczy do czatu.

W poprzednim kliencie Tk wspólny klucz można zaimportować raz na komputerze operatora, jeśli masz odpowiadającą część prywatną. Przykład:

```bash
python3 deploy/fleetctl.py import wp-fleet --default --key ~/.ssh/hosting
```

Następnie wybierz **Użyj domyślnego**. Import zwykłego klucza z hasłem używa tymczasowej kopii w /dev/shm i zapyta o hasło w terminalu. Oryginał pozostaje bez zmian. Klucze sprzętowe i wymagające interaktywnego MFA nie są obsługiwane. Wewnątrz SQLCipher klucz roboczy nie ma dodatkowego hasła. Przejęcie odblokowanego VPS umożliwia użycie kluczy. Publiczny klucz hosta podany w formularzu jest czymś innym niż klucz logowania. W kliencie Tk wymagany jest typ i zawartość base64, np. ssh-ed25519 oraz odpowiedni klucz z panelu hostingu, bez komentarza.

## 4. Dlaczego SSH

Dla jednego operatora wystarczy już udostępniony port SSH i dozwolone przekierowanie TCP na 127.0.0.1. mTLS pozostaje dodatkowym zabezpieczeniem.

## Zakres potwierdzony

Test lab/install_test.py wykonywał Bash i Docker w microVM z systemem Debian. Sprawdził instalację i jej ponowienie, lokalne wywołanie komend parowania zamiast transportu SSH, prawdziwe mTLS, init, unlock, odczyt magazynu, import klucza i lock. W laboratorium nie sprawdzono instalacji na zewnętrznym VPS ani odtworzenia utraconego urządzenia. Starszy panel Tk był testowany w Xvfb z atrapą API. Testy klienta kontenerowego opisuje [dziennik](dziennik.md). Test WordPress używał osobnego SSH w sieci wewnętrznej.
