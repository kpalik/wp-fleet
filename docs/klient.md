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
2. W polu **Adres VPS** wklej całą linię `WPF1:…` wyświetloną na końcu instalacji. Sprawdź login oraz zewnętrzny adres i port z działającej sesji SSH. Przy NAT nazwa hosta lub port mogą być wewnętrzne. W takim przypadku wybierz **n** i popraw dane. Linia WPF1 zawiera parametry połączenia zakodowane w Base64. Kopiuj ją z własnego, zaufanego terminala. Nie zawiera haseł ani prywatnych kluczy. W starszej instalacji możesz zamiast kodu podać adres, port SSH i login ręcznie. Przykładowo dla `ssh -p 2222 operator@vps.example.org` wpisujesz kolejno `vps.example.org`, `2222`, `operator`. Port 8443 jest portem API, nie wpisuj go w miejsce portu SSH. Podaj ponownie hasło klucza SSH, gdy poprosi o nie agent.
3. Kreator wyświetli polecenie zaczynające się od `(umask 077`. Skopiuj **całe polecenie** i wykonaj je w dotychczasowej, zaufanej sesji na VPS. Dopisuje klucz publiczny do authorized_keys na koncie instalacji. Ten klucz daje dostęp do konta wdrożeniowego. Chroń wolumen i hasło.
4. W tej samej sesji VPS wykonaj `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. Wróć do lokalnego kreatora, naciśnij Enter i porównaj cały odcisk SHA256. Tylko przy zgodności wpisz `yes`. Jeśli serwer nie oferuje klucza hosta Ed25519, kreator nie nawiąże pierwszego połączenia.
5. Po komunikacie **Logowanie SSH działa** podaj katalog projektu na VPS. Domyślna wartość pochodzi z WPF1 lub jest ustawiona na `~/wp-fleet`. Jeśli sklonowano repozytorium gdzie indziej, w katalogu zawierającym install.sh wykonaj na VPS `pwd` i wklej wynik. Możesz też wpisać np. `~/projekty/wp-fleet`. Po udanym parowaniu katalog nie jest potrzebny podczas logowania.
6. Ustaw **osobne hasło profilu bazy** o długości co najmniej 12 znaków i powtórz je. Zachowaj oba hasła w menedżerze haseł. Klient sparuje certyfikat i zainicjuje bazę.
7. Otwórz [panel lokalny](http://127.0.0.1:18765). Wklej kod bieżącej sesji z terminala i kliknij **Połącz**, następnie **Odblokuj**. Nie udostępniaj kodu. Pozostaw terminal otwarty. Panel nie wymaga publicznego portu HTTP na VPS. Używaj aktualnego Dockera i [publikacji wyłącznie na adresie zwrotnym](https://docs.docker.com/engine/network/port-publishing/).
8. Wybierz **Dodaj serwer** i użyj **Generuj Ed25519** dla konta z WordPressem. To drugi, niezależny kierunek SSH. Po skanie kliknij **Odśwież**. Przed włączeniem zadań przeczytaj [zasady automatyzacji](automatyzacja.md).

## Kolejne uruchomienia

Uruchom ten sam skrypt. Naciśnij Enter przy pytaniu o zmianę adresu, podaj hasło SSH i hasło profilu. W przeglądarce użyj nowego kodu. Opcja zmiany adresu dotyczy tylko tej samej instalacji. Klient obsługuje jeden profil VPS na lokalny silnik Docker. Nowy panel generuje klucze hostingów i pozwala użyć wcześniej zapisanego klucza domyślnego. Import pliku klucza pozostaje funkcją starszego klienta.

Zamknięcie karty pozostawia klienta uruchomionego. **Ctrl+C** w terminalu kończy klienta i tunel. Zadania na VPS mogą pracować do wygaśnięcia sesji. Przycisk **Zablokuj** zatrzymuje pracę serwera i zamyka bazę. Po restarcie VPS ponownie odblokuj bazę.

## Automatyczna kopia i przeniesienie profilu

Klient 011 po sparowaniu i przy kolejnych uruchomieniach sprawdza profil po podaniu hasła. Pierwszą kopię oraz zmiany zapisuje w **operator-backups** obok client.cmd lub client.sh. Brak zmian względem ostatniej kopii nie tworzy duplikatu. Plik `operator-….wpfleet` jest weryfikowany przez odszyfrowanie przed publikacją. Starsze kopie pozostają na dysku. Jeżeli zapis się nie uda, kreator wyświetli ostrzeżenie i nadal pozwoli uruchomić panel. Sprawdź miejsce i uprawnienia folderu.

Kopia obejmuje klucz SSH panelu, konfigurację i znane hosty, certyfikaty, zaszyfrowany klucz urządzenia, kopertę klucza bazy, port API i znacznik inicjalizacji. Protokół pliku v1 wykorzystuje [Fernet](https://cryptography.io/en/latest/fernet/) i [scrypt](https://cryptography.io/en/latest/hazmat/primitives/key-derivation-functions/#scrypt) z losową solą oraz hasłem profilu bazy. Użyj długiego unikatowego hasła. Hasło SSH pozostaje oddzielne. Przechowuj oba w menedżerze haseł. Kopia obok klienta nie chroni przed utratą komputera. Przenieś ją na osobny zabezpieczony nośnik. Oddzielnie zachowaj bazę VPS, dane serwera, kopie witryn i klucz prywatny age.

### Na drugim komputerze

1. Rozpakuj nowego klienta. **Przed pierwszym startem** utwórz folder `operator-backups` obok client.cmd i skopiuj do niego swój plik .wpfleet. Zachowaj oryginalną nazwę.
2. Uruchom client.cmd lub sh client.sh. Na pustym wolumenie wybierz numer kopii. Domyślnie pierwsza pozycja jest najnowsza według nazwy pliku. Opcja 0 tworzy nowy profil.
3. Podaj hasło profilu bazy do odszyfrowania. Dalej zaloguj się dotychczasowymi hasłami SSH i profilu. Nie uruchamiaj init ani ponownego parowania VPS.

Kreator nie nadpisuje istniejących danych. Jeśli masz już inny profil na tym komputerze, zachowaj go i użyj odrębnego lokalnego silnika Docker. Odtworzenie przenosi tę samą tożsamość operatora. Nie pozwala odwołać dostępu tylko jednego urządzenia. Kreator obsługuje format .wpfleet. Aby przenieść działający profil 010, uruchom na pierwszym komputerze nowego klienta z dotychczasowym wolumenem i użyj wygenerowanego pliku.

## Gdy coś nie działa

| Objaw | Co sprawdzić |
|---|---|
| Docker nie odpowiada | Sprawdź `docker version`, `docker compose version` i `docker context show`. Wymagany jest lokalny silnik z obsługą [compose run](https://docs.docker.com/reference/cli/docker/compose/run/). |
| Po akceptacji odcisku pojawia się CalledProcessError w kliencie 010 | Pobierz nowego klienta, zachowaj wolumen wp-fleet-operator i podaj faktyczny katalog. Sprawdź, czy konto SSH ma dostęp do install.sh oraz secrets/bootstrap/ready. |
| NanoCPUs can not be set, etap pair | [Zaktualizuj skrypt na VPS i wznów z tym samym profilem](instalacja.md#przerwane-parowanie-i-błąd-nanocpus). |
| Permission denied (publickey) | Zweryfikuj konto, port, uprawnienia ~/.ssh i obecność klucza w authorized_keys. Po ponownym uruchomieniu kreator pokaże tę samą komendę. |
| administratively prohibited | Konto musi mieć prawo do lokalnego przekierowania TCP do 127.0.0.1 na porcie API. Sprawdź AllowTcpForwarding i PermitOpen w konfiguracji SSH oraz ograniczenia przypisane do klucza. |
| Adres zajęty | Zakończ poprzedni panel. Używaj dokładnie 127.0.0.1:18765. Nie publikuj portu na wszystkich interfejsach. |
| Urządzenie już sparowane | Użyj oryginalnego profilu. Zatrzymaj instalację i zabezpiecz dane przed próbą naprawy. |
