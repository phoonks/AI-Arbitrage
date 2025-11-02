# Phase 5 Enhancement: Opportunity Persistence

**Date:** October 29, 2025  
**Status:** ✅ COMPLETE  
**Enhancement:** Added comprehensive arbitrage opportunity tracking to database

---

## What Was Added

### 1. New Files Created

#### `internal/storage/opportunity_repository.go` (405 lines)
Complete database operations for opportunities:
- ✅ Create new opportunities
- ✅ Query by ID, symbol, date range
- ✅ Mark as executed
- ✅ Get execution statistics
- ✅ Get top opportunities by profit %
- ✅ Data cleanup methods

#### `cmd/view-opportunities/main.go` (283 lines)
Interactive viewer utility with 6 menu options:
1. View Recent Opportunities (Last 20)
2. View Top Opportunities by Profit %
3. View Opportunity Statistics
4. Execution Rate Analysis
5. View Opportunities by Symbol
6. Exit

#### `view-opportunities.bat`
Windows batch file for easy execution

#### `OPPORTUNITY_PERSISTENCE_GUIDE.md`
Complete user guide with:
- How to use the viewer
- Understanding metrics
- SQL query examples
- Troubleshooting tips
- Performance monitoring

---

## Files Modified

### `internal/storage/persistence.go`
**Added 5 new methods:**
- `PersistOpportunity()` - Save opportunities to DB
- `MarkOpportunityAsExecuted()` - Mark when traded
- `GetOpportunityStats()` - Statistics for time period
- `GetRecentOpportunities()` - Get recent list
- `GetTopOpportunities()` - Get highest profit opportunities

### `internal/storage/manager.go`
**Changes:**
- Added `opportunityRepo` field to Manager
- Initialize OpportunityRepository in constructor
- Added getter method `GetOpportunityRepository()`

### `cmd/arb-engine/main.go`
**Added automatic persistence:**
- **Line 381-388**: Save every detected opportunity to database
- **Line 435-442**: Mark opportunity as executed when trade completes

---

## Database Schema

The `arbitrage_opportunities` table (already existed in `init-db.sql`):

```sql
CREATE TABLE arbitrage_opportunities (
    id UUID PRIMARY KEY,
    opportunity_id VARCHAR(255) UNIQUE NOT NULL,
    symbol VARCHAR(20) NOT NULL,
    direction VARCHAR(50) NOT NULL,
    buy_exchange VARCHAR(50) NOT NULL,
    buy_price DECIMAL(20, 8) NOT NULL,
    sell_exchange VARCHAR(50) NOT NULL,
    sell_price DECIMAL(20, 8) NOT NULL,
    executable_volume DECIMAL(20, 8) NOT NULL,
    estimated_net_profit DECIMAL(20, 8) NOT NULL,
    estimated_net_profit_pct DECIMAL(10, 4) NOT NULL,
    confidence DECIMAL(5, 4) NOT NULL,
    executed BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
```

---

## How It Works

### Automatic Tracking Flow

```
1. Opportunity Detector detects arbitrage opportunity
   ↓
2. Opportunity logged to console
   ↓
3. ✨ NEW: Opportunity saved to database (PersistOpportunity)
   ↓
4. Risk validation check
   ↓
5. If passed: Execute trade
   ↓
6. ✨ NEW: Mark opportunity as executed (MarkOpportunityAsExecuted)
   ↓
7. Save orders and trade to database
```

### Data Flow

```
Detector → Main.go → PersistenceService → OpportunityRepository → PostgreSQL
                                    ↓
                         View-Opportunities Tool ← User
```

---

## Quick Start

### Step 1: Start System
```bash
# Start database
docker compose up -d postgres

# Start arbitrage engine (will auto-persist opportunities)
.\arb-engine.exe
```

### Step 2: View Opportunities
```bash
# Windows
.\view-opportunities.bat

# Or manually
go build -o view-opportunities.exe ./cmd/view-opportunities
.\view-opportunities.exe
```

### Step 3: Analyze Performance
Use the interactive menu to:
- See all detected opportunities
- Check execution rate (% of opportunities traded)
- View profit potential for each opportunity
- Identify trends over time

---

## Key Metrics You Can Now Track

### 1. Execution Rate
**What:** % of opportunities that were actually executed  
**Formula:** (Executed / Total) × 100  
**Target:** ≥50% is good, ≥80% is excellent

### 2. Average Profit %
**What:** Average profit percentage across all opportunities  
**Target:** ≥0.25% (per your spec in pm.md)

### 3. Opportunity Frequency
**What:** How many opportunities detected per hour  
**Varies by:** Market volatility, spread settings

### 4. Top Opportunities
**What:** Highest profit % opportunities  
**Use:** Identify if you're capturing the best trades

---

## Example Output

