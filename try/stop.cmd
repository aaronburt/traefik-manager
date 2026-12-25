@echo off
cd /d "%~dp0"
if /i "%~1"=="reset" (docker compose down -v --remove-orphans) else (docker compose down --remove-orphans)
