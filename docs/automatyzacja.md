# Automatyzacja 009

Pracuj na odizolowanej kopii witryny. Po migracji stare plany są wyłączone. Zapis aktywnego planu może natychmiast zlecić pracę.

1. Sparuj panel według [instrukcji instalacji](instalacja.md). Odblokuj bazę na czas nadzoru. Zamknięcie sesji serwera lub restart wymaga ponownego odblokowania. Bez niego harmonogram stoi.
2. Dodaj hosting, potwierdź jego klucz SSH i włącz metadane. Kolejka wymaga kompletnego odczytu z ostatnich dwóch godzin. Sprawdź katalog, właściciela, listę wtyczek i pochodzenie pakietów przed zgodą.
3. Na zaufanym urządzeniu wygeneruj oddzielną parę poleceniem `age-keygen -o fleet-restore.key`. Zabezpiecz plik poza VPS i zachowaj drugą kopię. Do panelu wklej tylko publiczny ciąg age1… Wykonaj próbę odszyfrowania przed poleganiem na kopiach. Serwer sprawdza zapis szyfrogramu, nie posiada prywatnego klucza odtwarzania.
4. W zakładce **Wordfence** wklej klucz [Wordfence Intelligence v3](https://www.wordfence.com/help/wordfence-intelligence/v3-accessing-and-consuming-the-vulnerability-data-feed/) i wybierz **Zapisz klucz**. Sprawdź wynik po odświeżeniu. Klucz jest w SQLCipher. Serwer pobiera wspólny zbiór przez HTTPS co godzinę, bez adresów witryn. Błąd pobrania unieważnia indeks, kolejna próba po godzinie. Dostęp i opóźnienie zależą od licencji.
5. W **Witryny → Edytuj plan** wybierz [profil](monitoring.md) i okres 24 lub 48 godzin. Bedrock dopuszcza tylko kopie. Klasyczny WP może mieć osobno aktywne aktualizacje. Wskaż końcowy URL HTTPS, stały fragment treści i wybrane komponenty, np. `plugin:akismet`, `theme:twentytwentyfive`, `core`. Opcja `translations` uruchamia aktualizacje tłumaczeń rdzenia, wszystkich wtyczek i motywów po zmianach kodu.
6. Sprawdź **Kolejkę**. W razie statusu unknown wstrzymaj plan, zweryfikuj stan hosta i porównaj wersje z kopią. Wymagane jest ręczne rozstrzygnięcie poza panelem. Nie ma automatycznego rollbacku.

## Warunki i ograniczenia

- Jeden wykonawca dzieli czas z monitoringiem. Terminy godzinne i przegląd co 4 godziny mogą się opóźniać przy długich kopiach. Zadania tej samej kategorii dla witryny nie dublują się. Oddzielny backup cykliczny oraz kopia przed zmianą mogą powstać w jednym cyklu.
- Tryb bezpieczeństwa wymaga dokładnego dopasowania komponentu i proponowanej wersji do patched_versions w świeżym indeksie. Nowsze wydanie zbiorcze może zostać pominięte. Nie rozstrzygamy, czy zainstalowana wersja jest objęta konkretnym CVE. CVSS nie steruje jeszcze kolejnością. Brak zmian nie gwarantuje bezpieczeństwa.
- Opcjonalny tryb nocny w godzinach 00–05 UTC dopuszcza też zwykłe aktualizacje zatwierdzonych komponentów **nawet przy niedostępnym Wordfence**. Dla rdzenia dopuszczona jest tylko ta sama gałąź major.minor. Wtyczki i motywy mogą zmienić główną wersję. Nie ma testu zgodności biznesowej.
- Przed zmianami wymagane są sprawny test strony i pełna kopia. Po każdym pakiecie wykonawca potwierdza wersję i odpowiedź strony. Kontrola fragmentu HTML nie sprawdza logowania ani koszyka. Przy niepewnym wyniku blokuje dalsze prace na koncie.
- Archiwum tar.gz.age powstaje strumieniowo na wolumenie. Zaplanuj retencję i kontroluj wolne miejsce. Zrzut SQL i odczyt plików są sekwencyjne. Przy aktywnych zapisach nie zapewniają migawki jednego punktu w czasie.

[Zakres testów](test-restore.md) · [API](backend.md) · [Migracje](baza.md)
