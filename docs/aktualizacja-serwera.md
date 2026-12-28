# Aktualizacja WP Fleet z panelu

Funkcja klienta od wersji 012 dla działającego, sparowanego serwera zainstalowanego przez install.sh. Nie musisz wcześniej aktualizować instalatora na VPS. Rozpakuj nowego klienta i uruchom go w tym samym lokalnym silniku Docker. Zachowaj wolumen wp-fleet-operator i kopie profilu.

1. Zaloguj się do panelu. Jeśli przeglądarka pokazuje starszy interfejs, odśwież kartę. W sekcji **Aktualizacja WP Fleet na VPS** kliknij **Sprawdź wersję**. Zobaczysz identyfikatory obrazu, katalogu Git i gałęzi main. Wcześniejsze obrazy nie miały etykiety wersji. Jednorazowe wdrożenie oznaczy obraz.
2. Przed aktualizacją upewnij się, że nie trwają zadania. Użyj **Zablokuj**. Blokada wstrzymuje automatykę i może przerwać trwającą pracę. Nie odblokowuj bazy z innego urządzenia w trakcie aktualizacji.
3. Kliknij ponownie **Sprawdź wersję**, następnie **Zaktualizuj serwer**. Potwierdź konkretny commit. Zostaw otwarte terminal i panel do zakończenia. Operacja trwa zwykle dłużej przy pierwszej budowie.
4. Po potwierdzeniu wersji kliknij **Odblokuj**. Dopiero wtedy serwer otwiera SQLCipher i wykonuje ewentualne migracje. Sprawdź kolejkę i działanie monitoringu.

## Jak działa wdrożenie

Klient używa konta SSH wdrożenia. Potrzebuje prawa wykonywania poleceń, dostępu do Git, Docker Engine, tar, sha256sum i flock. Konto z prawem wyłącznie do przekierowania portów nie wystarczy. Panel wymaga domyślnej nazwy kontenera, zgodnego certyfikatu TLS, właściwego magazynu danych i czystego repozytorium na gałęzi main. Źródłem jest https://github.com/kpalik/wp-fleet.git przez HTTPS. Automatycznie akceptowane są wyłącznie zmiany fast-forward po potwierdzeniu przez operatora. Brak weryfikacji podpisów wydań. Od 013 [klient Windows](klient.md) pyta o aktualizacje przy starcie.

Wykonawca wykorzystuje [skrypt dostarczony przez klienta](../deploy/update.sh). Buduje obraz z archiwum danego commita, w tym uruchamia testy Go, zanim zatrzyma dotychczasową usługę. Po zatrzymaniu zachowuje lokalną kopię zaszyfrowanego wolumenu danych w secrets/bootstrap/snapshots. Zapewnij miejsce na kopię i dwa obrazy. Monitoruj zajętość dysku. Starsze archiwa nie są automatycznie usuwane.

Klient sprawdza stan sesji przez mTLS na nowym kontenerze. Przy nieudanym starcie lub braku potwierdzenia skrypt podejmuje próbę przywrócenia poprzedniego kontenera. Zmienia katalog Git dopiero po potwierdzeniu. Poprzedni obraz pozostaje pod tagiem wp-fleet-local:previous. Nie przywraca automatycznie bazy po błędzie migracji. Przy awarii zasilania lub zerwaniu połączenia sprawdź stan VPS przed ponowieniem. Kopia na VPS nie zastępuje niezależnego backupu i kopii profilu operatora.
