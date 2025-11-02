package execution

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

// Config holds configuration for the execution engine
type Config struct {
	MaxConcurrentExecutions int           `json:"maxConcurrentExecutions"`
	ExecutionTimeout        time.Duration `json:"executionTimeout"`
	RetryAttempts           int           `json:"retryAttempts"`
	RetryDelay              time.Duration `json:"retryDelay"`
	PartialFillThreshold    float64       `json:"partialFillThreshold"` // Minimum fill % to consider partial success
	MaxSignalAge            time.Duration `json:"maxSignalAge"`         // Maximum age for signals (default 100ms)
	MaxRTT                  time.Duration `json:"maxRTT"`               // Maximum round-trip time (default 800ms)
}

// ExecutionEngineImpl implements the ExecutionEngine interface
type ExecutionEngineImpl struct {
	config           Config
	adapters         map[common.Exchange]adapters.ExchangeAdapter
	logger           *zap.Logger
	activeExecutions map[string]*ExecutionContext
	mu               sync.RWMutex
	ctx              context.Context
	cancel           context.CancelFunc
}

// ExecutionContext holds the context for an active execution
type ExecutionContext struct {
	Request     common.ExecutionRequest
	StartTime   time.Time
	BuyOrderID  string
	SellOrderID string
	Status      string
	CancelFunc  context.CancelFunc
}

// NewExecutionEngine creates a new execution engine
func NewExecutionEngine(adapters map[common.Exchange]adapters.ExchangeAdapter, config Config, logger *zap.Logger) *ExecutionEngineImpl {
	return &ExecutionEngineImpl{
		config:           config,
		adapters:         adapters,
		logger:           logger,
		activeExecutions: make(map[string]*ExecutionContext),
	}
}

// Start starts the execution engine
func (e *ExecutionEngineImpl) Start(ctx context.Context) error {
	e.ctx, e.cancel = context.WithCancel(ctx)
	e.logger.Info("Execution Engine started",
		zap.Int("maxConcurrentExecutions", e.config.MaxConcurrentExecutions),
		zap.Duration("executionTimeout", e.config.ExecutionTimeout))
	return nil
}

// Stop stops the execution engine
func (e *ExecutionEngineImpl) Stop() error {
	e.logger.Info("Stopping Execution Engine")

	if e.cancel != nil {
		e.cancel()
	}

	// Cancel all active executions
	e.mu.Lock()
	for executionID, execCtx := range e.activeExecutions {
		e.logger.Info("Cancelling active execution", zap.String("executionID", executionID))
		if execCtx.CancelFunc != nil {
			execCtx.CancelFunc()
		}
	}
	e.mu.Unlock()

	e.logger.Info("Execution Engine stopped")
	return nil
}

