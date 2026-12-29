# Automatyzacja 015

Pracuj na odizolowanej kopii witryny. Migracja 009 wyłączyła starsze plany. Migracja 010 zachowuje ustawienia wersji 009. Zapis aktywnego planu może natychmiast zlecić pracę.

1. Sparuj panel według [instrukcji instalacji](instalacja.md). Odblokuj bazę na czas nadzoru. Zamknięcie sesji serwera lub restart wymaga ponownego odblokowania. Bez niego harmonogram stoi.
2. Dodaj hosting, potwierdź jego klucz SSH i włącz metadane. Kolejka wymaga kompletnego odczytu z ostatnich dwóch godzin. Sprawdź katalog, właściciela, listę wtyczek i pochodzenie pakietów przed zgodą.
3. W **Witryny → Edytuj plan** wybierz **Wygeneruj domyślny klucz age** i zabezpiecz [kopię profilu](klient.md#domyślny-klucz-age). Możesz również podać publiczny klucz zewnętrzny. W tym przypadku samodzielnie zabezpiecz odpowiadający mu klucz prywatny.
4. Opcjonalnie w zakładce **Wordfence** wklej klucz [Wordfence Intelligence v3](https://www.wordfence.com/help/wordfence-intelligence/v3-accessing-and-consuming-the-vulnerability-data-feed/) i wybierz **Zapisz klucz**. Serwer od 014 zapisze token w SQLCipher. Tylko **Pobierz dane Wordfence teraz** i potwierdzenie uruchamiają zapytanie. Po przekroczeniu limitu poczekaj na jego odnowienie. Brak automatycznych ponowień. Licznik obejmuje cały indeks par komponent–wersja z poprawkami. Od 015 ostatni poprawny indeks jest przechowywany w SQLCipher bez terminu ważności. Po odblokowaniu jest wczytywany bez kontaktu z API. Błąd pobrania, w tym 429, pozostawia poprzednie dane. Usunięcie klucza z indeksem wymaga potwierdzenia. Po przejściu z 014 pobierz indeks raz po odnowieniu limitu. Poprzedni serwer zapisywał jedynie wynik i licznik. Bez indeksu automatyczne poprawki wymagające Wordfence są zablokowane. Po dobie panel ostrzega o wieku danych. Nowe poprawki trafią do indeksu dopiero przy udanym ręcznym pobraniu. Nocny tryb zwykłych wydań, aktualizacje ręczne i kopie pozostają niezależne.
5. W **Witryny → Edytuj plan** wybierz [profil](monitoring.md) i okres 24 lub 48 godzin. Bedrock umożliwia sprawdzanie i kopie. Klasyczny WP może mieć osobno aktywne aktualizacje. Wskaż końcowy URL HTTPS, stały fragment treści i wybrane komponenty, np. `plugin:akismet`, `theme:twentytwentyfive`, `core`. Opcja `translations` uruchamia aktualizacje tłumaczeń rdzenia, wszystkich wtyczek i motywów po zmianach kodu.
6. Sprawdź **Kolejkę**. W razie statusu unknown wstrzymaj plan, zweryfikuj stan hosta i porównaj wersje z kopią. Wymagane jest ręczne rozstrzygnięcie poza panelem. Nie ma automatycznego rollbacku.

## Pierwsza próba bez harmonogramu

Sam skan wystarczy do wpisu w **Historii**. **Kolejka** pokazuje ostatnie 100 zadań, więc może być pusta. Historia zawiera także starsze zdarzenia zapisane w bazie. Użyj **Następna** i **Poprzednia**, aby przeglądać po 30 zdarzeń z wybranymi filtrami.

1. Wykonaj kroki 1–3 powyżej. W **Witryny → Szczegóły → Kopia teraz** ustaw profil i klucz publiczny age. Profil auto obejmuje pełną instalację klasyczną lub bazę i uploady Bedrock. Eksport obejmuje wszystkie tabele bazy.
2. Kliknij **Potwierdź kopię**, potwierdź i zanotuj numer zadania. Użyj **Odśwież** w kolejce. Wynik `verified` potwierdza weryfikację zapisanego szyfrogramu. Osobno wykonaj próbę odtworzenia.
3. W szczegółach testowej witryny klasycznej kliknij **Aktualizuj teraz**, uzupełnij pola testu, wybierz elementy i kliknij **Potwierdź aktualizację**. To rzeczywista aktualizacja, także zwykłych wydań, niezależna od Wordfence i pory dnia. Wynik `no_approved_changes` oznacza brak zmian do zastosowania. W takim przypadku kopia nie powstaje. Przed zmianami wymagane są poprawny test strony i pełna kopia. Po zmianach sprawdzane są wersje i strona.
4. Przyciski korzystają z bieżących pól bez zmiany planu. W celu włączenia automatyki zaznacz odpowiednie opcje i wybierz **Zapisz plan**. Zmiana polityki może anulować oczekujące zadanie. Zlecenie ręczne ma priorytet i wygasa po 15 minutach oczekiwania. Na hoście w stanie unknown obowiązuje blokada.

## Jak wypełnić test strony

- W oknie prywatnym otwórz stronę. Skopiuj końcowy adres HTTPS z paska przeglądarki. WP Fleet oczekuje odpowiedzi HTTP 200 bez przekierowania i logowania.
- W źródle strony (Ctrl+U) wyszukaj np. stałą nazwę sklepu ze stopki. Skopiuj dokładny fragment, bez cudzysłowów. WP Fleet sprawdza pierwsze 4 MiB odpowiedzi bez wykonywania JavaScript. Sam tekst nie potwierdza działania koszyka czy formularzy.
- Zaznacz elementy, które wolno zmieniać. Bez zaznaczenia nie są aktualizowane. Tłumaczenia to osobna zgoda obejmująca cały zestaw po aktualizacji kodu.

## Warunki i ograniczenia

- Jeden wykonawca dzieli czas z monitoringiem. Terminy godzinne i przegląd co 4 godziny mogą się opóźniać przy długich kopiach. Zadania tej samej kategorii dla witryny nie dublują się. Oddzielny backup cykliczny oraz kopia przed zmianą mogą powstać w jednym cyklu.
- Tryb bezpieczeństwa wymaga dokładnego dopasowania komponentu i proponowanej wersji do patched_versions w zapisanym indeksie. Nowsze wydanie zbiorcze może zostać pominięte. Nie rozstrzygamy, czy zainstalowana wersja jest objęta konkretnym CVE. CVSS nie steruje jeszcze kolejnością. Brak zmian nie gwarantuje bezpieczeństwa.
- Opcjonalny tryb nocny w godzinach 00–05 UTC dopuszcza też zwykłe aktualizacje zatwierdzonych komponentów **nawet przy niedostępnym Wordfence**. Dla rdzenia dopuszczona jest tylko ta sama gałąź major.minor. Wtyczki i motywy mogą zmienić główną wersję. Nie ma testu zgodności biznesowej.
- Przed zmianami wymagane są sprawny test strony i pełna kopia. Po każdym pakiecie wykonawca potwierdza wersję i odpowiedź strony. Kontrola fragmentu HTML nie sprawdza logowania ani koszyka. Przy niepewnym wyniku blokuje dalsze prace na koncie.
- Archiwum tar.gz.age powstaje strumieniowo na wolumenie. Zaplanuj retencję i kontroluj wolne miejsce. Zrzut SQL i odczyt plików są sekwencyjne. Przy aktywnych zapisach nie zapewniają migawki jednego punktu w czasie.

[Zakres testów](test-restore.md) · [API](backend.md) · [Migracje](baza.md)
