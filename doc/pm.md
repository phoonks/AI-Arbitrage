# Spot Arbitrage Technical Specification

**Project:** Automated Spot Arbitrage — Binance ⇄ Bybit

**Author / PM:** ChatGPT (acting as Project Manager)

**Date:** 2025-10-13

---

## 1. Executive summary

This document defines a production-capable automated **spot arbitrage system** for internal use between **Binance** and **Bybit**. The system is built primarily in **Golang** and is designed to automatically detect and execute cross-exchange arbitrage opportunities (buy on the cheaper exchange, sell on the pricier one) using pre-funded accounts on both exchanges. No transfer of funds per trade is assumed.

Primary goals:
- Automatic detection and execution of profitable spot arbitrage opportunities.
- Strong risk controls: pre-trade checks, partial-fill handling, circuit-breakers.
- Observability and auditability: metrics, logs, dashboards, and persistent trade records.
- Security: safe storage of API keys, least-privilege keys (trading only), hardened deployment.

---

## 2. Assumptions & constraints

- Exchanges: **Binance (spot)** and **Bybit (spot)**.
- Strategy: pure **inventory arbitrage** (both exchanges hold pre-funded balances). No per-trade cross-exchange transfers.
- Assets: **Dynamic asset pairs from database** - Top 50 market cap cryptocurrencies from CoinGecko (e.g., BTC/USDT, ETH/USDT, SOL/USDT, etc.). System automatically monitors all enabled pairs.
- **Configuration Storage**: All asset pairs and exchange settings stored in PostgreSQL database for dynamic management without code changes.
- Language/Stack: **Golang** primary. Small helper services (Python) allowed for backtesting, if needed.
- Deployment: Dockerized services, running on internal VPS / private cloud. CI using GitHub Actions (optional).
- Legal/regulatory compliance is the user's responsibility; system provides logs for reporting.

---

## 3. High-level system architecture

**Components (logical):**
1. **Exchange Adapters** (Binance, Bybit)
2. **Market Data Manager** (in-memory L2 books)
3. **Opportunity Detector** (spread + executable volume calculator)
4. **Execution Engine** (simultaneous two-leg executor)
5. **Risk Controller & Position Manager**
6. **Order Manager / Reconciler**
7. **Accounting & PnL** (Postgres)
8. **Dashboard & Alerts** (Web UI + Telegram/Slack)
9. **Metrics & Monitoring** (Prometheus + Grafana)
10. **Ops / Secret Store** (Vault / KMS)


A simple flow:

Client/UI ↔ API/Auth ↔ Core Orchestrator (Golang) ↔ Exchange Adapters ↔ Exchanges

All persisted state (orders, trades, configs) stored in PostgreSQL. Metrics exported to Prometheus.

---

## 4. Component specifications

---

### 🧭 Core Trading Philosophy (Trader Integration)

- **Latency over Spread**: Arbitrage success is determined by latency, not by chasing 0.1% spreads. Always measure end-to-end latency (orderbook update → trade confirmation).
- **Target Net Spread**: Aim for ≥ **0.25%** after accounting for fees, slippage, and latency.
- **Focus Pairs**: Begin with BTC/USDT and ETH/USDT only; optimize execution and fill consistency before expanding.
- **Execution Window**: “Soft atomic” execution within **100–300ms**; reject any trade if RTT > 800ms.
- **Dynamic Order Sizing**: Calculate trade quantity using:
  ```
  max_trade_qty = min(available_balance * balance_pct_limit, executable_volume)
  ```
  Iterate incremental sizes (0.1 BTC, 0.2 BTC, etc.) and trade only the profitable volume after fee checks.


### 4.1 Exchange Adapter (per exchange)

**Responsibilities:**
- Maintain WebSocket subscriptions: L2 orderbook deltas, trade feed, and user stream (order updates & fills).
- Provide REST endpoints for snapshots, balances, order placement, cancellation, and query.
- Handle rate limits, retries, and error classification.
- Surface standardized events to core engine.

**Interface (Go)**
```go
type ExchangeAdapter interface {
  SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- OrderbookEvent) error
  GetSnapshot(ctx context.Context, symbol string) (OrderbookSnapshot, error)
  PlaceOrder(ctx context.Context, ord Order) (OrderResponse, error)
  CancelOrder(ctx context.Context, id string) error
  GetBalance(ctx context.Context) (map[string]Balance, error)
  SubscribeUserStream(ctx context.Context, ch chan<- UserEvent) error
}
```

**Important behaviors:**
- Enforce idempotency keys when placing orders.
- Expose configuration for using IOC limit orders vs market.
- Convert exchange-specific fees and response fields to normalized internal schema.

### 4.2 Market Data Manager

