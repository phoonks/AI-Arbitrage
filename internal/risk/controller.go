package risk

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

// Config holds configuration for the risk controller
type Config struct {
	MaxExposurePerAsset  float64       `json:"maxExposurePerAsset"`  // Maximum exposure per asset (as percentage)
	StopLossThresholdPct float64       `json:"stopLossThresholdPct"` // Stop loss threshold percentage (-0.2% = -0.002)
	StopLossWindowHours  float64       `json:"stopLossWindowHours"`  // Rolling window for PnL calculation (default 1 hour)
	CircuitBreakerErrors int           `json:"circuitBreakerErrors"` // Number of errors before circuit breaker
	CircuitBreakerWindow time.Duration `json:"circuitBreakerWindow"` // Circuit breaker window
	PartialFillPolicy    string        `json:"partialFillPolicy"`    // conservative, balanced, aggressive
	MaxSlippagePct       float64       `json:"maxSlippagePct"`       // Maximum acceptable slippage
	BalanceBufferPct     float64       `json:"balanceBufferPct"`     // Balance buffer percentage
	PositionRebalancePct float64       `json:"positionRebalancePct"` // Position rebalance threshold
	MinTradeValueUSD     float64       `json:"minTradeValueUSD"`     // Minimum trade value in USD
	MaxTradeValueUSD     float64       `json:"maxTradeValueUSD"`     // Maximum trade value in USD
	MaxConsecutiveLosses int           `json:"maxConsecutiveLosses"` // Max consecutive losing trades (default 3)
}

// RiskControllerImpl implements the RiskController interface
type RiskControllerImpl struct {
	config              Config
	adapters            map[common.Exchange]adapters.ExchangeAdapter
	logger              *zap.Logger
	errorCounts         map[common.Exchange]int
	lastErrorTimes      map[common.Exchange]time.Time
	circuitBreakers     map[common.Exchange]bool
	mu                  sync.RWMutex
	balances            map[common.Exchange]map[string]float64 // exchange -> asset -> balance
	lastBalanceUpdate   map[common.Exchange]time.Time
	tradeHistory        []common.TradeRecord // Rolling window of trades for PnL tracking
	consecutiveLosses   int                  // Track consecutive losing trades
	tradingHalted       bool                 // Global trading halt flag
	lastDirectionTraded string               // Track last trade direction
}

// NewRiskController creates a new risk controller
func NewRiskController(adapters map[common.Exchange]adapters.ExchangeAdapter, config Config, logger *zap.Logger) *RiskControllerImpl {
	return &RiskControllerImpl{
		config:              config,
		adapters:            adapters,
		logger:              logger,
		errorCounts:         make(map[common.Exchange]int),
		lastErrorTimes:      make(map[common.Exchange]time.Time),
		circuitBreakers:     make(map[common.Exchange]bool),
		balances:            make(map[common.Exchange]map[string]float64),
		lastBalanceUpdate:   make(map[common.Exchange]time.Time),
		tradeHistory:        make([]common.TradeRecord, 0),
		consecutiveLosses:   0,
		tradingHalted:       false,
		lastDirectionTraded: "",
	}
}

// Start starts the risk controller
func (r *RiskControllerImpl) Start(ctx context.Context) error {
	r.logger.Info("Risk Controller started",
		zap.Float64("maxExposurePerAsset", r.config.MaxExposurePerAsset),
		zap.Float64("stopLossThresholdPct", r.config.StopLossThresholdPct),
		zap.Int("circuitBreakerErrors", r.config.CircuitBreakerErrors))

	// Start balance monitoring goroutine
	go r.monitorBalances(ctx)

	return nil
}

// Stop stops the risk controller
func (r *RiskControllerImpl) Stop() error {
	r.logger.Info("Risk Controller stopped")
	return nil
}

