# Instalacja pilotażu 009

Na początku użyj własnego testowego hostingu. Zapisanie [planu](automatyzacja.md) może uruchomić zadania w ciągu kilku sekund. Nie wyłączaj obecnych zabezpieczeń ani istniejących backupów.

## 1. Ubuntu na VPS

Wymagane są Bash, Git, OpenSSL, mountpoint, realpath, lokalny Docker Engine z BuildKit oraz dostęp do niego dla użytkownika wdrażającego. Dostęp do Dockera daje bardzo szerokie uprawnienia. Użyj dedykowanego zaufanego konta. Instalator korzysta z docker run i nie wymaga Compose. Repozytorium pozostaje lokalne. Przenieś wp-fleet-009.bundle na serwer przez SCP w sprawdzonej sesji SSH. Z katalogu domowego konta wdrożeniowego wykonaj poniższe polecenia.

```bash
git clone ./wp-fleet-009.bundle wp-fleet
cd wp-fleet
bash install.sh
```

Po publikacji w pierwszym poleceniu można zastąpić plik adresem Git. Zachowaj katalog ~/wp-fleet. Nie zmieniaj nazwy po sparowaniu. Skrypt nie instaluje systemowych pakietów, nie edytuje sshd i nie modyfikuje firewalla.

| Pytanie | Domyślnie | Znaczenie |
|---|---|---|
| Katalog kopii | /storage/wp-fleet | Nowy podkatalog na zamontowanym zasobie. Na innym VPS można wskazać np. /srv/wp-fleet-backups. |
| Port API | 8443 | Dostęp tylko na 127.0.0.1 serwera. |
| Czas sesji | 168 godzin | Po siedmiu dniach lub restarcie wymaga odblokowania. Dopuszczalne 1–720 h. |

Wymagane są prawa tworzenia katalogu oraz ustawienia UID 10001 przez Dockera. Jeśli zamontowany dysk tego nie obsługuje, instalator zgłosi błąd. Nie nadawaj praw 777. Gdy /storage nie jest zamontowany, procedura się zatrzyma. Sprawdź również `findmnt -T /storage`. Na świeżym VPS bez dodatkowego dysku wskaż inną ścieżkę. Używaj wolnego portu. Obraz buduje się na VPS i wymaga pobrania pakietów. Przy bardzo małej pamięci budowa Go może wymagać innej maszyny.

Etap setup buduje obraz, testuje zapis, przygotowuje TLS i wolumen. Serwer wystartuje dopiero podczas parowania. Powtórzenie setup nie aktualizuje obrazu i nie usuwa danych.

## 2. Komputer operatora

Na Windows użyj Ubuntu WSL2 z WSLg. Potrzebne są python3, python3-tk, openssl, openssh-client i Git. Klient pilotażowy ma interfejs Tk. Wails pozostaje wariantem na później. Na komputerze użyj kopii tego samego projektu. W ~/.ssh/config skonfiguruj alias wp-fleet zgodnie z [wzorem](../deploy/ssh-config.example). Wpisz konto wdrożeniowe, host i port podane przez [Mikrusa](https://wiki.mikr.us/logowanie_na_serwery/), a nie domyślny port 22. Zweryfikuj klucz hosta niezależnym kanałem. Klient używa BatchMode. Dla klucza z hasłem odblokuj go lokalnie w ssh-agent. Nie przekazuj agenta na serwer.

```bash
ssh wp-fleet true
python3 deploy/fleetctl.py pair wp-fleet
python3 deploy/fleetctl.py ui wp-fleet
```

Pierwszy krok wymaga już zaufanego wpisu known_hosts. W parowaniu wybierz silne, unikatowe hasło. Klient tworzy lokalnie certyfikat, zaszyfrowany klucz prywatny oraz losowy sekret SQLCipher zabezpieczony RSA-OAEP. Przesyła publiczny certyfikat i jednorazowo podaje klucz bazy na stdin polecenia init przez SSH. Nie przesyła hasła profilu. Para certyfikatów ma ważność 365 dni. Automatyczna rotacja jest do wykonania.

Zabezpiecz offline kopię całego katalogu ~/.local/share/wp-fleet/wp-fleet i hasło przechowuj osobno. Na serwerze zachowaj secrets/bootstrap oraz spójną kopię wolumenu wp-fleet-local-data. Nie usuwaj profilu, nie inicjalizuj ponownie istniejącej bazy. Identyfikator SSH w tej procedurze jest też nazwą lokalnego profilu.

Kliknij **Odblokuj**. Po zamknięciu panelu tunel znika, a odblokowanie pozostaje ważne do wskazanego terminu. Przycisk **Zablokuj** zamyka bazę i anuluje pracę monitoringu. Gdy kończysz pracę na współdzielonym komputerze, zamknij też okno. Po wygaśnięciu odśwież panel. Po restarcie usługa uruchamia się zablokowana.

## 3. Klucze do hostingów

Domyślnie generuj osobny Ed25519 na konto. W zakładce Dodaj serwer wklej otrzymaną komendę do już zalogowanej powłoki konta hostingowego. Polecenie dopisuje część publiczną z restrict i nie duplikuje istniejącego klucza. Restrict blokuje m.in. przekierowania i PTY, ale nadal pozwala uruchamiać polecenia konta. Jeżeli dostawca zarządza kluczami przez panel, skorzystaj z jego mechanizmu. Nie wklejaj prywatnych kluczy do czatu.

Wspólny obecny klucz można zaimportować raz na komputerze operatora, jeśli masz odpowiadającą część prywatną. Przykład:

```bash
python3 deploy/fleetctl.py import wp-fleet --default --key ~/.ssh/hosting
```

Następnie wybierz **Użyj domyślnego**. Import zwykłego klucza z hasłem używa tymczasowej kopii w /dev/shm i zapyta o hasło w terminalu. Oryginał pozostaje bez zmian. Klucze sprzętowe i wymagające interaktywnego MFA nie są obsługiwane. Wewnątrz SQLCipher klucz roboczy nie ma dodatkowego hasła. Przejęcie odblokowanego VPS umożliwia użycie kluczy. Publiczny klucz hosta podany w formularzu jest czymś innym niż klucz logowania. Wymagany jest typ i zawartość base64, np. ssh-ed25519 oraz odpowiedni klucz z panelu hostingu, bez komentarza.

## 4. Dlaczego SSH

Dla jednego operatora wystarczy już udostępniony port SSH i dozwolone przekierowanie TCP na 127.0.0.1. mTLS pozostaje dodatkowym zabezpieczeniem. [Tailscale](https://tailscale.com/docs/reference/faq/firewall-ports) jest alternatywą, gdy potrzebujesz prywatnej sieci dla kilku urządzeń lub masz kłopot z NAT. [Cloudflare Tunnel](https://developers.cloudflare.com/tunnel/concepts/) wykorzystuje połączenia wychodzące. Publiczne proxy HTTPS kończące TLS zmieniałoby granicę zaufania klucza bazy, dlatego taki wariant wymaga osobnego projektu. Nie konfigurowano żadnej z tych usług.

## Zakres potwierdzony

Test lab/install_test.py wykonywał Bash i Docker w microVM z systemem Debian. Sprawdził instalację i jej ponowienie, lokalne wywołanie komend parowania zamiast transportu SSH, prawdziwe mTLS, init, unlock, odczyt magazynu, import klucza i lock. Nie wykonano instalacji na prawdziwym Ubuntu VPS, próby przez adres Mikrusa ani odtworzenia utraconego urządzenia. Panel był testowany w Xvfb z atrapą API. Test WordPress używał osobnego SSH w sieci wewnętrznej.