**Responsibilities:**
- Maintain in-memory L2 books for each symbol & exchange (depth configurable, default: 20 levels).
- Apply incremental deltas from WebSocket and resync with REST snapshots on sequence errors.
- Provide ordered, timestamped book views on request.
- Emit "book snapshot" and "book diff" events for the detector.

**Data model:**
- `Orderbook` { bids: [price, qty], asks: [price, qty], lastUpdateID, sourceTimestamp }

### 4.3 Opportunity Detector

**Responsibilities:**
- Consume live L2 books from both exchanges.
- Compute candidate opportunities in both directions (Binance→Bybit, Bybit→Binance).
- For each candidate, compute:
  - Executable volume (walk L2 to estimate how much volume can be matched at top levels)
  - Net expected profit after fees and estimated slippage
  - Confidence metrics (latency, fill probability estimate)
- Emit candidate `ArbOpportunity` events to the Execution Engine if they meet thresholds.

**Profit formula (per unit):**
```
net_per_unit = sell_price * (1 - fee_sell) - buy_price * (1 + fee_buy)
net_profit = net_per_unit * executable_volume
```

**Thresholds (configurable):**
- `min_net_profit_pct` (default 0.2%)
- `min_trade_value` (default $100)
- `max_pct_of_balance_per_trade` (default 1%)

### 4.4 Execution Engine

**Trader Enhancements:**  
- **Primary Mode:** LIMIT_IOC on both sides for simultaneous execution.  
- **Fallback:** If buy leg partially fills → immediately hedge remainder on sell exchange at market. Avoids naked exposure.  
- **Latency Alignment:** Pre-warm WebSocket and REST sessions. Use goroutines pinned to CPU cores for symmetric dispatch.  
- **Execution Timing:** Execute both sides within 100–300ms. Tag every request with nanosecond timestamps to track latency. Reject stale trades with RTT > 800ms.


**Responsibilities:**
- Execute two-leg trades near-simultaneously:
  1. Place buy order on cheaper exchange.
  2. Place sell order on pricier exchange.
- Prefer `LIMIT IOC` orders sized to `executable_volume` at the relevant book price. Optionally support market orders.
- Implement order placement concurrency with ordered logging of order ids.
- Handle partial fills, cancellations, and hedging per the Risk policy.

**Execution steps:**
1. Validate pre-trade: balances, position limits, single-trade exposure.
2. Place both orders concurrently with timestamped requests.
3. Monitor fills via user-stream and REST as fallback.
4. On complete success: mark trade as completed and compute PnL.
5. On partial/failed: perform configured unwind/hedge (see Risk Controller).

**Idempotency:**
- Each attempt has an `execution_id`. Orders include `clientOrderId` using this ID for cross-checks.

### 4.5 Risk Controller & Position Manager

**Trader Enhancements:**  
- **Pre-Trade Rules:**  
  - Balance per asset ≥ 5× trade size buffer.  
  - Drop any signals older than 100ms.  
  - Prevent back-to-back same-direction trades if last 3 trades had negative PnL (avoid chasing).  
- **During-Trade:**  
  - Circuit-breaker: disable trading on an exchange for 2 minutes if 3 consecutive hedges fail or remain unfilled.  
  - Stop-loss: if 1-hour rolling PnL < -0.2%, halt auto-trading temporarily.  
- **Position Hedging:**  
  - Auto-rebalance asset distribution (e.g., maintain 50/50 BTC between Binance & Bybit).  
  - Trigger internal neutralizing trades when imbalance exceeds thresholds (e.g., 70/30).  


**Pre-trade checks:**
- Verify available balance in buy currency (quote) and sell quantity in sell currency.
- Ensure trade size ≤ `max_pct_of_balance_per_trade`.
- Ensure no outstanding exposure exceeds `max_exposure_per_asset`.

**Partial-fill strategy (configurable policy):**
- `conservative`: if either leg not filled → immediately hedge remaining exposure with market order (accept slippage).
- `balanced`: retry limited times at adjusted price within `max_slippage` window, then hedge.
- `aggressive`: allow unmatched exposure up to a cap, hoping to re-match later.

**Circuit-breakers:**
- Disable trading for an exchange on repeated critical errors (e.g., 5 consecutive 5xx errors).
- Global stop: if net PnL drops below `stop_loss_threshold` in a rolling window.

### 4.6 Order Manager / Reconciler

**Responsibilities:**
- Persist order placement attempts, exchange responses, fills and statuses to DB.
- Periodic reconciliation: request order status for any `OPEN` orders each X seconds and reconcile differences.
- Emit alerts when reconciliation mismatches are detected.

### 4.7 Accounting & PnL

**DB:** PostgreSQL

