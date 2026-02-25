# 📊 Database Viewing Guide

Complete guide to viewing all your database tables and data.

---

## 🚀 Quick Methods

### **Method 1: New Table Viewer Tool (Easiest!)**

I just created a simple viewer for you:

```bash
# Build and run
.\view-tables.bat
```

**Shows:**
- Row counts for all tables
- Asset pairs (first 20)
- Recent trades (last 5)
- Recent opportunities (last 5)

---

### **Method 2: Existing Viewer Tools**

You already have these:

```bash
# View orders, trades, PnL, opportunities
.\view-db.bat

# View arbitrage opportunities with statistics
.\view-opportunities.bat
```

---

### **Method 3: psql Interactive Shell**

```bash
# Connect to database
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db
```

**Once connected, useful commands:**

```sql
-- List all tables
\dt

-- Show table structure
\d asset_pairs
\d orders
\d trades

-- View all data from a table
SELECT * FROM asset_pairs;
SELECT * FROM orders LIMIT 10;
SELECT * FROM trades LIMIT 10;

-- Count rows
SELECT COUNT(*) FROM asset_pairs;
SELECT COUNT(*) FROM orders;

-- Exit
\q
```

---

### **Method 4: One-Line Commands (No Interactive Shell)**

```bash
# List all tables
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "\dt"

# View asset pairs
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "SELECT * FROM asset_pairs;"

# Count rows in each table
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "SELECT COUNT(*) FROM asset_pairs;"
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "SELECT COUNT(*) FROM orders;"
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "SELECT COUNT(*) FROM trades;"
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "SELECT COUNT(*) FROM arbitrage_opportunities;"
```

---

## 📋 All Database Tables

Your database has these tables:

| Table Name | Purpose |
|------------|---------|
| `orders` | Individual buy/sell orders |
| `trades` | Completed arbitrage trades |
| `balances_snapshot` | Historical balance data |
| `arbitrage_opportunities` | Detected opportunities |
| `asset_pairs` | Trading pairs (BTC/USDT, etc.) |
| `exchange_configs` | Exchange settings |
| `risk_violations` | Risk management events |
| `system_metrics` | Performance metrics |

---

## 🔍 Useful SQL Queries

### **View Asset Pairs**

```sql
-- All pairs
SELECT * FROM asset_pairs ORDER BY symbol;

-- Enabled pairs only
SELECT symbol, enabled, min_trade_value_usd 
FROM asset_pairs 
WHERE enabled = true 
ORDER BY symbol;

-- Count pairs
SELECT COUNT(*) as total_pairs FROM asset_pairs;
SELECT COUNT(*) as enabled_pairs FROM asset_pairs WHERE enabled = true;
```

### **View Orders**

```sql
-- Recent orders
SELECT order_id, exchange, symbol, side, quantity, price, status, created_at 
FROM orders 
ORDER BY created_at DESC 
LIMIT 10;

-- Orders by status
SELECT status, COUNT(*) as count 
FROM orders 
GROUP BY status;

-- Orders by exchange
SELECT exchange, COUNT(*) as count 
FROM orders 
GROUP BY exchange;
```

### **View Trades**

```sql
-- Recent trades
SELECT trade_id, symbol, net_pnl, net_pnl_pct, status, created_at 
FROM trades 
ORDER BY created_at DESC 
LIMIT 10;

-- Total PnL
SELECT 
    COUNT(*) as total_trades,
    SUM(net_pnl) as total_pnl,
    AVG(net_pnl) as avg_pnl
FROM trades;

-- Trades by symbol
SELECT symbol, COUNT(*) as count, SUM(net_pnl) as total_pnl 
FROM trades 
GROUP BY symbol 
ORDER BY total_pnl DESC;
```

### **View Opportunities**

```sql
-- Recent opportunities
SELECT opportunity_id, symbol, estimated_net_profit_pct, executed, created_at 
FROM arbitrage_opportunities 
ORDER BY created_at DESC 
LIMIT 10;

-- Execution rate
SELECT 
    COUNT(*) as total,
    SUM(CASE WHEN executed THEN 1 ELSE 0 END) as executed,
    ROUND(SUM(CASE WHEN executed THEN 1 ELSE 0 END)::numeric / COUNT(*) * 100, 2) as execution_rate_pct
FROM arbitrage_opportunities;

-- Top opportunities by profit
SELECT symbol, estimated_net_profit_pct, executed 
FROM arbitrage_opportunities 
ORDER BY estimated_net_profit_pct DESC 
LIMIT 10;
```

