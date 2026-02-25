# 🧭 Project Assignment Plan — Spot Arbitrage (Binance ⇄ Bybit)
**Lead:** kah seng  
**Team Lead (PM):** ChatGPT  
**Language:** Golang  
**Start Date:** 2025-10-15  
**Duration:** ~8 weeks  
**Goal:** Build a production-capable, low-latency inventory-based spot arbitrage system between Binance and Bybit.

---

## 1. Team Roles & Assignments

| Role | Name / Team | Responsibilities |
|------|--------------|------------------|
| 🧩 **Core Engineer (Go)** | Dev-A | System skeleton, interfaces, orchestrator logic, concurrency model |
| 🌐 **Exchange Adapter Dev** | Dev-B | Implement Binance & Bybit adapters (REST + WS), unify schema |
| 📊 **Market Data Engineer** | Dev-C | L2 orderbook maintenance, delta merge, book validation |
| ⚙️ **Execution & Risk Engineer** | Dev-D | Execution Engine, Risk Controller, Position Manager |
| 💾 **DB & PnL Engineer** | Dev-E | PostgreSQL schema, persistence layer, reconciliation jobs |
| 📈 **Monitoring / DevOps** | Dev-F | Prometheus metrics, Grafana dashboards, Docker Compose setup |
| 🧪 **QA / Tester** | Dev-G | Unit, integration, paper-live, and sandbox testing |

---

## 2. Repo Structure

```
/cmd
  /arb-engine           → main orchestrator binary
/internal
  /adapters             → binance.go, bybit.go
  /marketdata           → orderbook.go, feed_manager.go
  /detector             → opportunity_detector.go
  /execution            → executor.go, hedge.go
  /risk                 → risk_controller.go
  /storage              → db.go, models.go
  /metrics              → prometheus.go
  /config               → config_loader.go
/pkg
  /common               → types.go, utils.go, logger.go
  /testutils            → mocks, sandbox connectors
/scripts
  /docker-compose.yml
  /ci
/tests
  /integration
```

---

## 3. Development Phases & Deliverables

### **Phase 1 — Setup & Foundation (Week 1–2)**
**Owner:** Dev-A + Dev-F  
- Initialize Go module (`go1.23+`)  
- Create repo skeleton & interfaces (`ExchangeAdapter`, `OrderbookEvent`, etc.)  
- Integrate logging (`zap` or `zerolog`)  
- Add Dockerfile + Compose with Postgres  
- Basic config via `viper` or `koanf`  

**Deliverables:**  
✅ Compilable skeleton with all interfaces  
✅ Health endpoint `/ping`  

---

### **Phase 2 — Exchange Adapters (Week 2–3)**
**Owner:** Dev-B  
- Implement **Binance Spot** REST + WS adapter  
- Implement **Bybit Spot** REST + WS adapter  
- Normalize to internal event structs  
- Handle rate limits, retries, and auth  

**Best Packages:**  
- `github.com/adshao/go-binance/v2` (ref only)  
- `github.com/frankrap/bybit-api` (ref only)  
- Custom WS client using `gorilla/websocket` for performance  

**Deliverables:**  
✅ Live orderbook stream and balance retrieval  
✅ Verified end-to-end adapter test  

---

### **Phase 3 — Market Data & Detector (Week 3–4)**
**Owner:** Dev-C  
- Maintain in-memory L2 books (depth=20)  
- Implement diff merge, sequence validation, resync on mismatch  
- Build Opportunity Detector:
  - Compare top-of-book prices  
  - Compute executable volume  
  - Calculate net profit with fees  
- Emit `ArbOpportunity` events over channel  

**Deliverables:**  
✅ Real-time spreads logged every second  
✅ Configurable thresholds in YAML  

---

### **Phase 4 — Execution & Risk Engine (Week 4–5)**
**Owner:** Dev-D  
- Implement concurrent two-leg execution with context timeout  
- Add latency tracking (ns timestamps)  
- Implement risk checks:
  - balance validation  
  - exposure limit  
  - stop-loss / circuit breakers  