**Tables (minimal):**
- `orders` (order_id, client_order_id, exchange, symbol, side, price, qty, status, created_at, updated_at)
- `trades` (trade_id, buy_order_id, sell_order_id, symbol, qty, avg_buy_price, avg_sell_price, fees, net_pnl, created_at)
- `balances_snapshot` (exchange, asset, available, locked, timestamp)
- **`asset_pairs`** (id, symbol, base_asset, quote_asset, enabled, min_trade_value, coingecko_id, market_cap_rank, last_updated)
- **`exchange_configs`** (id, exchange_name, enabled, api_key_encrypted, secret_key_encrypted, base_url, ws_url, fee_rate, testnet, config_json, last_updated)

**Calculations:**
- Realized PnL per completed two-leg trade.
- Unwound/hedge PnL separately marked as "cost" for the trade.

---

## 5. Data models & API contracts

### Event models (JSON)

**OrderbookEvent**
```json
{
  "exchange": "binance",
  "symbol": "BTC/USDT",
  "bids": [[price, qty], ...],
  "asks": [[price, qty], ...],
  "timestamp": 1690000000000
}
```

**ArbOpportunity**
```json
{
  "id": "exec-20251013-0001",
  "symbol": "BTC/USDT",
  "direction": "BINANCE_BUY_BYBIT_SELL",
  "buy": {"exchange":"binance","price":...,"executable_qty":...},
  "sell": {"exchange":"bybit","price":...,"executable_qty":...},
  "estimated_net_profit": 12.34,
  "estimated_net_profit_pct": 0.22,
  "created_at": 1690000000000
}
```

**ExecutionRequest**
```json
{
  "execution_id": "exec-20251013-0001",
  "opportunity_id": "...",
  "symbol": "BTC/USDT",
  "buy_order": {"exchange":"binance","side":"BUY","price":...,"qty":...,"type":"LIMIT_IOC"},
  "sell_order": {"exchange":"bybit","side":"SELL","price":...,"qty":...,"type":"LIMIT_IOC"}
}
```

---

## 6. Configuration & tuning parameters

**Global config (example)**
- `min_net_profit_pct`: 0.20
- `min_trade_value_usd`: 100
- `max_pct_of_balance_per_trade`: 0.01
- `order_type`: `LIMIT_IOC` (default)
- `max_concurrent_trades`: 4
- `book_depth_levels`: 20
- `reconcile_interval_seconds`: 5
- `user_stream_timeout_seconds`: 10
- `circuit_breaker_errors`: 5

**Fees & exchange specifics**
- Maintain per-exchange fee table (taker/maker) per API account level; used for profit calc.

---

## 7. Failure modes & handling

1. **Partial fill on one leg**
   - Action: apply configured partial-fill policy (immediate hedge or retry). Log and mark trade as "non-ideal" with cost recorded.

2. **Orderbook desync / websocket drop**
   - Action: pause trading for that symbol on that exchange, resync snapshot, resume if consistent.

3. **Exchange API rate-limit (429)**
   - Action: exponential backoff; if persists, pause trading and alert.

4. **High latency / stale data**
   - Action: drop opportunities older than `max_book_latency_ms` (configurable) and alert.

5. **Market moves during execution (slippage)**
   - Action: prefer IOC limits to avoid hanging orders. If slippage causes negative net profit, trigger unwind and record loss.

6. **Funds insufficient / balance mismatch**
   - Action: skip trade and alert. Optionally auto-adjust trade size if still profitable under smaller size.

7. **System crash / container restart**
   - Action: persistent DB stores all in-flight orders & states; on restart, reconcile with exchanges via REST.

---

## 8. Testing strategy

1. **Unit tests**: adapters, book merge, profit calc, risk-check functions.
2. **Integration tests (sandbox)**: Binance & Bybit testnets (where available) to exercise end-to-end flow.
3. **Replay/backtest**: replay historical L2 snapshots to measure strategy PnL and fill rates.
4. **Paper-live**: connect to live WS, compute signals but do not place orders — validate latencies and signals.
5. **Staged rollout**: small capital, conservative settings; increase size gradually.

---

## 9. Observability & dashboards

**Trader-Level Metrics:**  
- Per-leg latency histogram (p50, p95)  
- Fill success ratio (fills/orders)  
- Effective spread captured (actual net %)  
- Inventory imbalance (e.g., BTC_binance - BTC_bybit)  

**Performance KPIs:**  
| Metric | Target |
|---------|---------|
| Fill rate | ≥ 85% |
| Median latency | ≤ 400ms |
| Avg net spread | ≥ 0.22% |
| Daily drift (BTC diff) | ≤ 0.05 BTC |


**Metrics (Prometheus)** examples:
- `arb_opportunities_total` (labels: symbol, direction)
- `arb_trades_total` (labels: result:success/fail/partial)
- `arb_net_pnl` (gauge)
- `exchange_latency_ms` (per exchange)
- `order_fill_rate` (per exchange)

