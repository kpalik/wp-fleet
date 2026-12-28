# Zasady pracy
- Kod, instalowanie zależności, kompilację i testy uruchamiaj w Docker Sandboxes. W razie awarii izolacji zgłoś blokadę. Nie zastępuj jej uruchamianiem w Windows lub zwykłym WSL.
- Udostępniaj wyłącznie ten projekt. Bez danych klientów, SSH agenta, gniazda Dockera hosta i katalogów prywatnych. Używaj atrap.
- Przy zmianie zachowania zaktualizuj właściwy dokument w docs/, wymagania i docs/dziennik.md w tej samej zmianie. Rozróżnij projekt, implementację i wyniki testów.
- Do każdej zmiany bazy dodaj kolejną migrację, aktualizację diagramu i test. Zachowuj opublikowane migracje bez zmian.
- Bez sekretów w logach, raportach, argumentach procesów i repozytorium. Operacje na prawdziwych witrynach wymagają osobnego zakresu i autoryzacji.