// ValidateOpportunity validates an arbitrage opportunity against risk rules
func (r *RiskControllerImpl) ValidateOpportunity(ctx context.Context, opportunity common.ArbitrageOpportunity) (common.RiskCheck, error) {
	r.logger.Debug("Validating arbitrage opportunity",
		zap.String("opportunityID", opportunity.ID),
		zap.String("symbol", opportunity.Symbol),
		zap.Float64("estimatedProfit", opportunity.EstimatedNetProfit))

	riskCheck := common.RiskCheck{
		Passed:              true,
		BalanceCheck:        true,
		ExposureCheck:       true,
		CircuitBreakerCheck: true,
		SlippageCheck:       true,
		VolumeCheck:         true,
		SignalAgeCheck:      true,
	}

	// Check if trading is globally halted
	r.mu.RLock()
	if r.tradingHalted {
		r.mu.RUnlock()
		riskCheck.Passed = false
		riskCheck.Reason = "Trading is halted due to stop-loss trigger"
		return riskCheck, nil
	}
	r.mu.RUnlock()

	// Check rolling PnL and stop-loss
	if !r.checkRollingPnL() {
		riskCheck.Passed = false
		riskCheck.Reason = "Rolling PnL below stop-loss threshold"
		return riskCheck, nil
	}

	// Check consecutive losses
	if !r.checkConsecutiveLosses(string(opportunity.Direction)) {
		riskCheck.Passed = false
		riskCheck.Reason = fmt.Sprintf("Too many consecutive losses (%d), same direction trading prevented", r.consecutiveLosses)
		return riskCheck, nil
	}

	// Check circuit breakers
	if !r.checkCircuitBreakers(opportunity.Buy.Exchange, opportunity.Sell.Exchange) {
		riskCheck.Passed = false
		riskCheck.CircuitBreakerCheck = false
		riskCheck.Reason = "Circuit breaker active for one or more exchanges"
		return riskCheck, nil
	}

	// Check minimum trade value
	tradeValueUSD := opportunity.Buy.Price * opportunity.ExecutableVolume
	if tradeValueUSD < r.config.MinTradeValueUSD {
		riskCheck.Passed = false
		riskCheck.VolumeCheck = false
		riskCheck.Reason = fmt.Sprintf("Trade value $%.2f below minimum $%.2f", tradeValueUSD, r.config.MinTradeValueUSD)
		return riskCheck, nil
	}

	// Check maximum trade value
	if tradeValueUSD > r.config.MaxTradeValueUSD {
		riskCheck.Passed = false
		riskCheck.VolumeCheck = false
		riskCheck.Reason = fmt.Sprintf("Trade value $%.2f above maximum $%.2f", tradeValueUSD, r.config.MaxTradeValueUSD)
		return riskCheck, nil
	}

	// Check slippage
	if opportunity.Buy.EstimatedSlippage > r.config.MaxSlippagePct || opportunity.Sell.EstimatedSlippage > r.config.MaxSlippagePct {
		riskCheck.Passed = false
		riskCheck.SlippageCheck = false
		riskCheck.Reason = fmt.Sprintf("Slippage too high: buy=%.4f%%, sell=%.4f%%",
			opportunity.Buy.EstimatedSlippage*100, opportunity.Sell.EstimatedSlippage*100)
		return riskCheck, nil
	}

	// Check balances
	if !r.checkBalances(ctx, opportunity) {
		riskCheck.Passed = false
		riskCheck.BalanceCheck = false
		riskCheck.Reason = "Insufficient balance for trade"
		return riskCheck, nil
	}

	// Check exposure limits
	if !r.checkExposureLimits(ctx, opportunity) {
		riskCheck.Passed = false
		riskCheck.ExposureCheck = false
		riskCheck.Reason = "Exposure limit exceeded"
		return riskCheck, nil
	}

	r.logger.Debug("Opportunity passed risk validation",
		zap.String("opportunityID", opportunity.ID))

	return riskCheck, nil
}

// RecordTrade ingests a completed execution result for PnL and streak tracking
func (r *RiskControllerImpl) RecordTrade(result common.ExecutionResult) {
	r.mu.Lock()
	defer r.mu.Unlock()

	trade := common.TradeRecord{
		ExecutionID:  result.ExecutionID,
		Symbol:       result.BuyResult.Symbol,
		Direction:    string(result.BuyResult.Side) + "_" + string(result.SellResult.Side),
		NetProfit:    result.NetProfit,
		NetProfitPct: result.NetProfitPct,
		ExecutedAt:   time.Now(),
	}

	r.tradeHistory = append(r.tradeHistory, trade)
	// Trim old trades outside rolling window
	r.trimTradeHistoryLocked()

	// Update consecutive losses
	if trade.NetProfit < 0 {
		r.consecutiveLosses++
	} else {
		r.consecutiveLosses = 0
	}
}

