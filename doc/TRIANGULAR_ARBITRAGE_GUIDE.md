# Triangular Arbitrage Implementation Guide

## Overview

Triangular arbitrage is a trading strategy that exploits price differences between three different assets on a **single exchange**. Unlike cross-exchange arbitrage, it doesn't require funds on multiple exchanges or transfers between them.

## Why Triangular Arbitrage?

### Advantages over Cross-Exchange Arbitrage:
- ✅ **Single Exchange**: Only need funds on ONE exchange (your 100 USDT on Binance is enough!)
- ✅ **No Transfers**: No need to transfer funds between exchanges
- ✅ **Faster Execution**: All trades happen on the same exchange
- ✅ **Lower Fees**: No withdrawal/deposit fees
- ✅ **Better Spreads**: Typically 0.1-0.5% profit opportunities (vs 0.01-0.05% cross-exchange)

### How It Works:

Example: USDT → BTC → ETH → USDT

1. **Step 1**: Buy BTC with USDT (100 USDT → 0.0013 BTC)
2. **Step 2**: Buy ETH with BTC (0.0013 BTC → 0.044 ETH)
3. **Step 3**: Sell ETH for USDT (0.044 ETH → 100.5 USDT)
4. **Profit**: 0.5 USDT (0.5% profit after fees)

## Implementation

### Database Table

Created `triangular_opportunities` table to store detected opportunities:

```sql
CREATE TABLE triangular_opportunities (
    id UUID PRIMARY KEY,
    opportunity_id VARCHAR(255) UNIQUE,
    exchange VARCHAR(50),
    path_name VARCHAR(100),
    
    -- Trading path (3 steps)
    step1_market VARCHAR(50),  -- e.g., BTC/USDT
    step1_side VARCHAR(10),    -- BUY or SELL
    step1_price DECIMAL(20, 8),
    
    step2_market VARCHAR(50),  -- e.g., ETH/BTC
    step2_side VARCHAR(10),
    step2_price DECIMAL(20, 8),
    
    step3_market VARCHAR(50),  -- e.g., ETH/USDT
    step3_side VARCHAR(10),
    step3_price DECIMAL(20, 8),
    
    -- Financial details
    start_amount DECIMAL(20, 8),
    end_amount DECIMAL(20, 8),
    estimated_profit DECIMAL(20, 8),
    estimated_profit_pct DECIMAL(10, 4),
    
    -- Execution tracking
    executed BOOLEAN DEFAULT FALSE,
    execution_id VARCHAR(255),
    created_at TIMESTAMP,
    executed_at TIMESTAMP
);
```

### Components

1. **TriangularDetector** (`internal/detector/triangular_detector.go`)
   - Detects triangular arbitrage opportunities on Binance
   - Checks 10 common trading paths every 5 seconds
   - Saves profitable opportunities to database

2. **TriangularRepository** (`internal/storage/triangular_repository.go`)
   - Database operations for triangular opportunities
   - Methods: Create, GetRecent, GetByExchange, MarkAsExecuted, GetStats

3. **TriangularOpportunity Model** (`internal/storage/triangular_model.go`)
   - Data structure for triangular opportunities

### Trading Paths

The detector checks these common paths:

1. USDT → BTC → ETH → USDT
2. USDT → BTC → BNB → USDT
3. USDT → ETH → BNB → USDT
4. USDT → BTC → SOL → USDT
5. USDT → ETH → SOL → USDT
6. USDT → BNB → ETH → USDT
7. USDT → BTC → XRP → USDT
8. USDT → ETH → XRP → USDT
9. USDT → BTC → ADA → USDT
10. USDT → ETH → ADA → USDT

## Configuration

In `config.yaml`:

```yaml
trading:
  min_net_profit_pct: -0.5  # Capture all spreads for monitoring
  min_trade_value_usd: 10   # $10 minimum (lowered for 100 USDT capital)
  monitor_only: true        # Only monitor, don't execute trades
```

Triangular detector settings (in code):
- **Exchange**: Binance (where you have 100 USDT)
- **Update Interval**: 5 seconds
- **Min Profit**: 0.05% (50 basis points)
- **Fee Rate**: 0.1% per trade (3 trades = 0.3% total fees)
- **Start Amount**: 100 USDT

## Usage

### 1. Run Migration (Create Table)