- Partial-fill hedging  

**Deliverables:**  
✅ IOC limit orders placed on both exchanges  
✅ Hedging logic triggered correctly  

---

### **Phase 5 — DB, Accounting & Reconciliation (Week 5–6)**
**Owner:** Dev-E  
- Define Postgres schema (`orders`, `trades`, `balances_snapshot`, **`asset_pairs`**, **`exchange_configs`**)  
- Implement GORM or `pgx` layer  
- Reconciliation job: query open orders & resync status  
- Compute realized PnL  
- **CoinGecko Integration**: Fetch top 50 market cap cryptocurrencies and populate `asset_pairs` table
- **Dynamic Configuration**: Load trading pairs and exchange settings from database
- **Configuration API**: Endpoints for managing pairs and exchange settings

**Deliverables:**  
✅ PnL JSON API  
✅ Periodic reconciliation with alert on mismatch  
✅ **Asset pair management system with CoinGecko sync**  
✅ **Exchange configuration management with encrypted credentials**  
✅ **Configuration API endpoints**  

---

### **Phase 6 — Monitoring, Alerts & Dashboard (Week 6–7)**
**Owner:** Dev-F  
- Integrate Prometheus metrics  
- Grafana dashboard templates  
- Telegram alert bot for circuit breaker or failed trade  
- Health & performance endpoints  

**Deliverables:**  
✅ Grafana dashboard  
✅ Alert demo with test webhook  

---

### **Phase 7 — QA, Sandbox, and Paper-Live (Week 7–8)**
**Owner:** Dev-G  
- Unit + integration test coverage ≥ 70%  
- Backtest using Binance/Bybit testnet data  
- Paper-live dry run (no orders)  
- Final system validation checklist  

**Deliverables:**  
✅ QA report  
✅ Ready-for-production tag `v1.0.0-rc1`  

---

## 4. Tooling & Dependencies

| Area | Library / Tool | Purpose |
|------|----------------|----------|
| HTTP / WS | `net/http`, `gorilla/websocket` | Low-latency I/O |
| Logging | `uber-go/zap` | Structured logs |
| Config | `koanf` or `viper` | Config loader |
| DB | `pgx/v5` | PostgreSQL driver |
| Concurrency | native Go + `errgroup` | Parallel safe execution |
| Metrics | `prometheus/client_golang` | Metrics export |
| Testing | `stretchr/testify` | Unit testing |
| Deployment | Docker, GitHub Actions | CI/CD |

---

## 5. CI/CD Workflow

**GitHub Actions Pipeline:**
1. Lint (`golangci-lint run`)
2. Unit tests (`go test ./...`)
3. Build docker images
4. Deploy to staging on successful build
5. Manual approval → production

---

## 6. Milestones Summary

| Week | Milestone | Owner | Deliverable |
|------|------------|--------|-------------|
| 1–2 | Core Skeleton | Dev-A/F | Basic Go project + config |
| 2–3 | Exchange Adapters | Dev-B | Binance/Bybit connectors |
| 3–4 | Market Data + Detector | Dev-C | Spread calculation live |
| 4–5 | Execution + Risk | Dev-D | End-to-end trade flow |
| 5–6 | DB + PnL | Dev-E | Storage & reconciliation |
| 6–7 | Monitoring | Dev-F | Prometheus + Grafana |
| 7–8 | QA / Paper-Live | Dev-G | Final validation |

---

## 7. Final Deliverable

- Production-ready `arb-engine` binary (Dockerized)
- Config templates (`config.yaml`)
- Grafana dashboard JSON
- CI/CD pipeline
- README & deployment guide

---

**Next Action:**  
- [ ] Team to clone repo and initialize Go module  
- [ ] Create branch naming convention `feature/<component>`  
- [ ] Kickoff meeting: 2025-10-16  

---

_Authored by ChatGPT (Team Lead) — on behalf of kah seng (Project Owner)_
