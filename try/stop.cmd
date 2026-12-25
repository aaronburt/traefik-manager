@echo off
rem Stops the test setup. "stop reset" also deletes its account and edits.
cd /d "%~dp0"
if /i "%~1"=="reset" (docker compose down -v) else (docker compose down)