// Execute executes an arbitrage opportunity
func (e *ExecutionEngineImpl) Execute(ctx context.Context, opportunity common.ArbitrageOpportunity) (common.ExecutionResult, error) {
	executionStartTime := time.Now().UnixNano()
	executionID := fmt.Sprintf("exec-%s-%d", opportunity.ID, executionStartTime)

	// Validate signal age (reject stale signals > 100ms old)
	if opportunity.DetectedAt > 0 {
		signalAge := time.Duration(executionStartTime - opportunity.DetectedAt)
		if signalAge > e.config.MaxSignalAge {
			e.logger.Warn("Signal too old, rejecting",
				zap.String("executionID", executionID),
				zap.Duration("signalAge", signalAge),
				zap.Duration("maxSignalAge", e.config.MaxSignalAge))
			return common.ExecutionResult{
				ExecutionID: executionID,
				Status:      "REJECTED",
				LatencyMetrics: common.LatencyMetrics{
					SignalAge: int64(signalAge),
				},
			}, fmt.Errorf("signal too old: %v > %v", signalAge, e.config.MaxSignalAge)
		}
	}

	e.logger.Info("Starting execution",
		zap.String("executionID", executionID),
		zap.String("opportunityID", opportunity.ID),
		zap.String("symbol", opportunity.Symbol),
		zap.String("direction", string(opportunity.Direction)))

	// Check if we're at max concurrent executions
	e.mu.RLock()
	if len(e.activeExecutions) >= e.config.MaxConcurrentExecutions {
		e.mu.RUnlock()
		return common.ExecutionResult{}, fmt.Errorf("maximum concurrent executions reached")
	}
	e.mu.RUnlock()

	// Create execution context
	execCtx, execCancel := context.WithTimeout(ctx, e.config.ExecutionTimeout)
	defer execCancel()

	// Create execution request
	request := common.ExecutionRequest{
		ExecutionID:   executionID,
		OpportunityID: opportunity.ID,
		Symbol:        opportunity.Symbol,
		Direction:     opportunity.Direction,
		BuyOrder: common.Order{
			Symbol:   opportunity.Symbol,
			Side:     common.OrderSideBuy,
			Type:     common.OrderTypeLimitIOC,
			Quantity: opportunity.ExecutableVolume,
			Price:    opportunity.Buy.Price,
			Exchange: opportunity.Buy.Exchange,
			ClientID: executionID + "-buy",
		},
		SellOrder: common.Order{
			Symbol:   opportunity.Symbol,
			Side:     common.OrderSideSell,
			Type:     common.OrderTypeLimitIOC,
			Quantity: opportunity.ExecutableVolume,
			Price:    opportunity.Sell.Price,
			Exchange: opportunity.Sell.Exchange,
			ClientID: executionID + "-sell",
		},
		CreatedAt: time.Now(),
		TimeoutMs: int64(e.config.ExecutionTimeout.Milliseconds()),
	}

	// Register execution context
	e.mu.Lock()
	e.activeExecutions[executionID] = &ExecutionContext{
		Request:    request,
		StartTime:  time.Now(),
		Status:     "PENDING",
		CancelFunc: execCancel,
	}
	e.mu.Unlock()

	// Execute the arbitrage trade
	result, err := e.executeArbitrageTrade(execCtx, request)

	// Clean up execution context
	e.mu.Lock()
	delete(e.activeExecutions, executionID)
	e.mu.Unlock()

	if err != nil {
		e.logger.Error("Execution failed",
			zap.String("executionID", executionID),
			zap.Error(err))
		result.Status = "FAILED"
	} else {
		e.logger.Info("Execution completed",
			zap.String("executionID", executionID),
			zap.String("status", result.Status),
			zap.Float64("netProfit", result.NetProfit),
			zap.Float64("netProfitPct", result.NetProfitPct))
	}

	return result, err
}

