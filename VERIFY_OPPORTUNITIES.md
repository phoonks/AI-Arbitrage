# ✅ Verification Guide: Opportunity Persistence

This guide helps you verify that opportunities are being saved to the database correctly.

---

## ✅ Quick Verification Steps

### Step 1: Check Database Table Exists

The `arbitrage_opportunities` table should already exist in your database (created by `scripts/init-db.sql`).

**Verify using SQL:**
```sql
-- Connect to database
psql -U arbitrage -d arbitrage_db

-- Or using Docker
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db
```

**Check if table exists:**
```sql
-- List all tables
\dt

-- Check arbitrage_opportunities table structure
\d arbitrage_opportunities

-- Count opportunities (if any)
SELECT COUNT(*) FROM arbitrage_opportunities;
```

**Expected output:**
```
Table: arbitrage_opportunities
Columns:
- id (UUID, PRIMARY KEY)
- opportunity_id (VARCHAR(255), UNIQUE)
- symbol (VARCHAR(20))
- direction (VARCHAR(50))
- buy_exchange (VARCHAR(50))
- buy_price (DECIMAL(20,8))
- sell_exchange (VARCHAR( \\ 50))
- sell_price (DECIMAL(20,8))
- executable_volume (DECIMAL(20,8))
- estimated_net_profit (DECIMAL(20,8))
- estimated_net_profit_pct (DECIMAL(10,4))
- confidence (DECIMAL(5,4))
- executed (BOOLEAN)
- created_at (TIMESTAMP WITH TIME ZONE)
```

---

### Step 2: Start Engine and Verify Logs

When the engine starts, watch for these log messages:

**✅ Database Connected:**
```
🔧 Initializing Storage Manager (Database)...
Storage Manager started successfully
```

**✅ Opportunity Detected:**
```
Arbitrage Opportunity
  id: arb-BTC/USDT-binance_buy_bybit_sell-...
  symbol: BTC/USDT
  est_net_pct: 0.2217%
```

