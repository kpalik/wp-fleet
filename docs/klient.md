# Panel na komputerze operatora

Masz już komunikat „Serwer przygotowany” po uruchomieniu install.sh na VPS? Zostaw otwartą sesję SSH. Kolejne kroki wykonuj **na własnym komputerze**. Jeśli masz już starszy serwer, [zaktualizuj go w panelu](aktualizacja-serwera.md), aby korzystać z historii i ręcznych zleceń. Starszy komunikat sugerujący fleetctl.py możesz pominąć.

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

### Kolejne uruchomienia w Windows

Przy przejściu z 012 pobierz paczkę 013 jeden raz. Zachowaj stary folder operator-backups i użyj tego samego silnika Docker. Profil pozostaje w wolumenie wp-fleet-operator. Przy starcie **client.cmd** sprawdza wydanie na GitHub. Wpisz **t**, aby zaakceptować, albo naciśnij Enter, żeby pominąć. Nie potrzebujesz Git. Awaria sieci po pierwszej budowie pozwala użyć ostatniej sprawnej wersji. Uruchomienie `.\client.cmd lokalnie` z PowerShell wybiera wersję z paczki. Nowa wersja środowiska uruchomieniowego może wymagać nowego ZIP-a.

Aktualizator pobiera manifest i pliki przez HTTPS z kpalik/wp-fleet. Porównuje SHA-256 z manifestem z tego samego repozytorium. Nie ma niezależnego podpisu wydania. Zaakceptowany klient ma dostęp do profilu operatora. Potwierdzaj wydania tylko jeśli ufasz repozytorium.

### Katalogi do skanowania

