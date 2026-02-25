# Database Access Guide

This guide shows you different ways to view your arbitrage trading data.

---

## 🚀 Quick Start - Database Viewer Tool (Easiest!)

I've created a simple viewer for you:

```bash
# Set your database password
$env:DB_PASSWORD="your_password"

# Run the viewer
.\view-db.exe
```

**Output:**
```
===========================================
   AI ARBITRAGE - DATABASE VIEWER
===========================================

📊 PnL SUMMARY (Last 24 Hours)
-------------------------------------------
Total Trades:      15
Successful:        12
Failed:            3
Win Rate:          80.00%
Total PnL:         $125.50
Average PnL:       $10.46
Total Fees:        $8.25

📈 RECENT TRADES (Last 10)
-------------------------------------------

1. Trade ID: exec-123
   Symbol:     BTC/USDT
   Direction:  BINANCE_BUY_BYBIT_SELL
   Quantity:   0.01000000
   Buy Price:  $50000.00
   Sell Price: $50100.00
   Net PnL:    $0.9500 (0.19%)
   Status:     SUCCESS
   Time:       2025-10-27 15:30:45

...

📅 DAILY PnL (Last 7 Days)
-------------------------------------------
2025-10-27 | Trades:  15 | PnL: $  125.50 | Avg: $ 8.37
2025-10-26 | Trades:   8 | PnL: $   45.20 | Avg: $ 5.65
...
```

---

## 📊 Option 1: pgAdmin (GUI - Best for exploration)

### Install pgAdmin
Download from: https://www.pgadmin.org/download/

### Connect to Database
1. Open pgAdmin
2. Right-click "Servers" → "Register" → "Server"
3. **General Tab:**
   - Name: `AI Arbitrage`
4. **Connection Tab:**
   - Host: `localhost`
   - Port: `5432`
   - Database: `arbitrage_db`
   - Username: `arbitrage`
   - Password: `your_password`
5. Click "Save"

### View Data
- Navigate: Servers → AI Arbitrage → Databases → arbitrage_db → Schemas → public → Tables
- Right-click any table → "View/Edit Data" → "All Rows"

**Available Tables:**
- `orders` - All buy/sell orders
- `trades` - Completed arbitrage trades
- `balances_snapshot` - Historical balance data
- `arbitrage_opportunities` - Detected opportunities
- `risk_violations` - Risk management events
- `system_metrics` - Performance metrics

---

## 💻 Option 2: Command Line (psql)

### If using Docker:
```bash
# Connect to PostgreSQL in Docker
docker compose exec postgres psql -U arbitrage -d arbitrage_db
```

### If using native PostgreSQL:
```bash
# Windows PowerShell
$env:PGPASSWORD="your_password"
psql -U arbitrage -d arbitrage_db -h localhost
```

### Useful SQL Queries:

#### List all tables
```sql
\dt
```

#### View recent orders
```sql
SELECT order_id, exchange, symbol, side, quantity, price, status, created_at 
FROM orders 
ORDER BY created_at DESC 
LIMIT 10;
```

#### View recent trades with PnL
```sql
SELECT 
    trade_id, 
    symbol, 
    direction,
    quantity,
    avg_buy_price, 
    avg_sell_price, 
    net_pnl, 
    net_pnl_pct, 
    status, 
    created_at 
FROM trades 
ORDER BY created_at DESC 
LIMIT 10;
```

#### PnL Summary
```sql
SELECT 
    COUNT(*) as total_trades,
    SUM(CASE WHEN status = 'SUCCESS' THEN 1 ELSE 0 END) as successful,
    SUM(CASE WHEN status != 'SUCCESS' THEN 1 ELSE 0 END) as failed,
    ROUND(100.0 * SUM(CASE WHEN status = 'SUCCESS' THEN 1 ELSE 0 END) / COUNT(*), 2) as win_rate_pct,
    ROUND(SUM(net_pnl)::numeric, 2) as total_pnl,
    ROUND(AVG(net_pnl)::numeric, 4) as avg_pnl,
    ROUND(SUM(buy_fees + sell_fees)::numeric, 2) as total_fees
FROM trades;
```

#### Daily PnL (last 7 days)
```sql
SELECT 
    DATE(created_at) as trade_date,
    COUNT(*) as trades,
    ROUND(SUM(net_pnl)::numeric, 2) as daily_pnl,
    ROUND(AVG(net_pnl)::numeric, 4) as avg_pnl,
    ROUND(SUM(buy_fees + sell_fees)::numeric, 2) as fees
FROM trades
WHERE created_at > NOW() - INTERVAL '7 days'
GROUP BY DATE(created_at)
ORDER BY trade_date DESC;
```

#### Latest balance snapshots
```sql
SELECT 
    exchange, 
    asset, 
    available, 
    locked, 
    total, 
    timestamp 
FROM balances_snapshot 
ORDER BY timestamp DESC 
LIMIT 20;
```