// ResumeTrading clears the global halt flag (manual intervention/runbook)
func (r *RiskControllerImpl) ResumeTrading() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tradingHalted = false
}

// checkRollingPnL enforces stop-loss over a rolling window
func (r *RiskControllerImpl) checkRollingPnL() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Remove stale entries first
	r.trimTradeHistoryLocked()

	if len(r.tradeHistory) == 0 {
		return true
	}

	cutoff := time.Now().Add(-time.Duration(r.config.StopLossWindowHours * float64(time.Hour)))
	totalPct := 0.0
	count := 0
	for _, tr := range r.tradeHistory {
		if tr.ExecutedAt.After(cutoff) {
			totalPct += tr.NetProfitPct
			count++
		}
	}
	if count == 0 {
		return true
	}

	avgPct := totalPct / float64(count)
	if avgPct < r.config.StopLossThresholdPct {
		r.logger.Error("Stop-loss triggered: rolling PnL below threshold",
			zap.Float64("avgPct", avgPct),
			zap.Float64("thresholdPct", r.config.StopLossThresholdPct),
			zap.Int("count", count))
		r.tradingHalted = true
		return false
	}
	return true
}

// checkConsecutiveLosses blocks trading if consecutive losing trades exceed threshold for same direction
func (r *RiskControllerImpl) checkConsecutiveLosses(currentDirection string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.config.MaxConsecutiveLosses <= 0 {
		return true
	}
	if r.consecutiveLosses >= r.config.MaxConsecutiveLosses && currentDirection == r.lastDirectionTraded {
		r.logger.Warn("Consecutive loss threshold reached, blocking trade",
			zap.Int("consecutiveLosses", r.consecutiveLosses),
			zap.String("direction", currentDirection))
		return false
	}
	return true
}

// SetLastDirection updates the last traded direction (call after a trade attempt is finalized)
func (r *RiskControllerImpl) SetLastDirection(direction string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastDirectionTraded = direction
}

// trimTradeHistoryLocked removes trades outside of the rolling window; caller must hold write lock
func (r *RiskControllerImpl) trimTradeHistoryLocked() {
	window := time.Duration(r.config.StopLossWindowHours * float64(time.Hour))
	if window <= 0 {
		window = time.Hour
	}
	cutoff := time.Now().Add(-window)
	i := 0
	for _, tr := range r.tradeHistory {
		if tr.ExecutedAt.After(cutoff) {
			r.tradeHistory[i] = tr
			i++
		}
	}
	r.tradeHistory = r.tradeHistory[:i]
}

// ValidateExecution validates an execution request against risk rules
func (r *RiskControllerImpl) ValidateExecution(ctx context.Context, request common.ExecutionRequest) (common.RiskCheck, error) {
	r.logger.Debug("Validating execution request",
		zap.String("executionID", request.ExecutionID),
		zap.String("symbol", request.Symbol))

	riskCheck := common.RiskCheck{
		Passed:              true,
		BalanceCheck:        true,
		ExposureCheck:       true,
		CircuitBreakerCheck: true,
		SlippageCheck:       true,
		VolumeCheck:         true,
	}

	// Check circuit breakers
	if !r.checkCircuitBreakers(request.BuyOrder.Exchange, request.SellOrder.Exchange) {
		riskCheck.Passed = false
		riskCheck.CircuitBreakerCheck = false
		riskCheck.Reason = "Circuit breaker active for one or more exchanges"
		return riskCheck, nil
	}

	// Check trade value
	tradeValueUSD := request.BuyOrder.Price * request.BuyOrder.Quantity
	if tradeValueUSD < r.config.MinTradeValueUSD || tradeValueUSD > r.config.MaxTradeValueUSD {
		riskCheck.Passed = false
		riskCheck.VolumeCheck = false
		riskCheck.Reason = fmt.Sprintf("Trade value $%.2f outside allowed range [$%.2f, $%.2f]",
			tradeValueUSD, r.config.MinTradeValueUSD, r.config.MaxTradeValueUSD)
		return riskCheck, nil
	}

	// Check balances
	if !r.checkExecutionBalances(ctx, request) {
		riskCheck.Passed = false
		riskCheck.BalanceCheck = false
		riskCheck.Reason = "Insufficient balance for execution"
		return riskCheck, nil
	}

	r.logger.Debug("Execution request passed risk validation",
		zap.String("executionID", request.ExecutionID))

	return riskCheck, nil
}