// executeArbitrageTrade executes the actual arbitrage trade
func (e *ExecutionEngineImpl) executeArbitrageTrade(ctx context.Context, request common.ExecutionRequest) (common.ExecutionResult, error) {
	executionID := request.ExecutionID
	startTimeNs := time.Now().UnixNano()

	e.logger.Info("Executing arbitrage trade",
		zap.String("executionID", executionID),
		zap.String("symbol", request.Symbol),
		zap.Float64("quantity", request.BuyOrder.Quantity),
		zap.Float64("buyPrice", request.BuyOrder.Price),
		zap.Float64("sellPrice", request.SellOrder.Price))

	// Get adapters for both exchanges
	buyAdapter := e.adapters[request.BuyOrder.Exchange]
	sellAdapter := e.adapters[request.SellOrder.Exchange]

	if buyAdapter == nil || sellAdapter == nil {
		return common.ExecutionResult{}, fmt.Errorf("adapter not found for exchange")
	}

	// Execute both orders concurrently with latency tracking
	var buyResult, sellResult common.OrderResponse
	var buyErr, sellErr error
	var buyLatencyNs, sellLatencyNs int64
	var wg sync.WaitGroup

	// Execute buy order
	wg.Add(1)
	go func() {
		defer wg.Done()
		buyStartNs := time.Now().UnixNano()
		buyResult, buyErr = e.executeOrder(ctx, buyAdapter, request.BuyOrder)
		buyLatencyNs = time.Now().UnixNano() - buyStartNs

		if buyErr != nil {
			e.logger.Error("Buy order failed",
				zap.String("executionID", executionID),
				zap.Int64("latencyNs", buyLatencyNs),
				zap.Error(buyErr))
		} else {
			e.logger.Info("Buy order executed",
				zap.String("executionID", executionID),
				zap.String("orderID", buyResult.OrderID),
				zap.String("status", string(buyResult.Status)),
				zap.Int64("latencyNs", buyLatencyNs))
		}
	}()

	// Execute sell order
	wg.Add(1)
	go func() {
		defer wg.Done()
		sellStartNs := time.Now().UnixNano()
		sellResult, sellErr = e.executeOrder(ctx, sellAdapter, request.SellOrder)
		sellLatencyNs = time.Now().UnixNano() - sellStartNs

		if sellErr != nil {
			e.logger.Error("Sell order failed",
				zap.String("executionID", executionID),
				zap.Int64("latencyNs", sellLatencyNs),
				zap.Error(sellErr))
		} else {
			e.logger.Info("Sell order executed",
				zap.String("executionID", executionID),
				zap.String("orderID", sellResult.OrderID),
				zap.String("status", string(sellResult.Status)),
				zap.Int64("latencyNs", sellLatencyNs))
		}
	}()

	// Wait for both orders to complete
	wg.Wait()

	// Calculate total execution time and RTT
	totalExecutionTimeNs := time.Now().UnixNano() - startTimeNs
	rtt := buyLatencyNs + sellLatencyNs

	// Check if RTT exceeds maximum (reject stale trades)
	if e.config.MaxRTT > 0 && time.Duration(rtt) > e.config.MaxRTT {
		e.logger.Warn("RTT too high, rejecting trade",
			zap.String("executionID", executionID),
			zap.Duration("rtt", time.Duration(rtt)),
			zap.Duration("maxRTT", e.config.MaxRTT))

		// Cancel both orders if RTT is too high
		if buyResult.OrderID != "" {
			e.cancelOrder(ctx, buyAdapter, buyResult.OrderID)
		}
		if sellResult.OrderID != "" {
			e.cancelOrder(ctx, sellAdapter, sellResult.OrderID)
		}

		return common.ExecutionResult{
			ExecutionID: executionID,
			Status:      "REJECTED",
			LatencyMetrics: common.LatencyMetrics{
				BuyOrderLatency:    buyLatencyNs,
				SellOrderLatency:   sellLatencyNs,
				TotalExecutionTime: totalExecutionTimeNs,
				RTT:                rtt,
			},
		}, fmt.Errorf("RTT too high: %v > %v", time.Duration(rtt), e.config.MaxRTT)
	}

	// Calculate execution result with latency metrics
	result := common.ExecutionResult{
		ExecutionID:   executionID,
		OpportunityID: request.OpportunityID,
		BuyResult:     buyResult,
		SellResult:    sellResult,
		ExecutionTime: time.Duration(totalExecutionTimeNs),
		CreatedAt:     time.Now(),
		LatencyMetrics: common.LatencyMetrics{
			BuyOrderLatency:    buyLatencyNs,
			SellOrderLatency:   sellLatencyNs,
			TotalExecutionTime: totalExecutionTimeNs,
			RTT:                rtt,
		},
	}

	// Log detailed latency metrics
	e.logger.Info("Execution latency metrics",
		zap.String("executionID", executionID),
		zap.Duration("buyLatency", time.Duration(buyLatencyNs)),
		zap.Duration("sellLatency", time.Duration(sellLatencyNs)),
		zap.Duration("totalTime", time.Duration(totalExecutionTimeNs)),
		zap.Duration("rtt", time.Duration(rtt)))

	// Determine execution status
	if buyErr != nil && sellErr != nil {
		result.Status = "FAILED"
		return result, fmt.Errorf("both orders failed: buy=%v, sell=%v", buyErr, sellErr)
	} else if buyErr != nil {
		result.Status = "FAILED"
		// Cancel sell order if buy failed
		if sellResult.OrderID != "" {
			e.cancelOrder(ctx, sellAdapter, sellResult.OrderID)
		}
		return result, fmt.Errorf("buy order failed: %v", buyErr)
	} else if sellErr != nil {
		result.Status = "FAILED"
		// Cancel buy order if sell failed
		if buyResult.OrderID != "" {
			e.cancelOrder(ctx, buyAdapter, buyResult.OrderID)
		}
		return result, fmt.Errorf("sell order failed: %v", sellErr)
	}

	// Calculate net profit
	result.NetProfit, result.NetProfitPct = e.calculateNetProfit(buyResult, sellResult, request)

	// Determine final status based on fills
	if buyResult.Status == common.OrderStatusFilled && sellResult.Status == common.OrderStatusFilled {
		result.Status = "SUCCESS"
	} else if buyResult.Status == common.OrderStatusPartiallyFilled || sellResult.Status == common.OrderStatusPartiallyFilled {
		result.Status = "PARTIAL"
		// Handle partial fills - implement hedging logic here
		e.handlePartialFills(ctx, buyResult, sellResult, request)
	} else {
		result.Status = "FAILED"
		return result, fmt.Errorf("orders not filled: buy=%s, sell=%s", buyResult.Status, sellResult.Status)
	}

	return result, nil
}

