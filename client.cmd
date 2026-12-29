@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0" || exit /b 1
if not exist operator-backups mkdir operator-backups
if /I "%~1"=="lokalnie" goto bundled
set "FLEET_COMPOSE=docker compose -f compose.client.yaml -f compose.windows.yaml"
docker image inspect wp-fleet-client-local:bootstrap-017 >nul 2>nul
if not errorlevel 1 goto check
%FLEET_COMPOSE% build panel
if errorlevel 1 goto failed
:check
%FLEET_COMPOSE% run --rm --no-deps --pull never checker
if errorlevel 1 goto failed
%FLEET_COMPOSE% run --rm --no-deps --pull never --service-ports panel
if errorlevel 1 goto failed
exit /b 0

:bundled
docker compose -f compose.client.yaml run --build --rm --service-ports panel
if not errorlevel 1 exit /b 0
:failed
echo Klient zatrzymany. Sprawdz komunikat powyzej.
echo Aby uruchomic wersje z paczki, wpisz w terminalu: client.cmd lokalnie
pause
exit /b 1
