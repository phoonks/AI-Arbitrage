@echo off
echo ========================================
echo    AI Arbitrage Engine Startup Script
echo ========================================
echo.

REM Check if database is running
echo [1/4] Checking database connection...
docker compose ps postgres | findstr "Up" >nul
if %errorlevel% neq 0 (
    echo Warning: Database may not be running
    echo Starting PostgreSQL...
    docker compose up -d postgres
    timeout /t 5 /nobreak >nul
) else (
    echo OK: Database is running
)
echo.

REM Check if config.yaml exists
echo [2/4] Checking configuration...
if not exist "config.yaml" (
    echo ERROR: config.yaml not found!
    pause
    exit /b 1
) else (
    echo OK: Configuration file found
)
echo.

REM Prompt for environment variables if not set
echo [3/4] Checking environment variables...
if "%DB_PASSWORD%"=="" (
    echo Warning: DB_PASSWORD not set
    set /p DB_PASSWORD="Enter database password (or press Enter for default): "
    if "!DB_PASSWORD!"=="" set DB_PASSWORD=password
)

if "%BINANCE_API_KEY%"=="" (
    echo Warning: BINANCE_API_KEY not set
    set /p BINANCE_API_KEY="Enter Binance API Key (or press Enter to skip): "
)

if "%BINANCE_SECRET_KEY%"=="" (
    if not "%BINANCE_API_KEY%"=="" (
        set /p BINANCE_SECRET_KEY="Enter Binance Secret Key: "
    )
)

if "%BYBIT_API_KEY%"=="" (
    echo Warning: BYBIT_API_KEY not set
    set /p BYBIT_API_KEY="Enter Bybit API Key (or press Enter to skip): "
)

if "%BYBIT_SECRET_KEY%"=="" (
    if not "%BYBIT_API_KEY%"=="" (
        set /p BYBIT_SECRET_KEY="Enter Bybit Secret Key: "
    )
)
echo.

REM Check if executable exists
echo [4/4] Checking engine executable...
if not exist "arb-engine.exe" (
    echo ERROR: arb-engine.exe not found!
    echo Please build it first: go build -o arb-engine.exe ./cmd/arb-engine
    pause
    exit /b 1
) else (
    echo OK: Engine executable found
)
echo.

REM Start the engine
echo ========================================
echo Starting Arbitrage Engine...
echo ========================================
echo.
echo Press Ctrl+C to stop the engine
echo.
echo.

arb-engine.exe

pause

