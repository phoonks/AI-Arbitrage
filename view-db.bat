@echo off
REM Database Viewer Launcher
REM Sets all required environment variables and runs the viewer

set DB_HOST=localhost
set DB_PORT=5432
set DB_USER=arbitrage
set DB_PASSWORD=arbitrage_password
set DB_NAME=arbitrage_db
set DB_SSLMODE=disable

echo Starting Database Viewer...
echo.
view-db.exe

