@echo off
rem Starts the test setup and shows where to open it.
cd /d "%~dp0"
docker compose up -d --build --wait || exit /b 1
echo.
echo The panel is at http://panel.localhost:8880
echo The first time, open the link below to create your account.
docker compose logs --no-log-prefix manager | findstr /c:"#setup-"
exit /b 0
