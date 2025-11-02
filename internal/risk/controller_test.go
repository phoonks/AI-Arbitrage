package risk

import (
	"context"
	"testing"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"
)

// MockRiskExchangeAdapter is a mock implementation of ExchangeAdapter for risk testing
type MockRiskExchangeAdapter struct {
	mock.Mock
}

func (m *MockRiskExchangeAdapter) GetName() common.Exchange {
	args := m.Called()
	return args.Get(0).(common.Exchange)
}

func (m *MockRiskExchangeAdapter) SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error {
	args := m.Called(ctx, symbol, ch)
	return args.Error(0)
}

func (m *MockRiskExchangeAdapter) GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error) {
	args := m.Called(ctx, symbol)
	return args.Get(0).(common.OrderbookSnapshot), args.Error(1)
}

func (m *MockRiskExchangeAdapter) PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error) {
	args := m.Called(ctx, order)
	return args.Get(0).(common.OrderResponse), args.Error(1)
}

func (m *MockRiskExchangeAdapter) CancelOrder(ctx context.Context, orderID string) error {
	args := m.Called(ctx, orderID)
	return args.Error(0)
}

func (m *MockRiskExchangeAdapter) GetBalance(ctx context.Context) (map[string]common.Balance, error) {
	args := m.Called(ctx)
	return args.Get(0).(map[string]common.Balance), args.Error(1)
}

func (m *MockRiskExchangeAdapter) SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error {
	args := m.Called(ctx, ch)
	return args.Error(0)
}

func (m *MockRiskExchangeAdapter) GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error) {
	args := m.Called(ctx, orderID)
	return args.Get(0).(common.OrderResponse), args.Error(1)
}

func (m *MockRiskExchangeAdapter) GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error) {
	args := m.Called(ctx, symbol)
	return args.Get(0).([]common.OrderResponse), args.Error(1)
}

func (m *MockRiskExchangeAdapter) IsConnected() bool {
	args := m.Called()
	return args.Bool(0)
}

func (m *MockRiskExchangeAdapter) Close() error {
	args := m.Called()
	return args.Error(0)
}

func TestRiskController(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockRiskExchangeAdapter{}
	bybitAdapter := &MockRiskExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create risk controller
	config := Config{
		MaxExposurePerAsset:  0.1,
		StopLossThresholdPct: 0.2,
		StopLossWindowHours:  1.0,
		CircuitBreakerErrors: 5,
		CircuitBreakerWindow: 5 * time.Minute,
		PartialFillPolicy:    "conservative",
		MaxSlippagePct:       0.1,
		BalanceBufferPct:     0.05,
		PositionRebalancePct: 0.3,
		MinTradeValueUSD:     100.0,
		MaxTradeValueUSD:     10000.0,
		MaxConsecutiveLosses: 3,
	}

	controller := NewRiskController(adapters, config, logger)

	// Test Start
	ctx := context.Background()
	err := controller.Start(ctx)
	assert.NoError(t, err)

	// Test Stop
	err = controller.Stop()
	assert.NoError(t, err)
}

func TestValidateOpportunity(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockRiskExchangeAdapter{}
	bybitAdapter := &MockRiskExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create risk controller
	config := Config{
		MaxExposurePerAsset:  0.1,
		StopLossThresholdPct: 0.2,
		StopLossWindowHours:  1.0,
		CircuitBreakerErrors: 5,
		CircuitBreakerWindow: 5 * time.Minute,
		PartialFillPolicy:    "conservative",
		MaxSlippagePct:       0.1,
		BalanceBufferPct:     0.05,
		PositionRebalancePct: 0.3,
		MinTradeValueUSD:     100.0,
		MaxTradeValueUSD:     10000.0,
		MaxConsecutiveLosses: 3,
	}

	controller := NewRiskController(adapters, config, logger)

	// Create test opportunity
	opportunity := common.ArbitrageOpportunity{
		ID:                    "test-opp-1",
		Symbol:                "BTC/USDT",
		Direction:             common.ArbDirectionBinanceBuyBybitSell,
		EstimatedNetProfit:    10.0,
		EstimatedNetProfitPct: 0.2,
		ExecutableVolume:      0.1,
		Confidence:            0.9,
		CreatedAt:             time.Now(),
		DetectedAt:            time.Now().UnixNano(),
		Buy: common.ArbitrageLeg{
			Exchange:          common.ExchangeBinance,
			Price:             50000.0,
			ExecutableQty:     0.1,
			FeeRate:           0.001,
			EstimatedSlippage: 0.0001,
		},
		Sell: common.ArbitrageLeg{
			Exchange:          common.ExchangeBybit,
			Price:             50010.0,
			ExecutableQty:     0.1,
			FeeRate:           0.001,
			EstimatedSlippage: 0.0001,
		},
	}

	// Test validation (should pass since no circuit breakers are active)
	ctx := context.Background()
	riskCheck, err := controller.ValidateOpportunity(ctx, opportunity)

	assert.NoError(t, err)
	assert.True(t, riskCheck.Passed)
	assert.True(t, riskCheck.CircuitBreakerCheck)
	assert.True(t, riskCheck.SlippageCheck)
	assert.True(t, riskCheck.VolumeCheck)
}