Zaloguj się przez SSH na hosting WordPressa, przejdź do katalogu witryny lub katalogu nadrzędnego i wykonaj `pwd -P`. Wklej wynik, np. `/home/login/domains`. Przy kilku lokalizacjach użyj `/home/login/domains|/srv/www`. Dozwolone jest do 12 pełnych ścieżek bez gwiazdek i tyldy. Nie wskazuj katalogu instalacji WP Fleet na VPS.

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
5. Po komunikacie **Logowanie SSH działa** podaj katalog projektu na VPS. Domyślna wartość pochodzi z WPF1 lub jest ustawiona na `~/wp-fleet`. Jeśli sklonowano repozytorium gdzie indziej, w katalogu zawierającym install.sh wykonaj na VPS `pwd` i wklej wynik. Możesz też wpisać np. `~/projekty/wp-fleet`. Katalog jest zapamiętywany zaraz po sprawdzeniu ścieżki, również przy ponowieniu przerwanego parowania.
6. Ustaw **osobne hasło profilu bazy** o długości co najmniej 12 znaków i powtórz je. Zachowaj oba hasła w menedżerze haseł. Klient sparuje certyfikat i zainicjuje bazę.
7. Otwórz [panel lokalny](http://127.0.0.1:18765). Wklej kod bieżącej sesji z terminala i kliknij **Połącz**, następnie **Odblokuj**. Nie udostępniaj kodu. Pozostaw terminal otwarty. Panel nie wymaga publicznego portu HTTP na VPS. Używaj aktualnego Dockera i [publikacji wyłącznie na adresie zwrotnym](https://docs.docker.com/engine/network/port-publishing/).
8. Wybierz **Dodaj serwer** i użyj **Generuj Ed25519** dla konta z WordPressem. To drugi, niezależny kierunek SSH. Po skanie kliknij **Odśwież**. Przed włączeniem zadań przeczytaj [zasady automatyzacji](automatyzacja.md).

## Pierwsze połączenie z hostingiem WordPress

W **Dodaj serwer** podaj adres hostingu i port SSH. Kliknij **Połącz i pokaż odcisk**. Jeżeli pominiesz ten krok, panel poprosi o decyzję przy zapisie kompletnego formularza. Klient pobiera publiczny klucz Ed25519 z komputera operatora, bez wysyłania danych logowania. [Okno pierwszego połączenia](../preview/host-key.png) pokazuje adres, port i odcisk SHA256. Wybierz **Odrzuć** lub **Zaufaj temu kluczowi**. Zmiana adresu lub portu anuluje akceptację. Po zapisie VPS będzie sprawdzał klucz przy logowaniu. Przy różnicy kluczy połączenie zostanie przerwane.

Akceptacja bez sprawdzenia odcisku oznacza zaufanie przy pierwszym połączeniu. Nie zabezpiecza przed podstawieniem innego hosta podczas pierwszej próby. Jeśli masz wcześniej zweryfikowany odcisk, porównaj go przed zgodą lub użyj opcji ręcznej. [Dokumentacja OpenSSH](https://man.openbsd.org/ssh-keyscan) opisuje to ograniczenie.

### Opcjonalne źródła klucza

- W zaufanej konsoli hostingu wykonaj `cat /etc/ssh/ssh_host_ed25519_key.pub`. Wklej linię z pliku publicznego. Jeżeli łączysz się przez bramę, potrzebujesz klucza tej bramy. [Pliki OpenSSH](https://man.openbsd.org/sshd.8).
- Dla OpenSSH spróbuj lokalnie `ssh-keygen -F host` albo `ssh-keygen -F "[host]:2222"`. Wklej jedną właściwą linię z known_hosts. Przy haszowanej nazwie hosta sam sprawdź, czy wyszukałeś właściwy adres i port.
- W MobaXterm możesz użyć wcześniej zweryfikowanego wpisu z sekcji [SSH_Hostkeys] w [MobaXterm.ini](https://web.kudpc.kyoto-u.ac.jp/manual/en/migration). Typowa lokalizacja to `%APPDATA%\MobaXterm\MobaXterm.ini`. Skopiuj tylko właściwą linię zaczynającą się od `sha256-ssh-ed25519@` lub `ssh-ed25519@`. Wklej ją pod **Mam już klucz lub odcisk z MobaXterm**. Dla zapisu SHA256 wybierz **Sprawdź odcisk MobaXterm**. Klient porówna port, adres i odcisk z pobranym kluczem również przy zapisie. W razie niezgodności wyjaśnij zmianę przed dodaniem hostingu.

## Szkice

Pola formularzy **Dodaj serwer** oraz **Plan** są automatycznie zapisywane po 750 ms przerwy w edycji. Możesz także kliknąć **Zapisz szkic** bez wypełnienia pól obowiązkowych. Przed zamknięciem okna poczekaj na komunikat **Szkic zapisany**. Użyj **Nowy formularz**, aby zacząć kolejny serwer. W **Szkice → Dokończ** wrócisz do pól, możesz też usunąć niedokończony wpis.

Szkic nie uruchamia skanowania, nie zmienia planu i nie zastępuje walidacji przy zapisie na VPS. Decyzję o pierwszym zaufaniu potwierdź ponownie po otwarciu szkicu. Przed aktywacją sprawdź wersję i zakres planu. Wygenerowanie klucza SSH jest osobną operacją na VPS, więc usunięcie szkicu nie usuwa klucza.

Dane szkiców znajdują się w szyfrowanym pliku profile/drafts.bin w wolumenie lokalnego klienta. Trafiają do kolejnej kopii profilu przy uruchomieniu. Nie są synchronizowane między komputerami na żywo. Formularze logowania, kod sesji i klucz API Wordfence nie mają automatycznych szkiców. Po nieudanym zapisie klucza API pole można poprawić w otwartym panelu.

## Kolejne uruchomienia

Uruchom ten sam skrypt. Naciśnij Enter przy pytaniu **Zmienić konfigurację WP Fleet?** Podaj hasło SSH i hasło profilu. Odpowiedź t pozwala edytować katalog lub dane połączenia. Dla sparowanego profilu 011 klient spróbuje odczytać ścieżkę z montowania TLS kontenera na VPS. Gdy nie ma uprawnień, ustaw ją ręcznie przy następnym starcie. [Aktualizacja serwera](aktualizacja-serwera.md) wymaga poprawnej ścieżki. W przeglądarce użyj nowego kodu. Opcja zmiany adresu dotyczy tylko tej samej instalacji. Klient obsługuje jeden profil VPS na lokalny silnik Docker. Nowy panel generuje klucze hostingów i pozwala użyć wcześniej zapisanego klucza domyślnego. Import pliku klucza pozostaje funkcją starszego klienta.

Zamknięcie karty pozostawia klienta uruchomionego. **Ctrl+C** w terminalu kończy klienta i tunel. Zadania na VPS mogą pracować do wygaśnięcia sesji. Przycisk **Zablokuj** zatrzymuje pracę serwera i zamyka bazę. Po restarcie VPS ponownie odblokuj bazę.

## Pomoc i obsługa witryny

Znak **?** obok pola pokazuje instrukcję po wskazaniu kursorem, przejściu klawiszem Tab lub dotknięciu. W **Pomocy** znajdziesz opis pól, terminów i wyników zadań. **Szczegóły** zawierają powrót, sprawdzenie wersji oraz jednorazowe operacje. **Edytuj plan** służy do zmiany harmonogramu. [Przykład wypełnienia pól](automatyzacja.md#jak-wypełnić-test-strony).

## Domyślny klucz age

Wejdź w **Witryny → Edytuj plan** i kliknij **Wygeneruj domyślny klucz age**. Klient tworzy lokalnie parę [X25519 w formacie age](https://age-encryption.org/v1). Prywatną część szyfruje hasłem profilu w pliku profile/age.bin. Panel pokazuje klucz publiczny po zapisaniu i sprawdzeniu kopii. Jeśli zapis się nie powiedzie, napraw uprawnienia lub zwolnij miejsce i ponów próbę. Klient zachowa wygenerowaną parę.

Nowe formularze automatycznie używają klucza profilu. Istniejące plany zachowują własnych odbiorców. Zmiana przez **Użyj domyślnego klucza** dotyczy formularza i wymaga zapisu planu dla harmonogramu. Na VPS trafia tylko publiczny odbiorca. Dla wcześniejszych archiwów zachowaj poprzednie klucze.

Skopiuj wskazany plik .wpfleet poza komputer. Kopie sprzed wygenerowania klucza i kopie tworzone przez starsze wersje mogą go nie zawierać. Na drugim komputerze użyj klienta 014 lub nowszego i [odtwórz profil](#na-drugim-komputerze).

### Awaryjny eksport do narzędzia age

Eksport przydaje się wyłącznie przy ręcznym odtwarzaniu archiwum. Użyj zaufanego komputera i folderu poza synchronizacją chmurową. Zatrzymaj panel. Poniższe polecenie wymaga **plików z paczki 014 lub nowszej na dysku**. Wersja pobrana automatycznie do wolumenu 013 nie zmienia lokalnego kodu źródłowego.

```sh
docker compose -f compose.client.yaml run --build --rm --no-deps --entrypoint python3 panel -B /app/recovery.py export-age
```

Po potwierdzeniu EKSPORT i wpisaniu hasła profilu powstanie **jawny** plik operator-backups/fleet-restore.key. Polecenie nie nadpisze istniejącego pliku. Użyj go z `age -d -i operator-backups/fleet-restore.key -o backup.tar.gz backup.tar.gz.age`. Zabezpiecz odszyfrowane dane i usuń roboczy klucz po użyciu.

## Automatyczna kopia i przeniesienie profilu

Klient od wersji 011 po sparowaniu i przy kolejnych uruchomieniach sprawdza profil po podaniu hasła. Pierwszą kopię oraz zmiany zapisuje w **operator-backups** obok client.cmd lub client.sh. Brak zmian względem ostatniej kopii nie tworzy duplikatu. Plik `operator-….wpfleet` jest weryfikowany przez odszyfrowanie przed publikacją. Starsze kopie pozostają na dysku. Jeżeli zapis się nie uda, kreator wyświetli ostrzeżenie i nadal pozwoli uruchomić panel. Sprawdź miejsce i uprawnienia folderu.

Kopia obejmuje klucz SSH panelu, konfigurację i znane hosty, certyfikaty, zaszyfrowany klucz urządzenia, kopertę klucza bazy, port API i znacznik inicjalizacji. Protokół pliku v1 wykorzystuje [Fernet](https://cryptography.io/en/latest/fernet/) i [scrypt](https://cryptography.io/en/latest/hazmat/primitives/key-derivation-functions/#scrypt) z losową solą oraz hasłem profilu bazy. Użyj długiego unikatowego hasła. Hasło SSH pozostaje oddzielne. Przechowuj oba w menedżerze haseł. Kopia obok klienta nie chroni przed utratą komputera. Przenieś ją na osobny zabezpieczony nośnik. Oddzielnie zachowaj bazę VPS, dane serwera, kopie witryn i wszystkie zewnętrzne klucze age. Wygenerowany lokalnie klucz age jest częścią nowych kopii profilu od 014.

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
