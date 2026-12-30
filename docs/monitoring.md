# Od dodania serwera do planu obsługi

## Praca operatora

1. Dodaj hosting, konto, sprawdzony klucz hosta i tożsamość logowania. Użyj podpowiedzi hostingu lub własnych ustawień. Wprowadź absolutne ścieżki bez globów, oddzielone znakiem |. Zamiast ~/domains/*/public_html można zatwierdzić /home/login/domains albo wskazać konkretne katalogi. Używaj tylko własnych, zatwierdzonych katalogów. Skan nie podąża za linkami symbolicznymi. Dla wdrożeń releases wskazuj rzeczywisty katalog.
2. Bez zgody na WP-CLI skan odczytuje nazwy plików. Po zaznaczeniu zgody uruchamia WP-CLI również w kolejnych znalezionych instalacjach tych katalogów. Konfiguracja PHP i mu-plugins mogą wtedy wykonywać kod. Potwierdź wyłącznie zaufany zakres. Ponowne przesłanie identycznego konta i kluczy pozwala zmienić zakres. Nowy zestaw katalogów zastępuje wcześniejszy.
3. Po odblokowaniu serwer co 10 sekund wybiera kolejne konto do przeglądu, wyznaczając następny termin za godzinę. Jeden wykonawca, do czterech minut na konto. Opóźnienia są możliwe przy wielu hostach. Odśwież panel, by sprawdzić wynik. Stan ok oznacza ukończony skan, partial niepełne wyniki, error błąd połączenia. Nie oznaczamy witryn jako zaginionych po błędzie częściowym.
4. Przycisk Szczegóły pokazuje adresy home i siteurl, nazwę strony, kontakt administracyjny, listę loginów i adresów administratorów oraz wersje komponentów. Źródłem są opcje WordPress i [wp user list](https://developer.wordpress.org/cli/commands/user/list/). Nie zbieramy haseł ani ich skrótów. Przy błędzie zachowujemy ostatnie dostępne dane, więc trzeba uwzględnić czas odczytu i stan serwera.
5. Zaznacz witrynę i wybierz **Edytuj plan**. Wstępnie obie opcje są wyłączone. Zmiany wersjonujemy. Zmiana zakresu anuluje przestarzałe automatyczne zadania oczekujące. Przed zapisaniem przeczytaj [zasady wykonania](automatyzacja.md).

## Profile i wersje PHP

[Katalog](../internal/catalog/defaults.json) zawiera edytowalne wzorce konfiguracji dla zdalnych hostingów WordPress. Port i polecenie to podpowiedzi, nie gwarancja działania. Podawaj wp, php83 i ścieżkę do PHAR lub dwa pełne adresy plików bez spacji. PHP i WP-CLI muszą działać dla całego konta w tym pilotażu.

| Profil | Zakres oprócz bazy |
|---|---|
| auto | Pełna kopia klasyczna albo uploady Bedrock |
| full | Cały katalog klasycznej instalacji |
| content | wp-content |
| uploads | wp-content/uploads |
| media-themes | wp-content/uploads i wp-content/themes |
| bedrock | web/app/uploads, bez .env i kodu z repozytorium |

Nowe profile można dopisać do katalogu i przebudować obraz. Mechanizm rozpoznaje typową strukturę [Bedrock](https://roots.io/bedrock/docs/folder-structure/) po composer.json, config/application.php i rdzeniu web/wp. Zmiany kodu pozostają w GitHub Actions. Odtworzenie wymaga też właściwego wydania aplikacji i oddzielnych sekretów. Rzeczywista ścieżka współdzielonych uploadów wymaga potwierdzenia. Nietypowa struktura pozostaje unknown, bez aktualizacji.

PHP CLI pochodzi z wykonywanego procesu WP-CLI. Opcjonalny [plik MU-plugin](../deploy/wp-fleet-php.php) umieszczony po przeglądzie w katalogu mu-plugins rejestruje w lokalnej opcji wersję PHP i czas żądania WWW, najwyżej raz na godzinę przy niezmienionej wersji. Nie ma publicznego endpointu. Dla Bedrock wdrażać go przez repozytorium. Bez wtyczki lub ruchu WWW pomiar może być pusty albo stary. Nie kopiowano jej na strony klientów.

## Poprawki bezpieczeństwa

W szczegółach witryny tabela pokazuje najpierw aktualizacje krytyczne, potem pozostałe dostępne wydania i resztę komponentów. Na liście witryn obowiązują te same oznaczenia.

- Czerwony oznacza, że lokalny indeks Wordfence przypisuje dokładnie proponowanej wersji poprawkę z [CVSS 9,0–10,0](https://www.first.org/cvss/v3.1/specification-document). To wskazówka o wydaniu. Nie potwierdza podatności danej instalacji.
- Żółty oznacza inne aktualizacje, w tym wydania bez znanej oceny. Kropka przy **Witrynach** przyjmuje najpilniejszy kolor spośród wszystkich witryn.
- Zielony oznacza brak zgłoszonych aktualizacji dla aktywnej witryny na zweryfikowanym serwerze. Wymaga skanu z ostatnich dwóch godzin oraz odczytów rdzenia, wtyczek i motywów z ostatniej doby.
- Szary oznacza brak potwierdzenia aktualności. Przy starszych lub niepełnych danych z dostępnymi wydaniami pojawia się gwiazdka.

Po próbie zmiany komponentów VPS przed zakończeniem zadania ponownie sprawdza aktualizacje przez WP-CLI. W razie błędu zachowuje wcześniejsze dane i oznacza nieudane odświeżenie. Widoczny panel pobiera stan z VPS co 30 sekund, w kolejce także co 4 sekundy. Indeks Wordfence odświeża się na żądanie lub według [harmonogramu](automatyzacja.md#harmonogram-wordfence).

Wspólny dla VPS [Wordfence Intelligence v3](https://www.wordfence.com/help/wordfence-intelligence/v3-accessing-and-consuming-the-vulnerability-data-feed/) dostarcza po ręcznym pobraniu komunikaty o poprawkach. Wymaga tokenu z konta Wordfence i spełnienia warunków licencji. Nie wysyłać nazw klientów ani adresów ich stron. Uwzględnić limit dostawcy, obsługę HTTP 429, datę pobrania i ponowienia. [Patchstack](https://docs.patchstack.com/api-solutions/threat-intelligence-api/overview/) może dodatkowo dostarczać status aktywnego wykorzystania i priorytet. Włączenie integracji pozostaje osobnym etapem. Nie pobrano prywatnego tokenu ani danych o klientach.

CVE to identyfikator. [CVSS](https://www.first.org/cvss/v3.1/specification-document) opisuje dotkliwość techniczną. Nie każda poprawka ma nadany CVE lub wynik. Nie klasyfikować wydania jako bezpiecznego tylko dlatego, że brak danych.

| Sygnał po potwierdzeniu zakresu poprawki | Plan decyzji |
|---|---|
| Potwierdzone aktywne wykorzystanie lub CVSS ≥ 9,0 dla poprawki bezpieczeństwa | Pilnie po otrzymaniu informacji |
| Pozostałe potwierdzone poprawki bezpieczeństwa, w tym bez oceny | Najbliższa kontrola godzinna |
| Zwykła aktualizacja | Nocne okno w ustalonej strefie |
| Nieznana wersja naprawiona, pakiet, zgodność lub przeterminowane dane | Przegląd operatora |
| Bedrock | Powiadomić właściciela wdrożenia, bez zmian przez WP-CLI |

Przed działaniem sprawdzić bieżącą wersję i stan HTTP, wykonać oraz zweryfikować pełną kopię. Nawet przy wyłączonej kopii cyklicznej aktualizacja jej wymaga. Kontrolować po każdym etapie działanie witryny przez HTTPS i oczekiwany znacznik treści. Po błędzie przerwać kolejne kroki. Aktualizować wyłącznie zatwierdzone pakiety. Kolejność to rdzeń, wtyczki, motywy i tłumaczenia dla tych grup. Kopia regularna co 24 lub 48 h. Zapisany interwał przeglądu aktualizacji to 4 h, oddzielnie od godzinnego monitoringu i ścieżki bezpieczeństwa.

**Obecny zakres.** Powyższa tabela to polityka docelowa. Wersja 009 stosuje [dopasowanie konkretnych wydań](automatyzacja.md). Nie obsługuje jeszcze powiadomień ani priorytetów według CVSS.

## Skan na żądanie i diagnostyka (018)

Wybierz **Serwery → Szczegóły → Skanuj teraz**. Przycisk działa także przy pending. Ręczne zlecenie ma pierwszeństwo przed terminami automatycznymi. Pracownik sprawdza zlecenia co 10 sekund i czeka na zakończenie trwających operacji. Panel odświeża wynik oczekującego skanu co 4 sekundy w widoku serwerów i szczegółach.

W polu **Dodatkowy katalog WordPressa** wklej wynik polecenia `pwd -P` z katalogu witryny. Dla Bedrock wskaż katalog projektu zawierający composer.json. Kliknij **Dodaj katalog i skanuj**. Zapisany katalog pozostaje w kolejnych skanach. Limit to 12 różnych katalogów na konto. Pracownik przeszukuje wszystkie i pomija powtórzenia tej samej instalacji. Odczyt metadanych korzysta z uprawnień WP-CLI nadanych dla konta. Dodawaj wyłącznie zaufane lokalizacje. Plan kopii i aktualizacji wybierasz oddzielnie.

Wynik partial oznacza, że test SSH się udał, lecz skan nie był pełny. Otwórz **Historię** albo [szczegóły serwera](../preview/server.png). Sprawdź wskazany katalog, fizyczną ścieżkę, dostępność polecenia find, PHP i WP-CLI lub odczyt konkretnej opcji WordPressa. Pokazujemy do 12 problemów oraz informację o przekroczeniu limitu. Surowe komunikaty procesów mogą zawierać dane klientów, więc zapisujemy tylko ścieżki i ustalone kody diagnostyczne. Dla zdarzeń sprzed 018 wykonaj nowy skan. Częściowy skan nie oznacza pominiętych witryn jako zaginionych.

## Edycja konta (019)

Edycja pozwala zmienić przypisanie do klienta, polecenie PHP i WP-CLI, zgodę na odczyt danych oraz pełną listę od 1 do 12 katalogów. Usunięcie katalogu ze skanu nie usuwa żadnych plików. Jeżeli w zakresie został jego katalog nadrzędny, skan nadal może odwiedzać ten podkatalog. Adres, port, login i klucze SSH są stałe. Inne konto należy dodać oddzielnie. Ponowne dodanie istniejącego konta zwraca konflikt.

Nie można zapisać ustawień w trakcie skanowania tego konta, podczas jego zadania running lub unknown, przy stanie blocked ani na podstawie starszej wersji konfiguracji. Sprawdź stan, wróć do szczegółów i porównaj szkic. Po zapisie zadania czekają na nowy odczyt metadanych danej witryny. Po pełnym skanie wcześniej aktywne witryny poza zakresem mają stan missing. Kopie, historia i plany pozostają w bazie. Po ponownym wykryciu tej samej ścieżki zapisany plan może wznowić pracę.

## Co działa przy wyniku partial

W 019 liczy się ostatni odczyt każdej witryny. Jeśli WP-CLI poprawnie odczytał stronę A, a przy B zabrakło dostępu, A nadal może mieć sprawdzane wersje, kopie i aktualizacje. Dotyczy to ręcznych zleceń i harmonogramu. Przy błędzie find z kodem 1 wykorzystujemy kompletne rekordy zwrócone przed błędem. Odrzucamy ucięte dane i błędy transportu.

Odczyt musi pochodzić z ostatniego zakończonego skanu tego konta i mieć najwyżej dwie godziny. Po przejściu z 018 wykonaj **Skanuj teraz** dla serwerów z partial, ponieważ starszy raport nie rozróżnia pominiętych witryn. W szczegółach witryny sprawdzisz powód blokady i przejdziesz do serwera. Stan unknown po przerwanej operacji wciąż wymaga weryfikacji całego konta.
