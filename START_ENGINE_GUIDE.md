# 🚀 How to Start the Arbitrage Engine

**Quick Start Guide** - Get your arbitrage system running in minutes!

---

## Prerequisites Check

Before starting, make sure you have:
- ✅ **Database** (PostgreSQL) - Can use Docker
- ✅ **API Keys** - Binance and/or Bybit trading API keys
- ✅ **Go** (optional) - Only needed if building from source
- ✅ **Windows** - You're on Windows (PowerShell/CMD)

---

## Step 1: Start the Database 📊

### Option A: Using Docker Compose (Recommended)

```powershell
# Navigate to your project directory
cd C:\Work\AI-Arbitrage

# Start only PostgreSQL (for now)
docker compose up -d postgres
```

**Verify database is running:**
```powershell
docker compose ps
```

You should see `arb-postgres` with status "Up (healthy)".

### Option B: Native PostgreSQL

If you have PostgreSQL installed locally:
```powershell
# Make sure PostgreSQL service is running
# Then initialize the database schema
psql -U postgres -f scripts/init-db.sql
```

---

## Step 2: Configure Environment Variables 🔐

The engine needs API keys. You have two options:

### Option A: Set Environment Variables (Recommended for Windows)

**PowerShell:**
```powershell
# Set database password
$env:DB_PASSWORD="your_database_password"

# Set Binance API keys
$env:BINANCE_API_KEY="your_binance_api_key"
$env:BINANCE_SECRET_KEY="your_binance_secret_key"

# Set Bybit API keys
$env:BYBIT_API_KEY="your_bybit_api_key"
$env:BYBIT_SECRET_KEY="your_bybit_secret_key"
```

**CMD:**
```cmd
set DB_PASSWORD=your_database_password
set BINANCE_API_KEY=your_binance_api_key
set BINANCE_SECRET_KEY=your_binance_secret_key
set BYBIT_API_KEY=your_bybit_api_key
set BYBIT_SECRET_KEY=your_bybit_secret_key
```

### Option B: Create .env File

1. Copy `env.example` to `.env`
2. Edit `.env` and fill in your API keys
3. Note: The engine reads from environment variables, not `.env` directly

**For PowerShell (to load .env):**
```powershell
# Load .env file into environment (requires manual script or use a tool like dotenv)
```

---

## Step 3: Check Configuration File ⚙️

Verify `config.yaml` is correct:

**Important settings:**
```yaml
database:
  host: "localhost"
  port: 5432
  user: "arbitrage"
  password: "password"  # Overridden by DB_PASSWORD env var
  database: "arbitrage_db"

exchanges:
  binance:
    enabled: true
    testnet: false  # Set to true for testing
  
  bybit:
    enabled: true
    testnet: false  # Set to true for testing

trading:
  symbols:
    - "BTC/USDT"
    - "ETH/USDT"
  min_net_profit_pct: 0.2  # 0.2% minimum profit
```

---

## Step 4: Start the Engine 🎯

### Option A: Use Pre-built Executable (Easiest)

```powershell
# Make sure you're in the project directory
cd C:\Work\AI-Arbitrage

# Start the engine
.\arb-engine.exe
```

### Option B: Build and Run from Source

```powershell
# Build the engine
go build -o arb-engine.exe ./cmd/arb-engine

# Run it
.\arb-engine.exe
```

### Option C: Verbose Mode (See More Details)

```powershell
# Build verbose version
go build -o arb-engine-verbose.exe ./cmd/arb-engine-verbose

# Run with detailed logging
.\arb-engine-verbose.exe
```

---

## Step 5: Verify It's Working ✅

### What You Should See

When the engine starts successfully, you'll see logs like:

```
Starting AI Arbitrage Engine
🔧 Initializing Storage Manager (Database)...
Storage Manager started successfully
Market Data Manager started successfully
Opportunity Detector started successfully
🔧 Initializing Execution Engine...
Execution Engine started successfully
🔧 Initializing Risk Controller...
Risk Controller started successfully
Arbitrage engine initialized successfully
Starting health server
```

### Check Health Endpoint

Open a new terminal and test:

