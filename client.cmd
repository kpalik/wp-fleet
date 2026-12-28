@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0"
docker compose -f compose.client.yaml run --build --rm --service-ports panel
if errorlevel 1 (
  echo Sprawdz Docker Desktop, tryb Linux i komunikat powyzej.
  pause
  exit /b 1
)
