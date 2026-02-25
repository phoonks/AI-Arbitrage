# PowerShell Environment Setup Script
Write-Host "Setting up environment variables..." -ForegroundColor Cyan

# Database password
$env:DB_PASSWORD = "arbitrage_password"

# Exchange API keys (uncomment and set these to your actual keys)
# $env:BINANCE_API_KEY = "your_binance_key"
# $env:BINANCE_SECRET_KEY = "your_binance_secret"
# $env:BYBIT_API_KEY = "your_bybit_key"
# $env:BYBIT_SECRET_KEY = "your_bybit_secret"

Write-Host "Environment variables set!" -ForegroundColor Green
Write-Host ""
Write-Host "DB_PASSWORD: $env:DB_PASSWORD" -ForegroundColor Yellow
Write-Host ""
Write-Host "You can now run:" -ForegroundColor Cyan
Write-Host "  .\view-tables.bat"
Write-Host "  .\sync-coingecko.bat"
Write-Host "  .\arb-engine.exe"
Write-Host ""
