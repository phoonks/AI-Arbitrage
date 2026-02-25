# Arbitrage Opportunity Persistence Guide

**Date:** October 29, 2025  
**Feature:** Opportunity Tracking & Analysis

---

## Overview

This feature enables complete tracking of all detected arbitrage opportunities in the database. You can now analyze:
- How well your arbitrage system is performing
- What profit percentage each opportunity offers
- Which opportunities were executed vs. missed
- Execution rate and system effectiveness

---

## What's Saved to Database

Every time an arbitrage opportunity is detected, the following information is automatically saved:

### Opportunity Data
- **Opportunity ID**: Unique identifier
- **Symbol**: Trading pair (e.g., BTC/USDT)
- **Direction**: Which exchange to buy/sell (e.g., Binance→Bybit)
- **Buy Exchange**: Where to buy
- **Buy Price**: Purchase price
- **Sell Exchange**: Where to sell
- **Sell Price**: Selling price
- **Executable Volume**: How much can be traded
- **Estimated Net Profit**: Profit in USD ($)
- **Estimated Net Profit %**: Profit percentage (%)
- **Confidence**: Opportunity confidence score (0-1)
- **Executed**: Whether the opportunity was executed (true/false)
- **Created At**: Timestamp when detected

---

## Features Implemented

### 1. OpportunityRepository (`internal/storage/opportunity_repository.go`)
Database operations for opportunities:
- ✅ Create new opportunity records
- ✅ Query by ID or opportunity ID
- ✅ Get recent opportunities
- ✅ Get opportunities by date range
- ✅ Get opportunities by symbol
- ✅ Mark opportunity as executed
- ✅ Get execution statistics
- ✅ Get top opportunities by profit %
- ✅ Cleanup old opportunities

### 2. PersistenceService Updates (`internal/storage/persistence.go`)
Added methods:
- `PersistOpportunity()` - Save detected opportunity
- `MarkOpportunityAsExecuted()` - Mark when executed
- `GetOpportunityStats()` - Get statistics
- `GetRecentOpportunities()` - Get recent list
- `GetTopOpportunities()` - Get highest profit opportunities

### 3. Main Engine Integration (`cmd/arb-engine/main.go`)
Automatic persistence:
- **Line 381-388**: Every detected opportunity is saved to database
- **Line 435-442**: Executed opportunities are marked as executed
- Works even if database is unavailable (graceful degradation)

### 4. Opportunity Viewer Utility (`cmd/view-opportunities/main.go`)
Interactive menu to analyze opportunities:
- View recent opportunities
- View top opportunities by profit %
- View statistics (execution rate, average profit, etc.)
- Execution rate analysis across time periods
- Filter by symbol

---

## How to Use

### Step 1: Ensure Database is Running

```bash
# Start PostgreSQL (if using Docker Compose)
docker compose up -d postgres

# Verify database is accessible
docker compose ps
```

### Step 2: Start the Arbitrage Engine

```bash
# The engine will automatically persist all detected opportunities
.\arb-engine.exe

# Or use verbose mode
.\arb-engine-verbose.exe
```

### Step 3: View Opportunities

**Windows:**
```bash
# Using batch file (recommended)
.\view-opportunities.bat

# Or build and run manually
go build -o view-opportunities.exe ./cmd/view-opportunities
.\view-opportunities.exe
```

**Linux/Mac:**
```bash
go build -o view-opportunities ./cmd/view-opportunities
./view-opportunities
```

---

## Opportunity Viewer Menu

```
╔═══════════════════════════════════════════════════════════╗
║        Arbitrage Opportunity Viewer                      ║
╚═══════════════════════════════════════════════════════════╝

[1] View Recent Opportunities (Last 20)
[2] View Top Opportunities by Profit % (Last 24h)
[3] View Opportunity Statistics (Last 24h)
[4] View Execution Rate Analysis
[5] View Opportunities by Symbol
[6] Exit
```

### Menu Options Explained

#### [1] View Recent Opportunities
Shows the last 20 detected opportunities with full details:
- Execution status (✅ Executed / ❌ Missed)
- Buy/Sell exchanges and prices
- Estimated profit in USD and percentage
- Confidence score
- Timestamp

**Example Output:**
```
[1] ✅ Executed
    ID: arb-BTC/USDT-binance_buy_bybit_sell-1730188234
    Symbol: BTC/USDT
    Direction: binance_buy_bybit_sell
    Buy: binance @ $34521.50
    Sell: bybit @ $34598.20
    Volume: 0.0500
    💰 Est. Profit: $3.84 (0.2217%)
    📊 Confidence: 0.90
    🕐 Time: 2025-10-29 14:23:54
```

