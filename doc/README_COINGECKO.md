# 🚀 CoinGecko Top 50 Integration - Simplified

## What This Does

Fetches the **top 50 cryptocurrencies by market cap** from CoinGecko and creates trading pairs (e.g., BTC/USDT, ETH/USDT) in your database.

---

## Quick Start

### 1️⃣ Update Database Schema

```bash
# Using Docker
docker exec -i arb-postgres psql -U arbitrage -d arbitrage_db < scripts/init-db.sql

# Or native PostgreSQL
psql -U arbitrage -d arbitrage_db -f scripts/init-db.sql
```

### 2️⃣ Run Sync

```bash
# Windows
.\sync-coingecko.bat

# Linux/Mac
go build -o sync-coingecko ./cmd/sync-coingecko
./sync-coingecko
```

### 3️⃣ Verify

```sql
-- Check how many pairs were added
SELECT COUNT(*) FROM asset_pairs;

-- View all pairs
SELECT symbol, base_asset, quote_asset, enabled FROM asset_pairs ORDER BY symbol;
```

**Expected:** 50 trading pairs

---

## What You Get

✅ **50 Trading Pairs** - BTC/USDT, ETH/USDT, SOL/USDT, etc.  
✅ **Simple Database** - Just symbol, base/quote asset, enabled flag  
✅ **Dynamic Control** - Enable/disable pairs via SQL  
✅ **No History Tracking** - Just current top 50, no logs  

---

## Database Structure

### asset_pairs Table

```sql
CREATE TABLE asset_pairs (
    id UUID PRIMARY KEY,
    symbol VARCHAR(20) UNIQUE NOT NULL,      -- BTC/USDT
    base_asset VARCHAR(10) NOT NULL,         -- BTC
    quote_asset VARCHAR(10) NOT NULL,        -- USDT
    enabled BOOLEAN DEFAULT TRUE,
    min_trade_value_usd DECIMAL(20, 8),
    created_at TIMESTAMP,
    updated_at TIMESTAMP
);
```

**That's it!** No CoinGecko metadata, no sync logs, just the pairs you need.

---

## Manage Pairs

### View All Pairs

```sql
SELECT symbol, enabled FROM asset_pairs ORDER BY symbol;
```

### Enable/Disable Pairs

```sql
-- Disable a pair
UPDATE asset_pairs SET enabled = false WHERE symbol = 'DOGE/USDT';

-- Enable a pair
UPDATE asset_pairs SET enabled = true WHERE symbol = 'SOL/USDT';
```

### Get Enabled Pairs Only

```sql
SELECT symbol FROM asset_pairs WHERE enabled = true ORDER BY symbol;
```

### Delete a Pair

```sql
DELETE FROM asset_pairs WHERE symbol = 'SHIB/USDT';
```

---

## How It Works

1. **Fetch** - Calls CoinGecko API for top 50 cryptocurrencies
2. **Create Pairs** - Generates trading pairs with USDT as quote asset
3. **Upsert** - Inserts new pairs or updates existing ones
4. **Done** - No history, no logs, just the current top 50

---

## Re-sync Anytime

Just run the sync command again to update to the current top 50:

```bash
.\sync-coingecko.bat
```

This will:
- Add any new pairs that entered top 50
- Keep existing pairs (won't delete old ones)
- Update the list

---

## Schedule Daily Sync (Optional)

### Windows Task Scheduler

1. Open Task Scheduler
2. Create Basic Task
3. Name: "CoinGecko Sync"
4. Trigger: Daily at 2:00 AM
5. Action: Start `C:\Work\AI-Arbitrage\sync-coingecko.bat`

### Linux Cron

```bash
# Add to crontab
0 2 * * * cd /path/to/ai-arbitrage && ./sync-coingecko
```

---

## Troubleshooting

### Database Connection Failed

**Check PostgreSQL is running:**
```bash
docker compose ps
```

**Test connection:**
```bash
psql -U arbitrage -d arbitrage_db -c "SELECT 1"
```

### CoinGecko API Error

**Check internet connection:**
```bash
curl https://api.coingecko.com/api/v3/ping
```

**Response should be:** `{"gecko_says":"(V3) To the Moon!"}`

### No Pairs Added

**Check if pairs already exist:**
```sql
SELECT COUNT(*) FROM asset_pairs;
```

If count > 0, pairs already exist. The sync updates them, not adds duplicates.

---

## Example Output

```
═══════════════════════════════════════════════════════════
   CoinGecko Sync Complete - Top 50 Cryptocurrencies
═══════════════════════════════════════════════════════════

✅ Synced Pairs: 50
⏱️  Duration: 1.234s

📊 Total Enabled Trading Pairs: 50

Symbol          | Enabled | Min Trade Value
────────────────┼─────────┼────────────────
BTC/USDT        | true    | $100.00
ETH/USDT        | true    | $100.00
BNB/USDT        | true    | $100.00
SOL/USDT        | true    | $100.00
XRP/USDT        | true    | $100.00
...

═══════════════════════════════════════════════════════════

💡 These pairs are now available for arbitrage trading!
   Start the arbitrage engine to begin monitoring opportunities.
```

---

## Integration with Arbitrage Engine

In the future (Phase 6), the engine will automatically load these pairs:

```go
// Load enabled pairs from database
assetPairRepo := storage.NewAssetPairRepository(db.Pool())
enabledPairs, _ := assetPairRepo.GetEnabled(ctx)

// Subscribe to market data for all enabled pairs
for _, pair := range enabledPairs {
    marketDataManager.SubscribeSymbol(pair.Symbol)
}
```

---

## Summary

- ✅ **Simple** - Just fetch top 50 and store symbols
- ✅ **No Bloat** - No sync logs, no metadata
- ✅ **Dynamic** - Manage pairs via SQL
- ✅ **Fast** - Sync completes in 1-2 seconds
- ✅ **Flexible** - Re-sync anytime

**That's it! Simple and effective.** 🎉

---

## Need Help?

**View pairs:**
```sql
SELECT * FROM asset_pairs;
```

**Count pairs:**
```sql
SELECT COUNT(*) FROM asset_pairs WHERE enabled = true;
```

**Check sync worked:**
```bash
psql -U arbitrage -d arbitrage_db -c "SELECT COUNT(*) FROM asset_pairs"
```

Should return: `50` (or more if you've added custom pairs)