```powershell
# Health check
curl http://localhost:8080/ping

# Expected response:
# {"status":"ok","timestamp":"2025-10-29T..."}
```

Or visit in browser: `http://localhost:8080/ping`

### Check for Opportunities

The engine will automatically:
1. ✅ Connect to exchanges
2. ✅ Subscribe to market data feeds
3. ✅ Detect arbitrage opportunities
4. ✅ Log them to console
5. ✅ **Save them to database** (if connected)

**Watch for logs like:**
```
Arbitrage Opportunity
  id: arb-BTC/USDT-binance_buy_bybit_sell-...
  symbol: BTC/USDT
  buy_price: 34521.50
  sell_price: 34598.20
  est_net_pct: 0.2217%
```

---

## Step 6: View Your Opportunities 📊

After the engine has been running for a bit:

```powershell
# In a new terminal window
.\view-opportunities.bat
```

Or build and run manually:
```powershell
go build -o view-opportunities.exe ./cmd/view-opportunities
.\view-opportunities.exe
```

---

## Common Startup Issues & Solutions 🔧

### Issue 1: Database Connection Failed

**Error:**
```
Failed to initialize storage manager (continuing without database)
```

**Solution:**
1. Check if PostgreSQL is running:
   ```powershell
   docker compose ps
   ```
2. Verify database credentials in `config.yaml`
3. Check `DB_PASSWORD` environment variable
4. Test connection:
   ```powershell
   # If using Docker
   docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db
   ```

**Note:** The engine will continue running without database, but opportunities won't be saved.

---

### Issue 2: API Key Errors

**Error:**
```
Failed to create Binance adapter
Failed to get balance
```

**Solutions:**
1. Verify API keys are set:
   ```powershell
   echo $env:BINANCE_API_KEY
   echo $env:BINANCE_SECRET_KEY
   ```
2. Check API key permissions:
   - Binance: Enable "Enable Spot & Margin Trading"
   - Bybit: Enable "Spot Trading"
   - **Important:** Disable withdrawals for security
3. If using testnet, set in `config.yaml`:
   ```yaml
   exchanges:
     binance:
       testnet: true
   ```

---

### Issue 3: No Opportunities Detected

**Possible Causes:**
1. **Market conditions** - Spreads may be too small
2. **Minimum profit threshold too high** - Try lowering:
   ```yaml
   trading:
     min_net_profit_pct: 0.15  # Lower from 0.2 to 0.15
   ```
3. **Exchanges not connected** - Check logs for connection errors
4. **Insufficient balance** - Need funds on both exchanges

**Check in logs:**
- Look for "Exchange not connected"
- Look for "Failed to get top of book"
- Look for "Risk validation failed"

---

### Issue 4: Port Already in Use

**Error:**
```
bind: address already in use :8080
```

**Solution:**
1. Change port in `config.yaml`:
   ```yaml
   server:
     port: 8081  # Change to different port
   ```
2. Or kill the process using port 8080:
   ```powershell
   # Find process
   netstat -ano | findstr :8080
   # Kill it (replace PID with actual process ID)
   taskkill /PID <PID> /F
   ```

---

## Startup Checklist ✅

Before starting, verify:

- [ ] Database is running (`docker compose ps` shows postgres as "Up")
- [ ] Environment variables are set (API keys)
- [ ] `config.yaml` exists and is configured
- [ ] API keys have trading permissions enabled
- [ ] You have balances on exchanges (if testing with real trading)
- [ ] Testnet mode enabled if using testnet (for safety)

---

## Running in Background 📝

### Windows Task (Background Process)

```powershell
# Start engine in background
Start-Process -FilePath ".\arb-engine.exe" -WindowStyle Hidden

# Or use nohup equivalent
Start-Process powershell -ArgumentList "-NoExit", "-Command", ".\arb-engine.exe"
```

### Create a Batch File for Easy Startup

Create `start-engine.bat`:

```batch
@echo off
echo Setting environment variables...
set DB_PASSWORD=your_password
set BINANCE_API_KEY=your_key
set BINANCE_SECRET_KEY=your_secret
set BYBIT_API_KEY=your_key
set BYBIT_SECRET_KEY=your_secret

echo Starting arbitrage engine...
.\arb-engine.exe

pause
```

