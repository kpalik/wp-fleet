@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0"
if not exist operator-backups mkdir operator-backups
docker compose -f compose.client.yaml run --build --rm --service-ports panel
if errorlevel 1 (
  echo Klient zatrzymany. Sprawdz komunikat powyzej.
  pause
  exit /b 1
)