#### [2] View Top Opportunities
Shows top 10 opportunities by profit percentage in last 24 hours:
- Quickly identify highest-profit opportunities
- See which were executed vs. missed
- Analyze if high-profit opportunities are being captured

**Example Output:**
```
[1] ✅ BTC/USDT - 0.4523% profit potential
    Buy: binance @ $34500.00 → Sell: bybit @ $34656.00
    💰 Est. Profit: $7.80 on 0.1000 volume
    🕐 2025-10-29 12:15:23
```

#### [3] View Opportunity Statistics
Comprehensive statistics for last 24 hours:
- Total opportunities detected
- Execution rate (executed / total)
- Average, max, min profit percentages
- Total estimated profit
- System health indicator

**Example Output:**
```
📊 Total Opportunities: 145
✅ Executed: 87
❌ Missed: 58
📈 Execution Rate: 60.00%

💰 Profit Analysis:
   Average Profit %: 0.2134%
   Max Profit %: 0.4523%
   Min Profit %: 0.0812%
   Total Est. Profit: $245.67

🔍 System Health:
   ⚠️  Good - Moderate execution rate
```

#### [4] View Execution Rate Analysis
Compare execution rates across different time periods:
- Last 1 hour
- Last 6 hours
- Last 24 hours
- Trend analysis (improving/declining/stable)

**Example Output:**
```
📊 Last 1 Hour:
   Opportunities: 12 | Executed: 9 | Rate: 75.00% | Avg Profit: 0.2341%

📊 Last 6 Hours:
   Opportunities: 68 | Executed: 44 | Rate: 64.71% | Avg Profit: 0.2189%

📊 Last 24 Hours:
   Opportunities: 145 | Executed: 87 | Rate: 60.00% | Avg Profit: 0.2134%

📈 Trend Analysis:
   ⬆️  Execution rate improving
```

#### [5] View Opportunities by Symbol
Filter opportunities by specific trading pair:
- Enter symbol (e.g., BTC/USDT, ETH/USDT)
- See symbol-specific performance
- Identify which pairs are most profitable

---

## Understanding the Data

### Execution Rate
**Formula:** (Executed Opportunities / Total Opportunities) × 100

**What it means:**
- **≥80%**: Excellent - System is capturing most opportunities
- **50-80%**: Good - Moderate capture rate, consider tuning
- **<50%**: Low - Review risk parameters and execution speed

### Estimated Net Profit %
This is the **key metric** showing profitability:
- Includes trading fees from both exchanges
- Accounts for slippage estimates
- Shows net profit after all costs

**Target:** Per your spec (pm.md), aim for ≥0.25% net profit

### Confidence Score
A value between 0 and 1 indicating:
- Exchange connectivity quality
- Orderbook depth
- Fill probability
- Higher is better (1.0 = highest confidence)

---

## Database Queries

### Direct SQL Queries

If you want to query the database directly:

```sql
-- Count total opportunities
SELECT COUNT(*) FROM arbitrage_opportunities;

-- Get execution rate
SELECT 
    COUNT(*) as total,
    SUM(CASE WHEN executed THEN 1 ELSE 0 END) as executed,
    ROUND(SUM(CASE WHEN executed THEN 1 ELSE 0 END)::numeric / COUNT(*) * 100, 2) as execution_rate_pct
FROM arbitrage_opportunities
WHERE created_at > NOW() - INTERVAL '24 hours';

-- Get highest profit opportunities
SELECT 
    symbol, 
    buy_exchange, 
    sell_exchange, 
    estimated_net_profit_pct,
    executed,
    created_at
FROM arbitrage_opportunities
ORDER BY estimated_net_profit_pct DESC
LIMIT 10;

-- Get average profit by symbol
SELECT 
    symbol,
    COUNT(*) as opportunities,
    ROUND(AVG(estimated_net_profit_pct), 4) as avg_profit_pct,
    SUM(CASE WHEN executed THEN 1 ELSE 0 END) as executed_count
FROM arbitrage_opportunities
GROUP BY symbol
ORDER BY avg_profit_pct DESC;
```

---

## Performance Monitoring

### What to Monitor

1. **Execution Rate**
   - Should be ≥50% for healthy system
   - If dropping, check risk parameters

2. **Average Profit %**
   - Target: ≥0.25% (per spec)
   - If lower, adjust `min_net_profit_pct` in config