func TestValidateOpportunityCircuitBreaker(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockRiskExchangeAdapter{}
	bybitAdapter := &MockRiskExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create risk controller
	config := Config{
		MaxExposurePerAsset:  0.1,
		StopLossThresholdPct: 0.2,
		StopLossWindowHours:  1.0,
		CircuitBreakerErrors: 3, // Lower threshold for testing
		CircuitBreakerWindow: 5 * time.Minute,
		PartialFillPolicy:    "conservative",
		MaxSlippagePct:       0.1,
		BalanceBufferPct:     0.05,
		PositionRebalancePct: 0.3,
		MinTradeValueUSD:     100.0,
		MaxTradeValueUSD:     10000.0,
		MaxConsecutiveLosses: 3,
	}

	controller := NewRiskController(adapters, config, logger)

	// Activate circuit breaker for Binance
	controller.RecordError(common.ExchangeBinance, assert.AnError)
	controller.RecordError(common.ExchangeBinance, assert.AnError)
	controller.RecordError(common.ExchangeBinance, assert.AnError) // Should activate circuit breaker

	// Create test opportunity
	opportunity := common.ArbitrageOpportunity{
		ID:                    "test-opp-2",
		Symbol:                "BTC/USDT",
		Direction:             common.ArbDirectionBinanceBuyBybitSell,
		EstimatedNetProfit:    10.0,
		EstimatedNetProfitPct: 0.2,
		ExecutableVolume:      0.1,
		Confidence:            0.9,
		CreatedAt:             time.Now(),
		DetectedAt:            time.Now().UnixNano(),
		Buy: common.ArbitrageLeg{
			Exchange:          common.ExchangeBinance,
			Price:             50000.0,
			ExecutableQty:     0.1,
			FeeRate:           0.001,
			EstimatedSlippage: 0.0001,
		},
		Sell: common.ArbitrageLeg{
			Exchange:          common.ExchangeBybit,
			Price:             50010.0,
			ExecutableQty:     0.1,
			FeeRate:           0.001,
			EstimatedSlippage: 0.0001,
		},
	}

	// Test validation (should fail due to circuit breaker)
	ctx := context.Background()
	riskCheck, err := controller.ValidateOpportunity(ctx, opportunity)

	assert.NoError(t, err)
	assert.False(t, riskCheck.Passed)
	assert.False(t, riskCheck.CircuitBreakerCheck)
	assert.Contains(t, riskCheck.Reason, "Circuit breaker active")
}

func TestValidateOpportunityLowTradeValue(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockRiskExchangeAdapter{}
	bybitAdapter := &MockRiskExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create risk controller
	config := Config{
		MaxExposurePerAsset:  0.1,
		StopLossThresholdPct: 0.2,
		StopLossWindowHours:  1.0,
		CircuitBreakerErrors: 5,
		CircuitBreakerWindow: 5 * time.Minute,
		PartialFillPolicy:    "conservative",
		MaxSlippagePct:       0.1,
		BalanceBufferPct:     0.05,
		PositionRebalancePct: 0.3,
		MinTradeValueUSD:     1000.0, // High minimum
		MaxTradeValueUSD:     10000.0,
		MaxConsecutiveLosses: 3,
	}

	controller := NewRiskController(adapters, config, logger)

	// Create test opportunity with low trade value
	opportunity := common.ArbitrageOpportunity{
		ID:                    "test-opp-3",
		Symbol:                "BTC/USDT",
		Direction:             common.ArbDirectionBinanceBuyBybitSell,
		EstimatedNetProfit:    10.0,
		EstimatedNetProfitPct: 0.2,
		ExecutableVolume:      0.01, // Small volume = low trade value
		Confidence:            0.9,
		CreatedAt:             time.Now(),
		DetectedAt:            time.Now().UnixNano(),
		Buy: common.ArbitrageLeg{
			Exchange:          common.ExchangeBinance,
			Price:             50000.0,
			ExecutableQty:     0.01,
			FeeRate:           0.001,
			EstimatedSlippage: 0.0001,
		},
		Sell: common.ArbitrageLeg{
			Exchange:          common.ExchangeBybit,
			Price:             50010.0,
			ExecutableQty:     0.01,
			FeeRate:           0.001,
			EstimatedSlippage: 0.0001,
		},
	}

	// Test validation (should fail due to low trade value)
	ctx := context.Background()
	riskCheck, err := controller.ValidateOpportunity(ctx, opportunity)

	assert.NoError(t, err)
	assert.False(t, riskCheck.Passed)
	assert.False(t, riskCheck.VolumeCheck)
	assert.Contains(t, riskCheck.Reason, "below minimum")
}