#### Best performing trades
```sql
SELECT 
    trade_id,
    symbol,
    net_pnl,
    net_pnl_pct,
    created_at
FROM trades
WHERE status = 'SUCCESS'
ORDER BY net_pnl DESC
LIMIT 10;
```

#### Trading volume by symbol
```sql
SELECT 
    symbol,
    COUNT(*) as trade_count,
    ROUND(SUM(quantity)::numeric, 8) as total_volume,
    ROUND(SUM(net_pnl)::numeric, 2) as total_pnl
FROM trades
GROUP BY symbol
ORDER BY total_pnl DESC;
```

#### Exit psql
```sql
\q
```

---

## 🔧 Option 3: DBeaver (Cross-platform GUI)

### Install DBeaver
Download from: https://dbeaver.io/download/

### Connect
1. New Connection → PostgreSQL
2. Fill in:
   - Host: `localhost`
   - Port: `5432`
   - Database: `arbitrage_db`
   - Username: `arbitrage`
   - Password: `your_password`
3. Test Connection → Finish

### Features
- Visual query builder
- SQL editor with autocomplete
- Data export (CSV, Excel, JSON)
- ER diagrams
- Table relationships

---

## 🐳 Option 4: Quick Docker Commands

### Check if database is running:
```bash
docker compose ps postgres
```

### View table row counts:
```bash
docker compose exec postgres psql -U arbitrage -d arbitrage_db -c "
SELECT 
    'orders' as table_name, 
    COUNT(*) as row_count 
FROM orders
UNION ALL
SELECT 'trades', COUNT(*) FROM trades
UNION ALL
SELECT 'balances_snapshot', COUNT(*) FROM balances_snapshot;
"
```

### View recent trades (quick peek):
```bash
docker compose exec postgres psql -U arbitrage -d arbitrage_db -c "
SELECT trade_id, symbol, net_pnl, status, created_at 
FROM trades 
ORDER BY created_at DESC 
LIMIT 5;
"
```

### Database size:
```bash
docker compose exec postgres psql -U arbitrage -d arbitrage_db -c "
SELECT pg_size_pretty(pg_database_size('arbitrage_db')) as database_size;
"
```

---

## 📈 Recommended Workflow

### For Daily Monitoring:
1. **Quick Check**: Run `.\view-db.exe` to see summary
2. **Detailed Analysis**: Use pgAdmin for deep dives

### For Development:
1. **Testing**: Use psql for quick SQL queries
2. **Debugging**: DBeaver for examining data structure

### For Production:
1. **Automated**: Set up scheduled reports
2. **Real-time**: Use Grafana dashboards (Phase 6)

---

## 🔍 Common Questions

### Q: No data showing?
**A:** The engine must be running and executing trades. Or start PostgreSQL:
```bash
docker compose up -d postgres
./arb-engine.exe
```

### Q: Connection refused?
**A:** Check PostgreSQL is running:
```bash
docker compose ps
```

### Q: Password incorrect?
**A:** Set environment variable:
```bash
$env:DB_PASSWORD="your_password"
```

### Q: Want to export data?
**A:** Use psql with CSV output:
```bash
docker compose exec postgres psql -U arbitrage -d arbitrage_db -c "
COPY (SELECT * FROM trades ORDER BY created_at DESC LIMIT 100) 
TO STDOUT WITH CSV HEADER;" > trades_export.csv
```

---

## 🎯 Next Steps

1. **Start Database**: `docker compose up -d postgres`
2. **Run Engine**: `./arb-engine.exe`
3. **View Data**: `./view-db.exe`
4. **Install GUI Tool**: pgAdmin or DBeaver for visual exploration

---

## 📚 Table Schema Reference

### orders
- `id` - UUID primary key
- `order_id` - Exchange order ID
- `client_order_id` - Our client order ID
- `exchange` - binance/bybit
- `symbol` - Trading pair
- `side` - BUY/SELL
- `quantity`, `price` - Order details
- `status` - NEW/FILLED/CANCELLED
- `filled_quantity`, `average_price`, `fees` - Execution details

### trades
- `id` - UUID primary key
- `trade_id` - Execution ID
- `buy_order_id`, `sell_order_id` - Foreign keys to orders
- `symbol` - Trading pair
- `quantity` - Trade size
- `avg_buy_price`, `avg_sell_price` - Execution prices
- `buy_fees`, `sell_fees` - Trading fees
- `net_pnl`, `net_pnl_pct` - Profit/loss
- `status` - SUCCESS/PARTIAL/FAILED

### balances_snapshot
- `id` - UUID primary key
- `exchange` - Exchange name
- `asset` - Currency (BTC, USDT, etc.)
- `available`, `locked`, `total` - Balance amounts
- `timestamp` - Snapshot time

---

**Happy Data Exploration! 🎉**

For Phase 6, we'll add Grafana dashboards for real-time visualization!

