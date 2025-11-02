package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	// Arbitrage opportunities metrics
	ArbOpportunitiesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "arb_opportunities_total",
			Help: "Total number of arbitrage opportunities detected",
		},
		[]string{"symbol", "direction"},
	)

	ArbOpportunitiesProfitable = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "arb_opportunities_profitable_total",
			Help: "Total number of profitable arbitrage opportunities",
		},
		[]string{"symbol", "direction"},
	)

	// Execution metrics
	ArbTradesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "arb_trades_total",
			Help: "Total number of arbitrage trades executed",
		},
		[]string{"symbol", "result"},
	)

	ArbTradesSuccess = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "arb_trades_success_total",
			Help: "Total number of successful arbitrage trades",
		},
		[]string{"symbol"},
	)

	ArbTradesFailed = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "arb_trades_failed_total",
			Help: "Total number of failed arbitrage trades",
		},
		[]string{"symbol", "reason"},
	)

	// PnL metrics
	ArbNetPnL = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "arb_net_pnl_usd",
			Help: "Net profit and loss in USD",
		},
		[]string{"symbol"},
	)

	ArbNetPnLPct = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "arb_net_pnl_percent",
			Help: "Net profit and loss as percentage",
		},
		[]string{"symbol"},
	)

	// Latency metrics
	ExchangeLatencyMs = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "exchange_latency_ms",
			Help:    "Exchange API latency in milliseconds",
			Buckets: prometheus.ExponentialBuckets(1, 2, 15), // 1ms to 16s
		},
		[]string{"exchange", "operation"},
	)

	ExecutionLatencyMs = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "execution_latency_ms",
			Help:    "Trade execution latency in milliseconds",
			Buckets: prometheus.ExponentialBuckets(10, 2, 12), // 10ms to 40s
		},
		[]string{"symbol"},
	)

	// Order fill rate metrics
	OrderFillRate = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "order_fill_rate",
			Help: "Order fill rate per exchange",
		},
		[]string{"exchange", "symbol"},
	)

	// Balance metrics
	BalanceAmount = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "balance_amount",
			Help: "Account balance by exchange and asset",
		},
		[]string{"exchange", "asset"},
	)

	// Risk metrics
	RiskViolations = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "risk_violations_total",
			Help: "Total number of risk violations",
		},
		[]string{"type"},
	)

	CircuitBreakerActive = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "circuit_breaker_active",
			Help: "Circuit breaker status (1=active, 0=inactive)",
		},
		[]string{"exchange"},
	)

	// System metrics
	SystemUptime = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "system_uptime_seconds",
			Help: "System uptime in seconds",
		},
	)

	ActiveConnections = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "active_connections",
			Help: "Number of active connections",
		},
		[]string{"type"},
	)
)

var startTime = time.Now()

// Init initializes the metrics system
func Init() {
	// Start uptime counter
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			SystemUptime.Set(time.Since(startTime).Seconds())
		}
	}()
}

// Handler returns the Prometheus metrics handler
func Handler() http.Handler {
	return promhttp.Handler()
}

// RecordOpportunity records a detected arbitrage opportunity
func RecordOpportunity(symbol, direction string, isProfitable bool) {
	ArbOpportunitiesTotal.WithLabelValues(symbol, direction).Inc()
	if isProfitable {
		ArbOpportunitiesProfitable.WithLabelValues(symbol, direction).Inc()
	}
}

// RecordTrade records a trade execution
func RecordTrade(symbol, result string) {
	ArbTradesTotal.WithLabelValues(symbol, result).Inc()

	switch result {
	case "success":
		ArbTradesSuccess.WithLabelValues(symbol).Inc()
	case "failed":
		ArbTradesFailed.WithLabelValues(symbol, "execution_error").Inc()
	case "partial":
		ArbTradesFailed.WithLabelValues(symbol, "partial_fill").Inc()
	}
}

// RecordPnL records profit and loss
func RecordPnL(symbol string, pnlUSD, pnlPct float64) {
	ArbNetPnL.WithLabelValues(symbol).Set(pnlUSD)
	ArbNetPnLPct.WithLabelValues(symbol).Set(pnlPct)
}

// RecordLatency records exchange latency
func RecordLatency(exchange, operation string, latencyMs float64) {
	ExchangeLatencyMs.WithLabelValues(exchange, operation).Observe(latencyMs)
}

// RecordExecutionLatency records trade execution latency
func RecordExecutionLatency(symbol string, latencyMs float64) {
	ExecutionLatencyMs.WithLabelValues(symbol).Observe(latencyMs)
}

// RecordFillRate records order fill rate
func RecordFillRate(exchange, symbol string, rate float64) {
	OrderFillRate.WithLabelValues(exchange, symbol).Set(rate)
}

// RecordBalance records account balance
func RecordBalance(exchange, asset string, amount float64) {
	BalanceAmount.WithLabelValues(exchange, asset).Set(amount)
}

// RecordRiskViolation records a risk violation
func RecordRiskViolation(violationType string) {
	RiskViolations.WithLabelValues(violationType).Inc()
}

// SetCircuitBreaker sets circuit breaker status
func SetCircuitBreaker(exchange string, active bool) {
	value := 0.0
	if active {
		value = 1.0
	}
	CircuitBreakerActive.WithLabelValues(exchange).Set(value)
}

// SetActiveConnections sets the number of active connections
func SetActiveConnections(connType string, count int) {
	ActiveConnections.WithLabelValues(connType).Set(float64(count))
}
