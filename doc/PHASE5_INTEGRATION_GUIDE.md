# Phase 5 Integration Guide

This guide explains how Phase 5 (Database & PnL) has been integrated into the AI Arbitrage engine.

## What Was Done

### 1. Database Layer Implementation
Created a complete PostgreSQL database layer with:
- Connection pooling and health checks
- Repository pattern for Orders, Trades, and Balance Snapshots
- Automatic reconciliation service
- Background tasks for balance tracking and data cleanup

### 2. Main Application Integration
The database layer is now fully integrated into `cmd/arb-engine/main.go`:

**Initialization** (lines 129-165):
```go
// Initialize Storage Manager (Phase 5)
storageManager, err := storage.NewManager(storageConfig, adapterMap, logger)
if err != nil {
    logger.Warn("Failed to initialize storage manager (continuing without database)", zap.Error(err))
    storageManager = nil
} else {
    if err := storageManager.Start(ctx, storageConfig); err != nil {
        logger.Warn("Failed to start storage manager", zap.Error(err))
        storageManager = nil
    } else {
        logger.Info("Storage Manager started successfully")
    }
}
```

**Trade Persistence** (lines 428-462):
After a trade is executed successfully, the system:
1. Persists the buy order with exchange context
2. Persists the sell order with exchange context
3. Persists the trade record with PnL calculation

**Graceful Shutdown** (lines 285-291):
```go
// Stop Storage Manager
if storageManager != nil {
    logger.Info("Stopping Storage Manager")
    if err := storageManager.Stop(); err != nil {
        logger.Error("Failed to stop storage manager", zap.Error(err))
    }
}
```

## Key Features

### 1. Graceful Degradation
The system continues to operate even if the database is unavailable:
- If database connection fails at startup, warning is logged
- Trading continues without persistence
- No crashes or service interruptions

### 2. Automatic Persistence
When database is available, all trading activity is automatically saved:
- Every order (buy and sell)
- Every completed trade
- Periodic balance snapshots
- PnL calculations

### 3. Background Services
Three automatic background tasks run continuously:

**Reconciliation** (every 30 seconds):
- Fetches open orders from database
- Queries exchanges for current status
- Updates database with latest information

**Balance Snapshots** (every 30 seconds):
- Captures current balances from all exchanges
- Stores snapshots for historical tracking

**Data Cleanup** (daily):
- Removes old balance snapshots
- Enforces 30-day retention policy

## Database Schema

The PostgreSQL schema is defined in `scripts/init-db.sql` with:
- `orders` table: Individual order tracking
- `trades` table: Completed arbitrage trades
- `balances_snapshot` table: Historical balance data
- `arbitrage_opportunities` table: Detected opportunities
- `risk_violations` table: Risk management events
- `system_metrics` table: Performance metrics

## Configuration

Database configuration in `config.yaml`:
```yaml
database:
  host: localhost
  port: 5432
  user: arbitrage
  password: ${DB_PASSWORD}
  database: arbitrage_db
  ssl_mode: disable
  max_conns: 25
  min_conns: 5
  max_conn_life: 3600
  reconcile_interval: 30
```

## How to Use

### Running with Database

**Option 1: Docker Compose (Recommended)**
```bash
# Start PostgreSQL
docker compose up -d postgres

# Verify database is running
docker compose ps

# Run the engine
./arb-engine.exe
```

**Option 2: Native PostgreSQL**
```bash
# Initialize database
psql -U postgres -f scripts/init-db.sql

# Set password
$env:DB_PASSWORD="your_password"

# Run the engine
./arb-engine.exe
```

### Running without Database

The engine will automatically detect if the database is unavailable and continue operating without persistence:

```bash
# Just run the engine (database connection will fail gracefully)
./arb-engine.exe
```

You'll see a warning in the logs:
```
WARN	Failed to initialize storage manager (continuing without database)
```

But the engine will continue to:
- Detect arbitrage opportunities
- Execute trades
- Manage risk
- Log all activity to console

## PnL Reporting

When the database is enabled, you can query PnL data:

### Via Persistence Service
```go
// Get PnL summary for last 24 hours
summary, err := storageManager.GetPersistence().GetTradingStats(ctx, 24)

// Get daily PnL for last 30 days
dailyPnL, err := storageManager.GetPersistence().GetDailyPnL(ctx, 30)

// Get recent trades
trades, err := storageManager.GetPersistence().GetRecentTrades(ctx, 100)
```

### PnL Summary Includes
- Total trades executed
- Successful trades count
- Failed trades count
- Win rate (%)
- Total net PnL
- Average PnL per trade
- Total fees paid

### Daily PnL Includes
- Date
- Number of trades
- Total PnL for that day
- Average PnL per trade

## Testing

All storage components have been tested:

```bash
# Run storage tests
go test ./internal/storage/... -v

# Run all tests
go test ./... -v
```

Test coverage includes:
- Unit tests for all models (13 tests)
- Repository initialization tests
- PnL calculation tests
- Configuration validation tests
- Benchmark tests for performance

## Verification Steps

To verify Phase 5 is working correctly:

1. **Build the application**
   ```bash
   go build -o arb-engine.exe ./cmd/arb-engine
   ```

2. **Start PostgreSQL** (if using database)
   ```bash
   docker compose up -d postgres
   ```

3. **Run the engine**
   ```bash
   ./arb-engine.exe
   ```

4. **Check logs for**:
   - `Storage Manager started successfully` - Database connected
   - OR `Failed to initialize storage manager (continuing without database)` - Running without DB

5. **Watch for persistence logs** (when trades execute):
   - `Execution completed successfully`
   - Order and trade persistence happens automatically in background

## Troubleshooting

### Database Connection Fails
- **Symptom**: `Failed to initialize storage manager`
- **Solution**: 
  - Check PostgreSQL is running: `docker compose ps`
  - Verify credentials in config.yaml
  - Check network connectivity to database host

### Orders Not Persisting
- **Symptom**: Trades execute but no database records
- **Solution**:
  - Check logs for persistence errors
  - Verify database schema is initialized
  - Check database user permissions

### Reconciliation Errors
- **Symptom**: Repeated reconciliation errors in logs
- **Solution**:
  - Check exchange API connectivity
  - Verify API keys have permission to query orders
  - Increase reconciliation interval if rate-limited

## Performance Notes

- Database operations are non-blocking (use timeouts)
- Persistence failures don't stop trade execution
- Connection pool handles concurrent operations
- Background tasks run on separate goroutines

## Next Steps

Phase 6 will add:
- Grafana dashboards for PnL visualization
- Real-time metrics export
- Alert notifications
- Performance monitoring

---

**Phase 5 Integration: COMPLETE ✅**