// executeOrder executes a single order
func (e *ExecutionEngineImpl) executeOrder(ctx context.Context, adapter adapters.ExchangeAdapter, order common.Order) (common.OrderResponse, error) {
	// Retry logic
	for attempt := 0; attempt < e.config.RetryAttempts; attempt++ {
		if attempt > 0 {
			e.logger.Info("Retrying order execution",
				zap.String("clientID", order.ClientID),
				zap.Int("attempt", attempt+1))

			select {
			case <-ctx.Done():
				return common.OrderResponse{}, ctx.Err()
			case <-time.After(e.config.RetryDelay):
			}
		}

		result, err := adapter.PlaceOrder(ctx, order)
		if err == nil {
			return result, nil
		}

		e.logger.Warn("Order execution attempt failed",
			zap.String("clientID", order.ClientID),
			zap.Int("attempt", attempt+1),
			zap.Error(err))
	}

	return common.OrderResponse{}, fmt.Errorf("order execution failed after %d attempts", e.config.RetryAttempts)
}

// cancelOrder cancels an order
func (e *ExecutionEngineImpl) cancelOrder(ctx context.Context, adapter adapters.ExchangeAdapter, orderID string) {
	if orderID == "" {
		return
	}

	cancelCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	err := adapter.CancelOrder(cancelCtx, orderID)
	if err != nil {
		e.logger.Error("Failed to cancel order",
			zap.String("orderID", orderID),
			zap.Error(err))
	} else {
		e.logger.Info("Order cancelled successfully",
			zap.String("orderID", orderID))
	}
}

// calculateNetProfit calculates the net profit from execution results
func (e *ExecutionEngineImpl) calculateNetProfit(buyResult, sellResult common.OrderResponse, request common.ExecutionRequest) (float64, float64) {
	// Calculate gross profit
	grossProfit := (sellResult.Price - buyResult.Price) * buyResult.ExecutedQuantity

	// Calculate fees
	buyFee := buyResult.Price * buyResult.ExecutedQuantity * request.BuyOrder.FeeRate
	sellFee := sellResult.Price * sellResult.ExecutedQuantity * request.SellOrder.FeeRate
	totalFees := buyFee + sellFee

	// Calculate net profit
	netProfit := grossProfit - totalFees

	// Calculate net profit percentage
	netProfitPct := (netProfit / (buyResult.Price * buyResult.ExecutedQuantity)) * 100

	return netProfit, netProfitPct
}

