# AI Arbitrage Engine

A production-capable, low-latency inventory-based spot arbitrage system between Binance and Bybit, built in Go.

## 🎯 Overview

This system automatically detects and executes profitable spot arbitrage opportunities between Binance and Bybit exchanges. It's designed for professional trading with robust risk controls, real-time monitoring, and comprehensive observability.

## 🏗️ Architecture

- **Exchange Adapters**: Binance and Bybit REST + WebSocket connectors
- **Market Data Manager**: Real-time L2 orderbook maintenance
- **Opportunity Detector**: Spread calculation and profit analysis
- **Execution Engine**: Concurrent two-leg trade execution
- **Risk Controller**: Balance validation, exposure limits, circuit breakers
- **Monitoring**: Prometheus metrics, Grafana dashboards
- **Database**: PostgreSQL for trade history and reconciliation

## 🚀 Quick Start

### Prerequisites

- Docker and Docker Compose
- Go 1.23+ (for development)
- Binance and Bybit API keys with trading permissions

### 1. Clone and Setup

```bash
git clone <repository-url>
cd ai-arbitrage
```

### 2. Configure Environment

```bash
cp env.example .env
# Edit .env with your API keys and configuration
```

### 3. Start the System

```bash
docker-compose up -d
```

### 4. Verify Installation

```bash
# Check health endpoint
curl http://localhost:8080/ping

# Check metrics
curl http://localhost:9090/metrics

# Access Grafana dashboard
open http://localhost:3000
# Login: admin/admin
```

## 📊 Monitoring

- **Health Check**: `http://localhost:8080/ping`
- **Metrics**: `http://localhost:9090/metrics`
- **Grafana**: `http://localhost:3000` (admin/admin)
- **Prometheus**: `http://localhost:9090`

## ⚙️ Configuration

The system uses `config.yaml` for configuration with environment variable overrides:

```yaml
trading:
  symbols: ["BTC/USDT", "ETH/USDT"]  # Or load from database (see CoinGecko integration)
  min_net_profit_pct: 0.2  # 0.2% minimum profit
  min_trade_value_usd: 100 # $100 minimum trade value

risk:
  max_exposure_per_asset: 0.1    # 10% max exposure
  stop_loss_threshold_pct: 0.2   # 0.2% stop loss
  circuit_breaker_errors: 5      # Errors before circuit breaker
```

### 🌐 CoinGecko Top 50 Integration (NEW!)

Automatically monitor the top 50 cryptocurrencies by market cap:

```bash
# Sync top 50 from CoinGecko
.\sync-coingecko.bat

# View pairs in database
psql -U arbitrage -d arbitrage_db -c "SELECT symbol, market_cap_rank FROM asset_pairs ORDER BY market_cap_rank LIMIT 10;"
```

See `COINGECKO_INTEGRATION_GUIDE.md` for details.

## 🔐 Security

- API keys stored as environment variables
- Non-root Docker containers
- Least-privilege API permissions (trading only, no withdrawals)
- Encrypted database connections

## 📈 Trading Strategy

### Core Philosophy
- **Latency over Spread**: Focus on execution speed rather than chasing small spreads
- **Target Net Spread**: ≥ 0.25% after fees and slippage
- **Execution Window**: 100-300ms soft atomic execution
- **Dynamic Sizing**: Calculate optimal trade size based on available balance and executable volume

### Risk Management
- Pre-trade balance validation (5× trade size buffer)
- Circuit breakers on consecutive failures
- Stop-loss on negative PnL (-0.2% rolling 1h)
- Position auto-rebalancing between exchanges

## 🛠️ Development

### Project Structure

```
/cmd/arb-engine          # Main application
/internal
  /adapters              # Exchange adapters
  /marketdata            # Orderbook management
  /detector              # Opportunity detection
  /execution             # Trade execution
  /risk                  # Risk management
  /storage               # Database layer
  /metrics               # Prometheus metrics
  /config                # Configuration
/pkg/common              # Shared types and utilities
/scripts                 # Docker and deployment scripts
```

### Building from Source

```bash
# Install dependencies
go mod download

# Build
go build -o arb-engine ./cmd/arb-engine

# Run tests
go test ./...

# Run with development config
ENV=development ./arb-engine
```

## 📋 Development Phases

- **Phase 1** ✅: Setup & Foundation (Go module, interfaces, logging, Docker)
- **Phase 2** ✅: Exchange Adapters (Binance & Bybit connectors)
- **Phase 3** ✅: Market Data & Detector (L2 books, spread calculation)
- **Phase 4** ✅: Execution & Risk Engine (Trade execution, risk controls)
- **Phase 5** ✅: Database & PnL (PostgreSQL, reconciliation, **CoinGecko top 50 integration**)
- **Phase 6** ⏳: Monitoring & Alerts (Grafana, notifications)
- **Phase 7** ⏳: QA & Testing (Unit tests, paper trading)

## 🔧 API Endpoints

- `GET /ping` - Health check
- `GET /metrics` - Prometheus metrics
- `GET /api/v1/opportunities` - Recent opportunities
- `GET /api/v1/trades` - Trade history
- `GET /api/v1/pnl` - Profit & Loss summary
- `POST /api/v1/risk/enable` - Enable/disable trading

## 📊 Key Metrics

- **Fill Rate**: ≥ 85% target
- **Median Latency**: ≤ 400ms target
- **Average Net Spread**: ≥ 0.22% target
- **Daily Drift**: ≤ 0.05 BTC target

## 🚨 Alerts

The system sends alerts for:
- Circuit breaker triggers
- Failed trades
- Balance mismatches
- Risk violations
- System errors

## 📝 Logs

Structured JSON logs with:
- Timestamp
- Level (DEBUG, INFO, WARN, ERROR)
- Component
- Message
- Context (order IDs, symbols, etc.)

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch (`feature/<component>`)
3. Make changes with tests
4. Submit a pull request

## 📄 License

Private - Internal use only

## 🆘 Support

For issues and questions:
1. Check the logs: `docker-compose logs arb-engine`
2. Verify configuration: `curl http://localhost:8080/ping`
3. Check metrics: `curl http://localhost:9090/metrics`

---

**⚠️ Disclaimer**: This software is for educational and internal use only. Trading cryptocurrencies involves significant risk. Use at your own risk and ensure compliance with local regulations.