**Alerting examples:**
- Circuit-breaker triggered
- Reconciliation mismatch > N
- Negative net PnL beyond threshold in rolling 1h window

**Grafana panels:** opportunities timeline, real-time PnL, balance snapshots, per-exchange latencies, open orders table.

---

## 10. Security

- Use API keys with **trading only**, withdrawals disabled.
- Store secrets in Vault or cloud KMS; never commit keys to Git.
- Limit server network access, firewall, restrict SSH keys.
- Audit logs and store immutable trade logs for at least X months.
- Rotate API keys periodically.

---

## 11. Deployment & Ops

**Containers:** Docker images for core services (engine, adapters, web UI).
**Orchestration:** Docker Compose for small setups; Kubernetes for scale.
**CI/CD:** Build images in GitHub Actions, run unit tests, deploy to staging then prod.
**Runbook commands:** start/stop services, emergency stop toggles, how to disable trading quickly.

---

## 12. Deliverables & timeline (example)

**Week 0–1:** Finalize spec & config; exchange account setup and API keys prepared.
**Week 1–2:** Core engine skeleton, exchange adapters, in-memory orderbook.
**Week 2–4:** Opportunity detector & execution engine; basic DB persistence.
**Week 4–5:** Risk controller, reconciliation, and PnL.
**Week 5–7:** Testing: unit, backtest, sandbox testnets.
**Week 7–8:** Staged live rollout with low capital, monitoring, tuning.

Estimates are illustrative and can be tightened once you choose scope (number of pairs, monitoring depth, high-availability requirements).

---

## 13. Dynamic Configuration Management

### Asset Pair Management
- **Database-Driven**: All trading pairs stored in `asset_pairs` table
- **CoinGecko Integration**: Automatic sync of top 50 market cap cryptocurrencies
- **Dynamic Updates**: Add/remove pairs without restarting the engine
- **Pair Filtering**: Enable/disable specific pairs based on liquidity, volatility, or performance

### Exchange Configuration Management
- **Database-Driven**: Exchange settings stored in `exchange_configs` table
- **Encrypted Credentials**: API keys encrypted at rest using AES-256
- **Hot Reload**: Configuration changes applied without service restart
- **Multi-Exchange Support**: Easy addition of new exchanges (Kraken, OKX, etc.)

### CoinGecko Integration
- **Top 50 Sync**: Periodic fetch of top 50 cryptocurrencies by market cap
- **Metadata Enrichment**: Store market cap rank, CoinGecko ID for reference
- **Automatic Pair Creation**: Generate trading pairs (e.g., BTC/USDT, ETH/USDT) for all top assets
- **Update Frequency**: Daily sync to capture market cap changes

### Configuration API Endpoints
- `GET /api/v1/config/pairs` - List all asset pairs
- `POST /api/v1/config/pairs` - Add new asset pair
- `PUT /api/v1/config/pairs/:id` - Update pair settings
- `DELETE /api/v1/config/pairs/:id` - Disable pair
- `GET /api/v1/config/exchanges` - List exchange configurations
- `PUT /api/v1/config/exchanges/:id` - Update exchange settings
- `POST /api/v1/config/sync-coingecko` - Trigger CoinGecko sync

---

## 14. Next actions (pick any)

- I can generate the **Golang starter repo skeleton** (interfaces, key components) next.
- Or I can produce the **Execution Strategy + Risk Policy** doc.
- Or we can proceed to **Test Plan** and sample backtest scripts.

Tell me which artifact you want next and I will produce it immediately.

---

## Appendix A — Quick glossary

- **IOC**: Immediate-Or-Cancel — a limit order that executes immediately for available quantity, canceling any remainder.
- **L2**: Level-2 orderbook — aggregated top N price levels with quantity.
- **Maker/Taker fees**: fees charged by exchange depending on whether the order adds liquidity (maker) or removes it (taker).
- **Idempotency**: property that repeated identical requests result in a single execution; implemented via clientOrderId.



---

*End of Technical Specification*



---

## 🧠 Trader Integration Summary

This system now incorporates professional arbitrage trader strategies including:

- Real-time latency tracking and adaptive spread targeting.
- Dynamic order sizing with incremental profit validation.
- Immediate hedge fallback for partial fills.
- Circuit-breaker and PnL-based trading suspension for safety.
- Position auto-rebalancing between exchanges.
- Advanced metrics and KPIs for trading desk-grade monitoring.

**Future Enhancements:**
- Adaptive fee/slippage models via historical fills.
- Liquidity-score weighting for spread confidence.
- Spread decay analysis to measure opportunity persistence.
- Co-located VPS deployments near Binance/Bybit (SG/HK).
- UDP message bus for faster internal updates.
- Multi-pair concurrency engine with Sharpe-ratio tracking via backtesting.