// handlePartialFills handles partial fills by implementing hedging logic
func (e *ExecutionEngineImpl) handlePartialFills(ctx context.Context, buyResult, sellResult common.OrderResponse, request common.ExecutionRequest) {
	e.logger.Info("Handling partial fills",
		zap.String("executionID", request.ExecutionID),
		zap.Float64("buyExecuted", buyResult.ExecutedQuantity),
		zap.Float64("sellExecuted", sellResult.ExecutedQuantity))

	// Calculate the difference in executed quantities
	qtyDiff := buyResult.ExecutedQuantity - sellResult.ExecutedQuantity

	if qtyDiff > e.config.PartialFillThreshold {
		// We bought more than we sold - need to sell the excess
		e.logger.Info("Hedging excess buy quantity",
			zap.Float64("excessQty", qtyDiff))

		// Place a market sell order for the excess quantity
		hedgeOrder := common.Order{
			Symbol:   request.Symbol,
			Side:     common.OrderSideSell,
			Type:     common.OrderTypeMarket,
			Quantity: qtyDiff,
			Exchange: request.BuyOrder.Exchange, // Sell on the same exchange we bought from
			ClientID: request.ExecutionID + "-hedge-sell",
		}

		adapter := e.adapters[hedgeOrder.Exchange]
		if adapter != nil {
			hedgeResult, err := adapter.PlaceOrder(ctx, hedgeOrder)
			if err != nil {
				e.logger.Error("Failed to hedge excess buy quantity", zap.Error(err))
			} else {
				e.logger.Info("Successfully hedged excess buy quantity",
					zap.String("hedgeOrderID", hedgeResult.OrderID))
			}
		}
	} else if qtyDiff < -e.config.PartialFillThreshold {
		// We sold more than we bought - need to buy the excess
		e.logger.Info("Hedging excess sell quantity",
			zap.Float64("excessQty", -qtyDiff))

		// Place a market buy order for the excess quantity
		hedgeOrder := common.Order{
			Symbol:   request.Symbol,
			Side:     common.OrderSideBuy,
			Type:     common.OrderTypeMarket,
			Quantity: -qtyDiff,
			Exchange: request.SellOrder.Exchange, // Buy on the same exchange we sold from
			ClientID: request.ExecutionID + "-hedge-buy",
		}

		adapter := e.adapters[hedgeOrder.Exchange]
		if adapter != nil {
			hedgeResult, err := adapter.PlaceOrder(ctx, hedgeOrder)
			if err != nil {
				e.logger.Error("Failed to hedge excess sell quantity", zap.Error(err))
			} else {
				e.logger.Info("Successfully hedged excess sell quantity",
					zap.String("hedgeOrderID", hedgeResult.OrderID))
			}
		}
	}
}

// GetExecutionStatus gets the status of an execution
func (e *ExecutionEngineImpl) GetExecutionStatus(executionID string) (common.ExecutionResult, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	execCtx, exists := e.activeExecutions[executionID]
	if !exists {
		return common.ExecutionResult{}, fmt.Errorf("execution not found: %s", executionID)
	}

	return common.ExecutionResult{
		ExecutionID: executionID,
		Status:      execCtx.Status,
		CreatedAt:   execCtx.Request.CreatedAt,
	}, nil
}

// GetActiveExecutions gets all active executions
func (e *ExecutionEngineImpl) GetActiveExecutions() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()

	executionIDs := make([]string, 0, len(e.activeExecutions))
	for executionID := range e.activeExecutions {
		executionIDs = append(executionIDs, executionID)
	}

	return executionIDs
}

// CancelExecution cancels an active execution
func (e *ExecutionEngineImpl) CancelExecution(executionID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	execCtx, exists := e.activeExecutions[executionID]
	if !exists {
		return fmt.Errorf("execution not found: %s", executionID)
	}

	// Cancel the execution context
	if execCtx.CancelFunc != nil {
		execCtx.CancelFunc()
	}

	// Cancel any pending orders
	if execCtx.BuyOrderID != "" {
		buyAdapter := e.adapters[execCtx.Request.BuyOrder.Exchange]
		if buyAdapter != nil {
			go e.cancelOrder(context.Background(), buyAdapter, execCtx.BuyOrderID)
		}
	}

	if execCtx.SellOrderID != "" {
		sellAdapter := e.adapters[execCtx.Request.SellOrder.Exchange]
		if sellAdapter != nil {
			go e.cancelOrder(context.Background(), sellAdapter, execCtx.SellOrderID)
		}
	}

	// Remove from active executions
	delete(e.activeExecutions, executionID)

	e.logger.Info("Execution cancelled", zap.String("executionID", executionID))
	return nil
}