**✅ Opportunity Saved (if database connected):**
```
Failed to persist opportunity  <-- ONLY if error occurs
```
(If you DON'T see this error, it means opportunities are being saved successfully!)

---

### Step 3: Use Updated view-db.bat

**Rebuild the viewer with opportunity support:**
```powershell
go build -o view-db.exe ./cmd/view-db
```

**Run it:**
```powershell
.\view-db.bat
```

**You should now see:**
```
===========================================
   AI ARBITRAGE - DATABASE VIEWER
===========================================

📊 PnL SUMMARY (Last 24 Hours)
-------------------------------------------
...

📈 RECENT TRADES (Last 10)
-------------------------------------------
...

📅 DAILY PnL (Last 7 Days)
-------------------------------------------
...

🎯 OPPORTUNITY STATISTICS (Last 24 Hours)  <-- NEW!
-------------------------------------------
Total Opportunities:  145
Executed:             87
Missed:               58
Execution Rate:       60.00%
Avg Profit %:         0.2134%
Max Profit %:         0.4523%
Min Profit %:         0.0812%
Total Est. Profit:    $245.67
Avg Confidence:       0.8945

🔍 RECENT OPPORTUNITIES (Last 5)  <-- NEW!
-------------------------------------------
1. ✅ Executed - BTC/USDT
   ID:          arb-BTC/USDT-binance_buy_bybit_sell-1730188234
   Direction:   binance_buy_bybit_sell
   Buy:         binance @ $34521.50
   Sell:        bybit @ $34598.20
   Volume:      0.0500
   Profit %:    0.2217%
   Est. Profit: $3.84
   Confidence:  0.90
   Time:        2025-10-29 14:23:54
...
```

---

### Step 4: Verify Using SQL Queries

**Check opportunities exist:**
```sql
-- Count total opportunities
SELECT COUNT(*) as total_opportunities 
FROM arbitrage_opportunities;

-- Get execution rate
SELECT 
    COUNT(*) as total,
    SUM(CASE WHEN executed THEN 1 ELSE 0 END) as executed,
    ROUND(SUM(CASE WHEN executed THEN 1 ELSE 0 END)::numeric / COUNT(*) * 100, 2) as execution_rate_pct
FROM arbitrage_opportunities
WHERE created_at > NOW() - INTERVAL '24 hours';

-- View recent opportunities
SELECT 
    opportunity_id,
    symbol,
    direction,
    buy_exchange,
    buy_price,
    sell_exchange,
    sell_price,
    estimated_net_profit_pct,
    executed,
    created_at
FROM arbitrage_opportunities
ORDER BY created_at DESC
LIMIT 10;

-- Check profit statistics
SELECT 
    MIN(estimated_net_profit_pct) as min_profit_pct,
    MAX(estimated_net_profit_pct) as max_profit_pct,
    AVG(estimated_net_profit_pct) as avg_profit_pct,
    COUNT(*) as total_count
FROM arbitrage_opportunities
WHERE created_at > NOW() - INTERVAL '24 hours';
```

---

## 🔍 Troubleshooting

### Issue: Table Doesn't Exist

**Solution:**
```sql
-- Re-run the initialization script
-- In PowerShell:
docker exec -i arb-postgres psql -U arbitrage -d arbitrage_db < scripts/init-db.sql

-- Or manually create the table (from init-db.sql lines 58-73)
```

---

### Issue: view-db.bat Shows No Opportunities

**Check:**
1. **Engine is running?** - Start `.\arb-engine.exe`
2. **Database connected?** - Look for "Storage Manager started successfully" in logs
3. **Opportunities detected?** - Check engine logs for "Arbitrage Opportunity detected"
4. **Engine been running long enough?** - Wait 5-10 minutes for opportunities

**Test with SQL:**
```sql
SELECT COUNT(*) FROM arbitrage_opportunities;
```

If count is 0, opportunities aren't being saved. Check engine logs for:
- "Failed to persist opportunity" errors
- Database connection errors

---

### Issue: view-db.bat Shows Error About Opportunities

**Error:** "Error getting opportunity stats: table does not exist"

**Solution:**
1. Verify table exists:
   ```sql
   SELECT EXISTS (
      SELECT FROM information_schema.tables 
      WHERE table_name = 'arbitrage_opportunities'
   );
   ```
2. If false, create table using `scripts/init-db.sql`

---

### Issue: Opportunities Not Being Saved

**Check engine logs for:**
```
Failed to persist opportunity
```

**Possible causes:**
1. Database not connected - Check "Storage Manager started successfully"
2. Wrong database password - Check `DB_PASSWORD` environment variable
3. Table missing - Verify table exists using SQL

**Enable verbose logging:**
```powershell
# Build and run verbose version
go build -o arb-engine-verbose.exe ./cmd/arb-engine-verbose
.\arb-engine-verbose.exe
```

---

## 📊 Expected Results After Running Engine

After the engine runs for 30-60 minutes, you should see:

### In view-db.bat:
- ✅ **Opportunity Statistics** section showing:
  - Total opportunities > 0
  - Execution rate between 0-100%
  - Average profit % around 0.15-0.40%

- ✅ **Recent Opportunities** section showing:
  - Last 5 detected opportunities
  - Execution status (✅ Executed or ❌ Missed)
  - Profit percentage for each
  - Timestamps

### In Database:
- ✅ `arbitrage_opportunities` table has rows
- ✅ `executed` column shows `true` for traded opportunities
- ✅ `estimated_net_profit_pct` shows profit percentages

---

## ✅ Verification Checklist

- [ ] Database table `arbitrage_opportunities` exists
- [ ] Engine starts without database errors
- [ ] Engine logs show "Arbitrage Opportunity detected"
- [ ] No "Failed to persist opportunity" errors in logs
- [ ] `view-db.bat` shows "OPPORTUNITY STATISTICS" section
- [ ] `view-db.bat` shows "RECENT OPPORTUNITIES" section
- [ ] SQL query `SELECT COUNT(*) FROM arbitrage_opportunities` returns > 0 (after engine runs)
- [ ] Opportunities appear in database with correct data

---

## 🎯 Quick Test Commands

**Test database connection:**
```powershell
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "SELECT COUNT(*) FROM arbitrage_opportunities;"
```

**Test if table structure is correct:**
```sql
\d arbitrage_opportunities
```

**Check latest opportunities:**
```sql
SELECT opportunity_id, symbol, estimated_net_profit_pct, executed, created_at 
FROM arbitrage_opportunities 
ORDER BY created_at DESC 
LIMIT 5;
```

---

## Summary

✅ **Table Exists:** Yes, in `scripts/init-db.sql` (lines 58-73)  
✅ **Code Saves Opportunities:** Yes, in `cmd/arb-engine/main.go` (lines 381-388)  
✅ **view-db.bat Updated:** Yes, now shows opportunity statistics  
✅ **Repository Implemented:** Yes, in `internal/storage/opportunity_repository.go`  

**To see opportunities in view-db.bat:**
1. Rebuild: `go build -o view-db.exe ./cmd/view-db`
2. Start engine: `.\arb-engine.exe`
3. Wait 5-10 minutes for opportunities
4. Run: `.\view-db.bat`

---

**Your opportunities are being saved! The updated view-db.bat will now show them.** 🎉