func TestValidateOpportunityHighSlippage(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockRiskExchangeAdapter{}
	bybitAdapter := &MockRiskExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create risk controller
	config := Config{
		MaxExposurePerAsset:  0.1,
		StopLossThresholdPct: 0.2,
		StopLossWindowHours:  1.0,
		CircuitBreakerErrors: 5,
		CircuitBreakerWindow: 5 * time.Minute,
		PartialFillPolicy:    "conservative",
		MaxSlippagePct:       0.01, // Low slippage threshold
		BalanceBufferPct:     0.05,
		PositionRebalancePct: 0.3,
		MinTradeValueUSD:     100.0,
		MaxTradeValueUSD:     10000.0,
		MaxConsecutiveLosses: 3,
	}

	controller := NewRiskController(adapters, config, logger)

	// Create test opportunity with high slippage
	opportunity := common.ArbitrageOpportunity{
		ID:                    "test-opp-4",
		Symbol:                "BTC/USDT",
		Direction:             common.ArbDirectionBinanceBuyBybitSell,
		EstimatedNetProfit:    10.0,
		EstimatedNetProfitPct: 0.2,
		ExecutableVolume:      0.1,
		Confidence:            0.9,
		CreatedAt:             time.Now(),
		DetectedAt:            time.Now().UnixNano(),
		Buy: common.ArbitrageLeg{
			Exchange:          common.ExchangeBinance,
			Price:             50000.0,
			ExecutableQty:     0.1,
			FeeRate:           0.001,
			EstimatedSlippage: 0.02, // High slippage
		},
		Sell: common.ArbitrageLeg{
			Exchange:          common.ExchangeBybit,
			Price:             50010.0,
			ExecutableQty:     0.1,
			FeeRate:           0.001,
			EstimatedSlippage: 0.02, // High slippage
		},
	}

	// Test validation (should fail due to high slippage)
	ctx := context.Background()
	riskCheck, err := controller.ValidateOpportunity(ctx, opportunity)

	assert.NoError(t, err)
	assert.False(t, riskCheck.Passed)
	assert.False(t, riskCheck.SlippageCheck)
	assert.Contains(t, riskCheck.Reason, "Slippage too high")
}