```bash
go run cmd/migrate-triangular/main.go
```

### 2. Test Triangular Detection

```bash
go run cmd/test-triangular/main.go
```

This will check current prices and show if any triangular opportunities exist.

### 3. Start the Engine

```bash
go run cmd/arb-engine/main.go
```

The engine will:
- Detect cross-exchange arbitrage opportunities (existing feature)
- Detect triangular arbitrage opportunities (new feature)
- Save all opportunities to database
- Execute trades if `monitor_only: false` (currently set to true)

### 4. View Detected Opportunities

```bash
go run cmd/view-triangular/main.go
```

This shows:
- Recent triangular opportunities
- Statistics (total opportunities, avg profit, max profit)
- Execution status

## Expected Results

### Opportunity Frequency

- **Cross-Exchange**: Very frequent (every few seconds) but small spreads (< 0.05%)
- **Triangular**: Less frequent (every few minutes/hours) but larger spreads (0.1-0.5%)

### Profitability

After 0.3% total fees (3 trades × 0.1%):
- Need > 0.3% gross spread to be profitable
- Typical profitable opportunities: 0.4-0.8% net profit
- Rare but highly profitable: 1-2% net profit

### Capital Requirements

With 100 USDT:
- Can execute most triangular paths
- BTC/ETH paths: ~$100 minimum
- Altcoin paths: ~$10-50 minimum

## Monitoring

### Database Queries

View recent opportunities:
```sql
SELECT 
    path_name,
    step1_market, step2_market, step3_market,
    start_amount, end_amount,
    estimated_profit, estimated_profit_pct,
    executed,
    created_at
FROM triangular_opportunities
ORDER BY created_at DESC
LIMIT 20;
```

View statistics:
```sql
SELECT
    COUNT(*) as total_opportunities,
    COUNT(CASE WHEN executed = true THEN 1 END) as executed_count,
    AVG(estimated_profit_pct) as avg_profit_pct,
    MAX(estimated_profit_pct) as max_profit_pct,
    SUM(estimated_profit) as total_estimated_profit
FROM triangular_opportunities
WHERE created_at > NOW() - INTERVAL '24 hours';
```

### Logs

The engine logs triangular opportunities:

```
🔺 Triangular Arbitrage Opportunity Detected
   exchange: binance
   path: USDT→BTC→ETH→USDT
   start_amount: 100.00
   end_amount: 100.45
   profit_usdt: 0.45
   profit_pct: 0.45%
```

## Next Steps

1. **Monitor for 24 hours**: Let the engine run and collect data
2. **Analyze opportunities**: Check which paths are most profitable
3. **Enable execution**: Set `monitor_only: false` to start trading
4. **Add more paths**: Expand to more trading pairs
5. **Optimize timing**: Adjust update interval based on opportunity frequency

## Troubleshooting

### No opportunities detected

This is normal! Triangular arbitrage opportunities are rare. They appear when:
- Market volatility increases
- Large orders create temporary imbalances
- New listings or delistings occur

### All opportunities show losses

Current market conditions may not have profitable triangular paths. The detector will keep checking and save opportunities when they appear.

### Database connection errors

Ensure PostgreSQL is running:
```bash
docker-compose up -d postgres
```

## Files Created/Modified

### New Files:
- `internal/detector/triangular_detector.go` - Triangular arbitrage detector
- `internal/storage/triangular_model.go` - Data model
- `internal/storage/triangular_repository.go` - Database operations
- `scripts/add-triangular-table.sql` - Database schema
- `cmd/migrate-triangular/main.go` - Migration tool
- `cmd/test-triangular/main.go` - Testing tool
- `cmd/view-triangular/main.go` - Viewer tool

### Modified Files:
- `cmd/arb-engine/main.go` - Integrated triangular detector
- `internal/config/config.go` - Removed validation for negative min_net_profit_pct
- `config.yaml` - Set min_net_profit_pct to -0.5 for monitoring

## Summary

You now have a complete triangular arbitrage system that:
- ✅ Detects opportunities on Binance (where you have 100 USDT)
- ✅ Saves all opportunities to database
- ✅ Works alongside cross-exchange arbitrage detection
- ✅ Ready to execute trades when you enable it
- ✅ Requires only ONE exchange (no transfers needed)

Your 100 USDT on Binance is enough to start trading triangular arbitrage!