### Statistics View
```
╔═══════════════════════════════════════════════════════════╗
║        Opportunity Statistics (Last 24 hours)            ║
╚═══════════════════════════════════════════════════════════╝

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

### Recent Opportunities View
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

---

## Benefits

### 1. Performance Visibility
- Know exactly how many opportunities your system finds
- See which ones are profitable
- Track what percentage you're actually executing

### 2. System Health Monitoring
- Execution rate indicates if risk settings are too strict
- Low execution rate? Adjust parameters
- High execution rate? System is working well

### 3. Profitability Analysis
- See average profit % per opportunity
- Identify most profitable trading pairs
- Optimize configuration based on data

### 4. Historical Analysis
- Compare performance across time periods
- Identify trends (improving/declining)
- Make data-driven decisions

### 5. Debugging
- Why was an opportunity missed?
- What profit % opportunities are we seeing?
- Are we meeting our ≥0.25% target?

---

## Configuration Impact

Opportunities persist **regardless of risk validation**:
- All detected opportunities saved (even if not executed)
- Allows you to see what you're missing
- Helps tune risk parameters

**Risk Settings That Affect Execution Rate:**
```yaml
trading:
  min_net_profit_pct: 0.20      # Lower = more executions
  min_trade_value_usd: 100      # Lower = more executions
  max_pct_of_balance_per_trade: 0.01

risk:
  max_exposure_per_asset: 10000  # Higher = more executions
  balance_buffer_pct: 5.0        # Lower = more executions
```

---

## Comparison: Before vs After

### Before This Feature
- ❌ Opportunities only logged to console
- ❌ No historical tracking
- ❌ Can't analyze execution rate
- ❌ Don't know what profit % opportunities we're seeing
- ❌ Hard to optimize system

### After This Feature
- ✅ Every opportunity saved to database
- ✅ Complete historical record
- ✅ Execution rate tracking
- ✅ Profit % analysis
- ✅ Data-driven optimization

---

## Testing

### Verify It's Working

1. **Start the engine:**
   ```bash
   .\arb-engine.exe
   ```

2. **Wait for opportunities to be detected** (check console logs)

3. **View in database:**
   ```bash
   .\view-opportunities.bat
   # Select [1] to see recent opportunities
   ```

4. **Check database directly:**
   ```sql
   SELECT COUNT(*) FROM arbitrage_opportunities;
   ```

### Expected Behavior
- Every logged opportunity should appear in database
- Executed opportunities should have `executed = true`
- Timestamps should match detection time

---

## Integration with Existing Phase 5

This enhancement **extends** the existing Phase 5 completion:

**Already Implemented (PHASE5_COMPLETION.md):**
- ✅ Orders persistence
- ✅ Trades persistence
- ✅ Balance snapshots
- ✅ PnL tracking
- ✅ Reconciliation

**Now Added:**
- ✅ **Opportunity persistence**
- ✅ **Execution rate tracking**
- ✅ **Opportunity statistics**
- ✅ **Interactive viewer utility**

---

## File Count Summary

**New Files:** 4
- `internal/storage/opportunity_repository.go`
- `cmd/view-opportunities/main.go`
- `view-opportunities.bat`
- `OPPORTUNITY_PERSISTENCE_GUIDE.md`
- `PHASE5_OPPORTUNITY_TRACKING.md` (this file)

**Modified Files:** 3
- `internal/storage/persistence.go`
- `internal/storage/manager.go`
- `cmd/arb-engine/main.go`

**Total Lines Added:** ~800 lines

---

## Next Steps

1. **Start your engine** and let it detect opportunities
2. **Run the viewer** after a few hours of operation
3. **Analyze the data:**
   - Is execution rate acceptable?
   - Are profit %s meeting target (≥0.25%)?
   - Which symbols perform best?
4. **Optimize settings** based on insights
5. **Monitor daily** to ensure system health

---

## Support

**View the comprehensive guide:**
- See `OPPORTUNITY_PERSISTENCE_GUIDE.md` for detailed usage

**Common Questions:**

**Q: Why are all opportunities marked as "Missed"?**  
A: Check risk validation settings - they may be too strict

**Q: No opportunities appearing?**  
A: Verify database is connected and market data feeds are working

**Q: Low execution rate?**  
A: Review risk parameters, may need to be less conservative

**Q: Where's the data stored?**  
A: PostgreSQL `arbitrage_opportunities` table

---

## Conclusion

You now have complete visibility into your arbitrage system's performance! 

**Key Value:**
- 📊 Know if your system is working well
- 💰 See profit % for every opportunity  
- 🎯 Track execution rate
- 📈 Optimize based on data

**Your question answered:** *"I want to know our arbitrage system is working well and each opportunity can gain how many %"*

✅ **Now you can!** Just run `.\view-opportunities.bat` anytime to see full analytics.

---

**Feature Status:** ✅ COMPLETE  
**Ready for Production:** ✅ YES  
**Documentation:** ✅ COMPLETE