---

## Full Startup Sequence Example 🎬

**Terminal 1 - Start Database:**
```powershell
cd C:\Work\AI-Arbitrage
docker compose up -d postgres
docker compose ps  # Verify it's running
```

**Terminal 2 - Set Environment & Start Engine:**
```powershell
cd C:\Work\AI-Arbitrage

# Set environment variables
$env:DB_PASSWORD="arbitrage_password"
$env:BINANCE_API_KEY="your_real_key"
$env:BINANCE_SECRET_KEY="your_real_secret"
$env:BYBIT_API_KEY="your_real_key"
$env:BYBIT_SECRET_KEY="your_real_secret"

# Start engine
.\arb-engine.exe
```

**Terminal 3 - Monitor (Optional):**
```powershell
# View opportunities after engine runs for a while
.\view-opportunities.bat
```

---

## Testing Without Real API Keys 🧪

If you want to test without real trading:

1. **Use Testnet:**
   ```yaml
   exchanges:
     binance:
       testnet: true  # Uses Binance Testnet
     bybit:
       testnet: true  # Uses Bybit Testnet
   ```

2. **Get Testnet Keys:**
   - Binance Testnet: https://testnet.binance.vision/
   - Bybit Testnet: https://testnet.bybit.com/

3. **The engine will still:**
   - Connect to testnet
   - Detect opportunities
   - Save to database
   - Show in viewer
   - But won't execute real trades

---

## Monitoring While Running 👀

### Check Engine Status

**Health endpoint:**
```powershell
curl http://localhost:8080/ping
```

**Metrics endpoint:**
```powershell
curl http://localhost:8080/metrics
```

### Watch Logs

The engine outputs logs in real-time. Watch for:
- ✅ "Arbitrage opportunity detected"
- ✅ "Opportunity passed risk validation"
- ✅ "Execution completed successfully"
- ⚠️ "Opportunity failed risk validation"
- ❌ Error messages

### View Database

```powershell
.\view-db.exe
# Or use view-opportunities.exe
.\view-opportunities.bat
```

---

## Stopping the Engine 🛑

**Graceful Shutdown:**
- Press `Ctrl+C` in the terminal
- The engine will:
  - Stop accepting new opportunities
  - Finish current executions
  - Close database connections
  - Shut down cleanly

**Force Stop:**
```powershell
# Find process
Get-Process | Where-Object {$_.ProcessName -like "*arb-engine*"}

# Kill it
Stop-Process -Name "arb-engine" -Force
```

---

## Next Steps After Starting 🎯

1. **Let it run for 30-60 minutes** to collect data
2. **Check opportunities:**
   ```powershell
   .\view-opportunities.bat
   # Select [3] to see statistics
   ```
3. **Analyze performance:**
   - Execution rate (should be ≥50%)
   - Average profit % (should be ≥0.25%)
   - Opportunities detected per hour
4. **Adjust settings** in `config.yaml` based on results

---

## Quick Reference Commands 📋

```powershell
# Start database
docker compose up -d postgres

# Check database status
docker compose ps

# Set environment variables
$env:DB_PASSWORD="password"
$env:BINANCE_API_KEY="key"
$env:BINANCE_SECRET_KEY="secret"

# Start engine
.\arb-engine.exe

# View opportunities (in separate terminal)
.\view-opportunities.bat

# Health check
curl http://localhost:8080/ping

# Stop database
docker compose down
```

---

## Need Help? 🆘

**Check these files:**
- `OPPORTUNITY_PERSISTENCE_GUIDE.md` - Opportunity tracking guide
- `PHASE5_COMPLETION.md` - Database setup details
- `README.md` - Project overview

**Common Questions:**
- **Q:** Why no opportunities?  
  **A:** Lower `min_net_profit_pct` in config or market may have low spreads

- **Q:** Database errors?  
  **A:** Engine continues without DB, but opportunities won't be saved

- **Q:** Too many/few trades?  
  **A:** Adjust risk settings in `config.yaml`

---

**That's it! Your arbitrage engine should now be running and detecting opportunities! 🚀**