// checkCircuitBreakers checks if circuit breakers are active
func (r *RiskControllerImpl) checkCircuitBreakers(exchanges ...common.Exchange) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, exchange := range exchanges {
		if r.circuitBreakers[exchange] {
			r.logger.Warn("Circuit breaker active",
				zap.String("exchange", string(exchange)))
			return false
		}
	}

	return true
}

// checkBalances checks if sufficient balance exists for the opportunity
func (r *RiskControllerImpl) checkBalances(ctx context.Context, opportunity common.ArbitrageOpportunity) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Extract asset from symbol (e.g., "BTC/USDT" -> "BTC", "USDT")
	baseAsset, quoteAsset := r.parseSymbol(opportunity.Symbol)

	// Check buy side balance (need quote asset)
	buyExchange := opportunity.Buy.Exchange
	buyBalances := r.balances[buyExchange]
	if buyBalances == nil {
		r.logger.Warn("No balance data for buy exchange",
			zap.String("exchange", string(buyExchange)))
		return false
	}

	requiredQuoteBalance := opportunity.Buy.Price * opportunity.ExecutableVolume * (1 + r.config.BalanceBufferPct)
	if buyBalances[quoteAsset] < requiredQuoteBalance {
		r.logger.Warn("Insufficient quote balance for buy",
			zap.String("exchange", string(buyExchange)),
			zap.String("asset", quoteAsset),
			zap.Float64("required", requiredQuoteBalance),
			zap.Float64("available", buyBalances[quoteAsset]))
		return false
	}

	// Check sell side balance (need base asset)
	sellExchange := opportunity.Sell.Exchange
	sellBalances := r.balances[sellExchange]
	if sellBalances == nil {
		r.logger.Warn("No balance data for sell exchange",
			zap.String("exchange", string(sellExchange)))
		return false
	}

	requiredBaseBalance := opportunity.ExecutableVolume * (1 + r.config.BalanceBufferPct)
	if sellBalances[baseAsset] < requiredBaseBalance {
		r.logger.Warn("Insufficient base balance for sell",
			zap.String("exchange", string(sellExchange)),
			zap.String("asset", baseAsset),
			zap.Float64("required", requiredBaseBalance),
			zap.Float64("available", sellBalances[baseAsset]))
		return false
	}

	return true
}

// checkExecutionBalances checks if sufficient balance exists for the execution request
func (r *RiskControllerImpl) checkExecutionBalances(ctx context.Context, request common.ExecutionRequest) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	baseAsset, quoteAsset := r.parseSymbol(request.Symbol)

	// Check buy order balance
	buyBalances := r.balances[request.BuyOrder.Exchange]
	if buyBalances != nil {
		requiredQuoteBalance := request.BuyOrder.Price * request.BuyOrder.Quantity * (1 + r.config.BalanceBufferPct)
		if buyBalances[quoteAsset] < requiredQuoteBalance {
			return false
		}
	}

	// Check sell order balance
	sellBalances := r.balances[request.SellOrder.Exchange]
	if sellBalances != nil {
		requiredBaseBalance := request.SellOrder.Quantity * (1 + r.config.BalanceBufferPct)
		if sellBalances[baseAsset] < requiredBaseBalance {
			return false
		}
	}

	return true
}