3. **Missed Opportunities**
   - High-profit opportunities being missed?
   - Review risk controller settings
   - Check latency metrics

4. **Opportunity Frequency**
   - How many opportunities per hour?
   - Varies by market volatility
   - More volatile = more opportunities

---

## Troubleshooting

### No Opportunities in Database
**Check:**
1. Database is running and connected
2. Arbitrage engine is running
3. Market data feeds are connected
4. Check logs for "Failed to persist opportunity" warnings

### All Opportunities Marked as Missed
**Possible causes:**
1. Risk validation too strict (adjust config)
2. Insufficient balances
3. Circuit breakers triggered
4. Execution latency too high

### Low Execution Rate
**Solutions:**
1. Reduce `min_net_profit_pct` threshold
2. Increase balance buffers
3. Check exchange connectivity
4. Review risk parameters in `config.yaml`

---

## Configuration

Relevant settings in `config.yaml`:

```yaml
trading:
  symbols:
    - "BTC/USDT"
    - "ETH/USDT"
  min_net_profit_pct: 0.20      # Minimum profit % threshold
  min_trade_value_usd: 100      # Minimum trade size
  max_pct_of_balance_per_trade: 0.01  # Max 1% of balance per trade

database:
  host: localhost
  port: 5432
  user: arbitrage
  database: arbitrage_db
  # Connection pool settings
  max_conns: 25
  min_conns: 5
```

---

## Data Retention

- **Opportunities**: No automatic cleanup (keep all for analysis)
- **Balance Snapshots**: Deleted after 30 days
- **Manual Cleanup**: Use opportunity repository methods if needed

To manually cleanup old opportunities (if needed):
```go
// Delete opportunities older than 90 days
deleted, err := opportunityRepo.DeleteOldOpportunities(ctx, 90)
```

---

## Example Workflow

### Daily Monitoring Routine

1. **Morning Check:**
   ```bash
   .\view-opportunities.bat
   # Select [3] - View Statistics
   ```
   - Check execution rate (should be ≥50%)
   - Review average profit %

2. **Performance Review:**
   ```bash
   # Select [4] - Execution Rate Analysis
   ```
   - Compare 1h, 6h, 24h rates
   - Identify trends

3. **High-Profit Analysis:**
   ```bash
   # Select [2] - Top Opportunities
   ```
   - Were high-profit opportunities executed?
   - If not, why? (check risk logs)

4. **Symbol Performance:**
   ```bash
   # Select [5] - By Symbol
   # Enter: BTC/USDT
   ```
   - Which pairs are most profitable?
   - Focus optimization on best performers

---

## Success Metrics

### Healthy System Indicators

✅ **Execution Rate:** 60-85%  
✅ **Average Profit:** ≥0.25%  
✅ **Opportunities/Hour:** 5-20 (depends on volatility)  
✅ **Confidence:** Average ≥0.85  
✅ **Missed High-Profit:** <20% of opportunities >0.4% profit missed

### Warning Signs

⚠️ **Execution Rate:** <50%  
⚠️ **Average Profit:** <0.20%  
⚠️ **Many missed opportunities:** Review risk settings  
⚠️ **No opportunities:** Check market data feeds

---

## Integration with Spec

This implementation aligns with your technical specification:

**From pm.md:**
- ✅ "Opportunity Detector emits candidate opportunities" (Section 4.3)
- ✅ "Accounting & PnL: PostgreSQL tables for orders, trades" (Section 4.7)
- ✅ Database schema includes `arbitrage_opportunities` table

**From lead.md:**
- ✅ Phase 5 Deliverable: "PnL JSON API" - Extended with opportunity tracking
- ✅ Phase 5 Deliverable: "Periodic reconciliation" - Opportunities tracked

---

## Summary

You can now:
- ✅ **Track every opportunity** detected by your system
- ✅ **Analyze profit potential** for each opportunity
- ✅ **Monitor execution rate** to gauge system effectiveness
- ✅ **Identify high-profit opportunities** that were missed
- ✅ **Compare performance** across time periods and symbols
- ✅ **Make data-driven decisions** about configuration tuning

**Key Insight:** This data helps you answer "Is my arbitrage system working well?" by showing you exactly what opportunities exist and how many you're capturing.

---

**Next Steps:**
1. Start the arbitrage engine
2. Let it run for a few hours
3. Run `.\view-opportunities.bat`
4. Analyze the data and optimize your configuration

Good luck with your arbitrage trading! 🚀

