# Panel na komputerze operatora

Masz już komunikat „Serwer przygotowany” po uruchomieniu install.sh na VPS? Zostaw otwartą sesję SSH. Kolejne kroki wykonuj **na własnym komputerze**. Wersja serwera 009 obsługuje tego klienta bez reinstalacji. Starszy komunikat sugerujący fleetctl.py możesz pominąć.

Jeżeli masz już sparowany profil Tk lub WSL i działającą bazę, pozostań przy [dotychczasowym kliencie](instalacja.md#klient-tk). Nowy kreator obsługuje pierwsze parowanie. Nie usuwaj istniejących certyfikatów i nie inicjuj ponownie bazy.

## Windows

1. Uruchom [Docker Desktop](https://docs.docker.com/desktop/setup/install/windows-install/) w trybie kontenerów Linux i poczekaj na gotowość silnika. Możesz używać backendu WSL2. Wszystkie polecenia poniżej wykonasz z Windows. Nie trzeba instalować Pythona ani otwierać Ubuntu.
2. Pobierz [ZIP projektu](https://github.com/kpalik/wp-fleet/archive/refs/heads/main.zip). W Eksploratorze wybierz **Wyodrębnij wszystkie**. Otwórz rozpakowany katalog zawierający client.cmd i compose.client.yaml.
3. Kliknij dwukrotnie **client.cmd**. Jeśli masz już repozytorium i Git, alternatywnie otwórz PowerShell w lokalnym katalogu projektu i wykonaj poniższe polecenia.

```powershell
git pull --ff-only
.\client.cmd
```

Pierwszy start buduje obraz. Gdy pojawi się pytanie o hasło, przejdź do kreatora poniżej. Podczas wpisywania hasła terminal niczego nie pokazuje.

## macOS i Linux

Uruchom Docker Desktop lub lokalny Docker Engine z wtyczką Compose. W terminalu komputera wykonaj poniższe polecenia. Jeśli kod już masz, wystarczy ostatnie polecenie w katalogu projektu.

```sh
git clone https://github.com/kpalik/wp-fleet.git
cd wp-fleet
sh client.sh
```

## Kreator pierwszego połączenia

1. **Enter passphrase** oznacza nowe hasło klucza SSH panelu. Wpisz je dwukrotnie. Klucz powstaje w wolumenie lokalnego Dockera. Twój dotychczasowy klucz SSH pozostaje bez zmian.
2. Podaj adres, port SSH i login konta, na którym uruchomiono instalator. Przykładowo dla `ssh -p 2222 operator@vps.example.org` wpisujesz kolejno `vps.example.org`, `2222`, `operator`. Port 8443 jest portem API, nie wpisuj go w miejsce portu SSH. Podaj ponownie hasło klucza SSH, gdy poprosi o nie agent.
3. Kreator wyświetli polecenie zaczynające się od `(umask 077`. Skopiuj **całe polecenie** i wykonaj je w dotychczasowej, zaufanej sesji na VPS. Dopisuje klucz publiczny do authorized_keys na koncie instalacji. Ten klucz daje dostęp do konta wdrożeniowego. Chroń wolumen i hasło.
4. W tej samej sesji VPS wykonaj `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. Wróć do lokalnego kreatora, naciśnij Enter i porównaj cały odcisk SHA256. Tylko przy zgodności wpisz `yes`. Jeśli serwer nie oferuje klucza hosta Ed25519, kreator nie nawiąże pierwszego połączenia.
5. Ustaw **osobne hasło profilu bazy** o długości co najmniej 12 znaków i powtórz je. Zachowaj oba hasła w menedżerze haseł. Klient sparuje certyfikat i zainicjuje bazę.
6. Otwórz [panel lokalny](http://127.0.0.1:18765). Wklej kod bieżącej sesji z terminala i kliknij **Połącz**, następnie **Odblokuj**. Nie udostępniaj kodu. Pozostaw terminal otwarty. Panel nie wymaga publicznego portu HTTP na VPS. Używaj aktualnego Dockera i [publikacji wyłącznie na adresie zwrotnym](https://docs.docker.com/engine/network/port-publishing/).
7. Wybierz **Dodaj serwer** i użyj **Generuj Ed25519** dla konta z WordPressem. To drugi, niezależny kierunek SSH. Po skanie kliknij **Odśwież**. Przed włączeniem zadań przeczytaj [zasady automatyzacji](automatyzacja.md).

## Kolejne uruchomienia

Uruchom ten sam skrypt. Naciśnij Enter przy pytaniu o zmianę adresu, podaj hasło SSH i hasło profilu. W przeglądarce użyj nowego kodu. Opcja zmiany adresu dotyczy tylko tej samej instalacji. Klient obsługuje jeden profil VPS na lokalny silnik Docker. Nowy panel generuje klucze hostingów i pozwala użyć wcześniej zapisanego klucza domyślnego. Import pliku klucza pozostaje funkcją starszego klienta.

Zamknięcie karty pozostawia klienta uruchomionego. **Ctrl+C** w terminalu kończy klienta i tunel. Zadania na VPS mogą pracować do wygaśnięcia sesji. Przycisk **Zablokuj** zatrzymuje pracę serwera i zamyka bazę. Po restarcie VPS ponownie odblokuj bazę.

## Kopia profilu

Wolumen **wp-fleet-operator** zawiera klucz SSH, certyfikaty i kopertę klucza bazy. Utrata wolumenu może uniemożliwić odblokowanie danych. Nie usuwaj wolumenu podczas porządkowania Dockera. Kopia kodu z GitHub nie zawiera profilu.

Po zatrzymaniu panelu w katalogu projektu wykonaj poniższe polecenie w **cmd.exe** na Windows lub w powłoce macOS/Linux. Nie używaj przekierowania binarnego w starszym PowerShell. Wybierz nową nazwę pliku, aby nie nadpisać poprzedniej kopii.

```sh
docker compose -f compose.client.yaml run --rm -T --entrypoint tar panel -C /home/operator -czf - .ssh profile > ../wp-fleet-operator.tar.gz
```

Zweryfikuj zawartość przez `tar -tzf ../wp-fleet-operator.tar.gz`. Zabezpiecz archiwum na szyfrowanym nośniku poza komputerem. Tar.gz sam w sobie nie szyfruje danych. Na nowym komputerze przed pierwszym startem, wyłącznie do pustego profilu, odtwórz zaufaną kopię poleceniem w tej samej powłoce.

```sh
docker compose -f compose.client.yaml run --build --rm -T --entrypoint tar panel -C /home/operator -xzf - < ../wp-fleet-operator.tar.gz
```

Oddzielnie zachowaj dane serwera i prywatną tożsamość age do odtwarzania kopii witryn.

## Gdy coś nie działa

| Objaw | Co sprawdzić |
|---|---|
| Docker nie odpowiada | Sprawdź `docker version`, `docker compose version` i `docker context show`. Wymagany jest lokalny silnik z obsługą [compose run](https://docs.docker.com/reference/cli/docker/compose/run/). |
| Permission denied (publickey) | Zweryfikuj konto, port, uprawnienia ~/.ssh i obecność klucza w authorized_keys. Po ponownym uruchomieniu kreator pokaże tę samą komendę. |
| administratively prohibited | Konto musi mieć prawo do lokalnego przekierowania TCP do 127.0.0.1 na porcie API. Sprawdź AllowTcpForwarding i PermitOpen w konfiguracji SSH oraz ograniczenia przypisane do klucza. |
| Adres zajęty | Zakończ poprzedni panel. Używaj dokładnie 127.0.0.1:18765. Nie publikuj portu na wszystkich interfejsach. |
| Urządzenie już sparowane | Użyj oryginalnego profilu. Zatrzymaj instalację i zabezpiecz dane przed próbą naprawy. |