// checkExposureLimits checks if exposure limits are exceeded
func (r *RiskControllerImpl) checkExposureLimits(ctx context.Context, opportunity common.ArbitrageOpportunity) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	baseAsset, _ := r.parseSymbol(opportunity.Symbol)

	// Calculate total exposure across all exchanges
	totalExposure := 0.0
	for _, balances := range r.balances {
		if balance, exists := balances[baseAsset]; exists {
			totalExposure += balance
		}
	}

	// Calculate trade exposure
	tradeExposure := opportunity.ExecutableVolume

	// Check if adding this trade would exceed exposure limit
	maxAllowedExposure := totalExposure * r.config.MaxExposurePerAsset
	if tradeExposure > maxAllowedExposure {
		r.logger.Warn("Exposure limit would be exceeded",
			zap.String("asset", baseAsset),
			zap.Float64("tradeExposure", tradeExposure),
			zap.Float64("maxAllowed", maxAllowedExposure),
			zap.Float64("totalExposure", totalExposure))
		return false
	}

	return true
}

// parseSymbol parses a trading symbol into base and quote assets
func (r *RiskControllerImpl) parseSymbol(symbol string) (baseAsset, quoteAsset string) {
	// Simple parsing for common format "BASE/QUOTE"
	for i, char := range symbol {
		if char == '/' {
			return symbol[:i], symbol[i+1:]
		}
	}
	// Fallback - assume USDT pair
	return symbol, "USDT"
}

// RecordError records an error for circuit breaker logic
func (r *RiskControllerImpl) RecordError(exchange common.Exchange, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()

	// Reset error count if window has passed
	if now.Sub(r.lastErrorTimes[exchange]) > r.config.CircuitBreakerWindow {
		r.errorCounts[exchange] = 0
	}

	r.errorCounts[exchange]++
	r.lastErrorTimes[exchange] = now

	r.logger.Warn("Recorded error for exchange",
		zap.String("exchange", string(exchange)),
		zap.Int("errorCount", r.errorCounts[exchange]),
		zap.Error(err))

	// Activate circuit breaker if threshold reached
	if r.errorCounts[exchange] >= r.config.CircuitBreakerErrors {
		r.circuitBreakers[exchange] = true
		r.logger.Error("Circuit breaker activated",
			zap.String("exchange", string(exchange)),
			zap.Int("errorCount", r.errorCounts[exchange]))
	}
}

// ResetCircuitBreaker resets the circuit breaker for an exchange
func (r *RiskControllerImpl) ResetCircuitBreaker(exchange common.Exchange) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.circuitBreakers[exchange] = false
	r.errorCounts[exchange] = 0

	r.logger.Info("Circuit breaker reset",
		zap.String("exchange", string(exchange)))
}

// GetRiskMetrics returns current risk metrics
func (r *RiskControllerImpl) GetRiskMetrics() map[string]interface{} {
	r.mu.RLock()
	defer r.mu.RUnlock()

	metrics := map[string]interface{}{
		"circuitBreakers": r.circuitBreakers,
		"errorCounts":     r.errorCounts,
		"lastErrorTimes":  r.lastErrorTimes,
		"balances":        r.balances,
	}

	return metrics
}

// monitorBalances monitors balances across all exchanges
func (r *RiskControllerImpl) monitorBalances(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second) // Update balances every 30 seconds
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.updateBalances(ctx)
		}
	}
}

// updateBalances updates balances for all exchanges
func (r *RiskControllerImpl) updateBalances(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for exchange, adapter := range r.adapters {
		// Skip if circuit breaker is active
		if r.circuitBreakers[exchange] {
			continue
		}

		// Update balances
		balances, err := adapter.GetBalance(ctx)
		if err != nil {
			// Only log at debug level to reduce noise when API keys are not configured
			r.logger.Debug("Failed to get balance",
				zap.String("exchange", string(exchange)),
				zap.Error(err))
			r.RecordError(exchange, err)
			continue
		}

		// Convert balance map (use Available funds)
		balanceMap := make(map[string]float64)
		for asset, bal := range balances {
			balanceMap[asset] = bal.Available
		}

		r.balances[exchange] = balanceMap
		r.lastBalanceUpdate[exchange] = time.Now()

		r.logger.Debug("Updated balances",
			zap.String("exchange", string(exchange)),
			zap.Int("assetCount", len(balanceMap)))
	}
}