func TestStopLossAndConsecutiveLosses(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	binanceAdapter := &MockRiskExchangeAdapter{}
	bybitAdapter := &MockRiskExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	config := Config{
		MaxExposurePerAsset:  0.1,
		StopLossThresholdPct: -0.001, // -0.1%
		StopLossWindowHours:  1.0,
		CircuitBreakerErrors: 5,
		CircuitBreakerWindow: 5 * time.Minute,
		PartialFillPolicy:    "conservative",
		MaxSlippagePct:       0.1,
		BalanceBufferPct:     0.05,
		PositionRebalancePct: 0.3,
		MinTradeValueUSD:     100.0,
		MaxTradeValueUSD:     10000.0,
		MaxConsecutiveLosses: 3,
	}

	controller := NewRiskController(adapters, config, logger)

	// Seed balances so balance checks pass
	binanceAdapter.On("GetBalance", mock.Anything).Return(map[string]common.Balance{
		"USDT": {Asset: "USDT", Available: 1_000_000},
		"BTC":  {Asset: "BTC", Available: 10},
	}, nil)
	bybitAdapter.On("GetBalance", mock.Anything).Return(map[string]common.Balance{
		"USDT": {Asset: "USDT", Available: 1_000_000},
		"BTC":  {Asset: "BTC", Available: 10},
	}, nil)

	// Start to trigger balance monitor once
	_ = controller.Start(context.Background())
	time.Sleep(10 * time.Millisecond)

	// Record a series of losing trades
	for i := 0; i < 3; i++ {
		controller.RecordTrade(common.ExecutionResult{
			ExecutionID:  "e",
			NetProfit:    -1,
			NetProfitPct: -0.1,
			BuyResult:    common.OrderResponse{Symbol: "BTC/USDT", Side: common.OrderSideBuy},
			SellResult:   common.OrderResponse{Symbol: "BTC/USDT", Side: common.OrderSideSell},
		})
		controller.SetLastDirection(string(common.ArbDirectionBinanceBuyBybitSell))
	}

	// Validate opportunity should be blocked by consecutive losses
	opp := common.ArbitrageOpportunity{
		ID:               "opp",
		Symbol:           "BTC/USDT",
		Direction:        common.ArbDirectionBinanceBuyBybitSell,
		ExecutableVolume: 0.1,
		DetectedAt:       time.Now().UnixNano(),
		Buy:              common.ArbitrageLeg{Exchange: common.ExchangeBinance, Price: 50000},
		Sell:             common.ArbitrageLeg{Exchange: common.ExchangeBybit, Price: 50100},
	}

	rc, err := controller.ValidateOpportunity(context.Background(), opp)
	assert.NoError(t, err)
	assert.False(t, rc.Passed)

	// Now check stop-loss: add enough losses to drop avg below threshold
	controller.RecordTrade(common.ExecutionResult{
		ExecutionID:  "e2",
		NetProfit:    -1,
		NetProfitPct: -1.0,
		BuyResult:    common.OrderResponse{Symbol: "BTC/USDT", Side: common.OrderSideBuy},
		SellResult:   common.OrderResponse{Symbol: "BTC/USDT", Side: common.OrderSideSell},
	})

	rc2, err := controller.ValidateOpportunity(context.Background(), opp)
	assert.NoError(t, err)
	assert.False(t, rc2.Passed)
	assert.Contains(t, rc2.Reason, "Rolling PnL")
}

func TestRecordError(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockRiskExchangeAdapter{}
	bybitAdapter := &MockRiskExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create risk controller
	config := Config{
		MaxExposurePerAsset:  0.1,
		StopLossThresholdPct: 0.2,
		StopLossWindowHours:  1.0,
		CircuitBreakerErrors: 3,
		CircuitBreakerWindow: 5 * time.Minute,
		PartialFillPolicy:    "conservative",
		MaxSlippagePct:       0.1,
		BalanceBufferPct:     0.05,
		PositionRebalancePct: 0.3,
		MinTradeValueUSD:     100.0,
		MaxTradeValueUSD:     10000.0,
		MaxConsecutiveLosses: 3,
	}

	controller := NewRiskController(adapters, config, logger)

	// Record errors
	controller.RecordError(common.ExchangeBinance, assert.AnError)
	controller.RecordError(common.ExchangeBinance, assert.AnError)
	controller.RecordError(common.ExchangeBinance, assert.AnError)

	// Check metrics
	metrics := controller.GetRiskMetrics()
	assert.NotNil(t, metrics)
	assert.Contains(t, metrics, "errorCounts")
	assert.Contains(t, metrics, "circuitBreakers")
}

func TestResetCircuitBreaker(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockRiskExchangeAdapter{}
	bybitAdapter := &MockRiskExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create risk controller
	config := Config{
		MaxExposurePerAsset:  0.1,
		StopLossThresholdPct: 0.2,
		StopLossWindowHours:  1.0,
		CircuitBreakerErrors: 3,
		CircuitBreakerWindow: 5 * time.Minute,
		PartialFillPolicy:    "conservative",
		MaxSlippagePct:       0.1,
		BalanceBufferPct:     0.05,
		PositionRebalancePct: 0.3,
		MinTradeValueUSD:     100.0,
		MaxTradeValueUSD:     10000.0,
		MaxConsecutiveLosses: 3,
	}

	controller := NewRiskController(adapters, config, logger)

	// Activate circuit breaker
	controller.RecordError(common.ExchangeBinance, assert.AnError)
	controller.RecordError(common.ExchangeBinance, assert.AnError)
	controller.RecordError(common.ExchangeBinance, assert.AnError)

	// Reset circuit breaker
	controller.ResetCircuitBreaker(common.ExchangeBinance)

	// Check that circuit breaker is reset
	metrics := controller.GetRiskMetrics()
	circuitBreakers := metrics["circuitBreakers"].(map[common.Exchange]bool)
	assert.False(t, circuitBreakers[common.ExchangeBinance])
}