### **View Balances**

```sql
-- Latest balances
SELECT DISTINCT ON (exchange, asset) 
    exchange, asset, available, locked, total, timestamp 
FROM balances_snapshot 
ORDER BY exchange, asset, timestamp DESC;

-- Balance history for specific asset
SELECT exchange, asset, total, timestamp 
FROM balances_snapshot 
WHERE asset = 'BTC' 
ORDER BY timestamp DESC 
LIMIT 10;
```

---

## 🛠️ Advanced Queries

### **Daily Trading Summary**

```sql
SELECT 
    DATE(created_at) as trade_date,
    COUNT(*) as trades,
    SUM(net_pnl) as daily_pnl,
    AVG(net_pnl) as avg_pnl
FROM trades
GROUP BY DATE(created_at)
ORDER BY trade_date DESC;
```

### **Opportunity Performance by Symbol**

```sql
SELECT 
    symbol,
    COUNT(*) as opportunities,
    SUM(CASE WHEN executed THEN 1 ELSE 0 END) as executed,
    ROUND(AVG(estimated_net_profit_pct), 4) as avg_profit_pct
FROM arbitrage_opportunities
GROUP BY symbol
ORDER BY opportunities DESC;
```

### **Exchange Performance**

```sql
SELECT 
    exchange,
    COUNT(*) as orders,
    SUM(CASE WHEN status = 'FILLED' THEN 1 ELSE 0 END) as filled,
    ROUND(SUM(CASE WHEN status = 'FILLED' THEN 1 ELSE 0 END)::numeric / COUNT(*) * 100, 2) as fill_rate_pct
FROM orders
GROUP BY exchange;
```

---

## 📊 Export Data

### **Export to CSV**

```bash
# Export asset pairs
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "COPY (SELECT * FROM asset_pairs) TO STDOUT WITH CSV HEADER" > asset_pairs.csv

# Export trades
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "COPY (SELECT * FROM trades) TO STDOUT WITH CSV HEADER" > trades.csv

# Export opportunities
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "COPY (SELECT * FROM arbitrage_opportunities) TO STDOUT WITH CSV HEADER" > opportunities.csv
```

---

## 🖥️ GUI Tools (Optional)

### **pgAdmin** (Recommended)

1. Download: https://www.pgadmin.org/download/
2. Install and open
3. Add server:
   - Host: `localhost`
   - Port: `5432`
   - Database: `arbitrage_db`
   - Username: `arbitrage`
   - Password: (your DB_PASSWORD)
4. Browse tables visually

### **DBeaver** (Alternative)

1. Download: https://dbeaver.io/download/
2. Install and open
3. New Connection → PostgreSQL
4. Fill in connection details
5. Browse and query tables

---

## 🔧 Troubleshooting

### **Can't Connect to Database**

```bash
# Check if PostgreSQL is running
docker compose ps

# Should show arb-postgres as "Up (healthy)"

# If not running, start it
docker compose up -d postgres
```

### **Permission Denied**

```bash
# Make sure you're using the correct user
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db

# Not: psql -U postgres
```

### **Table Doesn't Exist**

```bash
# Re-run database initialization
docker exec -i arb-postgres psql -U arbitrage -d arbitrage_db < scripts/init-db.sql
```

---

## 📝 Quick Reference

### **View Everything**

```bash
# Use the new viewer tool
.\view-tables.bat
```

### **View Specific Table**

```bash
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "SELECT * FROM asset_pairs;"
```

### **Count Rows**

```bash
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db -c "SELECT COUNT(*) FROM asset_pairs;"
```

### **Interactive Shell**

```bash
docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db
```

---

## 🎯 Summary

**Easiest Methods:**
1. ✅ `.\view-tables.bat` - New viewer tool (shows everything)
2. ✅ `.\view-db.bat` - Existing viewer (orders, trades, PnL)
3. ✅ `.\view-opportunities.bat` - Opportunity statistics

**For Custom Queries:**
- Use `psql` interactive shell
- Or one-line commands with `-c` flag

**For Visual Browsing:**
- Install pgAdmin or DBeaver

---

**That's it! You now have multiple ways to view all your database data!** 🎉
