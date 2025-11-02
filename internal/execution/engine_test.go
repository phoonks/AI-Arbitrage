package execution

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

// MockExchangeAdapter is a mock implementation of ExchangeAdapter
type MockExchangeAdapter struct {
	mock.Mock
}

func (m *MockExchangeAdapter) GetName() common.Exchange {
	args := m.Called()
	return args.Get(0).(common.Exchange)
}

func (m *MockExchangeAdapter) SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error {
	args := m.Called(ctx, symbol, ch)
	return args.Error(0)
}

func (m *MockExchangeAdapter) GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error) {
	args := m.Called(ctx, symbol)
	return args.Get(0).(common.OrderbookSnapshot), args.Error(1)
}

func (m *MockExchangeAdapter) PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error) {
	args := m.Called(ctx, order)
	return args.Get(0).(common.OrderResponse), args.Error(1)
}

func (m *MockExchangeAdapter) CancelOrder(ctx context.Context, orderID string) error {
	args := m.Called(ctx, orderID)
	return args.Error(0)
}

func (m *MockExchangeAdapter) GetBalance(ctx context.Context) (map[string]common.Balance, error) {
	args := m.Called(ctx)
	return args.Get(0).(map[string]common.Balance), args.Error(1)
}

func (m *MockExchangeAdapter) SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error {
	args := m.Called(ctx, ch)
	return args.Error(0)
}

func (m *MockExchangeAdapter) GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error) {
	args := m.Called(ctx, orderID)
	return args.Get(0).(common.OrderResponse), args.Error(1)
}

func (m *MockExchangeAdapter) GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error) {
	args := m.Called(ctx, symbol)
	return args.Get(0).([]common.OrderResponse), args.Error(1)
}

func (m *MockExchangeAdapter) IsConnected() bool {
	args := m.Called()
	return args.Bool(0)
}

func (m *MockExchangeAdapter) Close() error {
	args := m.Called()
	return args.Error(0)
}

func TestExecutionEngine(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockExchangeAdapter{}
	bybitAdapter := &MockExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create execution engine
	config := Config{
		MaxConcurrentExecutions: 2,
		ExecutionTimeout:        5 * time.Second,
		RetryAttempts:           2,
		RetryDelay:              100 * time.Millisecond,
		PartialFillThreshold:    0.1,
		MaxSignalAge:            100 * time.Millisecond,
		MaxRTT:                  800 * time.Millisecond,
	}

	engine := NewExecutionEngine(adapters, config, logger)

	// Test Start
	ctx := context.Background()
	err := engine.Start(ctx)
	assert.NoError(t, err)

	// Test Stop
	err = engine.Stop()
	assert.NoError(t, err)
}

func TestExecuteArbitrageTrade(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockExchangeAdapter{}
	bybitAdapter := &MockExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create execution engine
	config := Config{
		MaxConcurrentExecutions: 2,
		ExecutionTimeout:        5 * time.Second,
		RetryAttempts:           1,
		RetryDelay:              100 * time.Millisecond,
		MaxSignalAge:            100 * time.Millisecond,
		MaxRTT:                  800 * time.Millisecond,
	}

	engine := NewExecutionEngine(adapters, config, logger)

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

	// Setup mock expectations
	binanceAdapter.On("GetName").Return(common.ExchangeBinance)
	bybitAdapter.On("GetName").Return(common.ExchangeBybit)

	// Mock successful order placements
	buyResponse := common.OrderResponse{
		OrderID:          "buy-order-123",
		Status:           common.OrderStatusFilled,
		Price:            50000.0,
		ExecutedQuantity: 0.1,
		ExecutedPrice:    50000.0,
		Fee:              5.0,
		Timestamp:        time.Now(),
	}

	sellResponse := common.OrderResponse{
		OrderID:          "sell-order-456",
		Status:           common.OrderStatusFilled,
		Price:            50010.0,
		ExecutedQuantity: 0.1,
		ExecutedPrice:    50010.0,
		Fee:              5.001,
		Timestamp:        time.Now(),
	}

	binanceAdapter.On("PlaceOrder", mock.Anything, mock.AnythingOfType("common.Order")).Return(buyResponse, nil)
	bybitAdapter.On("PlaceOrder", mock.Anything, mock.AnythingOfType("common.Order")).Return(sellResponse, nil)

	// Execute the trade
	ctx := context.Background()
	result, err := engine.Execute(ctx, opportunity)

	// Verify results
	assert.NoError(t, err)
	assert.Equal(t, "SUCCESS", result.Status)
	assert.Equal(t, opportunity.ID, result.OpportunityID)
	assert.Greater(t, result.NetProfit, 0.0)
	assert.Greater(t, result.NetProfitPct, 0.0)
	assert.Greater(t, result.ExecutionTime, time.Duration(0))

	// Verify mock calls
	binanceAdapter.AssertExpectations(t)
	bybitAdapter.AssertExpectations(t)
}

func TestExecuteArbitrageTradeFailure(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockExchangeAdapter{}
	bybitAdapter := &MockExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create execution engine
	config := Config{
		MaxConcurrentExecutions: 2,
		ExecutionTimeout:        5 * time.Second,
		RetryAttempts:           1,
		RetryDelay:              100 * time.Millisecond,
		MaxSignalAge:            100 * time.Millisecond,
		MaxRTT:                  800 * time.Millisecond,
	}

	engine := NewExecutionEngine(adapters, config, logger)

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

	// Setup mock expectations
	binanceAdapter.On("GetName").Return(common.ExchangeBinance)
	bybitAdapter.On("GetName").Return(common.ExchangeBybit)

	// Mock failed order placement
	binanceAdapter.On("PlaceOrder", mock.Anything, mock.AnythingOfType("common.Order")).Return(common.OrderResponse{}, assert.AnError)
	bybitAdapter.On("PlaceOrder", mock.Anything, mock.AnythingOfType("common.Order")).Return(common.OrderResponse{}, assert.AnError)

	// Execute the trade
	ctx := context.Background()
	result, err := engine.Execute(ctx, opportunity)

	// Verify results
	assert.Error(t, err)
	assert.Equal(t, "FAILED", result.Status)

	// Verify mock calls
	binanceAdapter.AssertExpectations(t)
	bybitAdapter.AssertExpectations(t)
}

func TestPartialFillHandling(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockExchangeAdapter{}
	bybitAdapter := &MockExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create execution engine
	config := Config{
		MaxConcurrentExecutions: 2,
		ExecutionTimeout:        5 * time.Second,
		RetryAttempts:           1,
		RetryDelay:              100 * time.Millisecond,
		MaxSignalAge:            100 * time.Millisecond,
		MaxRTT:                  800 * time.Millisecond,
	}

	engine := NewExecutionEngine(adapters, config, logger)

	// Create test opportunity
	opportunity := common.ArbitrageOpportunity{
		ID:                    "test-opp-3",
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

	// Setup mock expectations
	binanceAdapter.On("GetName").Return(common.ExchangeBinance)
	bybitAdapter.On("GetName").Return(common.ExchangeBybit)

	// Mock partial fills
	buyResponse := common.OrderResponse{
		OrderID:          "buy-order-123",
		Status:           common.OrderStatusPartiallyFilled,
		Price:            50000.0,
		ExecutedQuantity: 0.05, // Only half filled
		ExecutedPrice:    50000.0,
		Fee:              2.5,
		Timestamp:        time.Now(),
	}

	sellResponse := common.OrderResponse{
		OrderID:          "sell-order-456",
		Status:           common.OrderStatusFilled,
		Price:            50010.0,
		ExecutedQuantity: 0.1,
		ExecutedPrice:    50010.0,
		Fee:              5.001,
		Timestamp:        time.Now(),
	}

	binanceAdapter.On("PlaceOrder", mock.Anything, mock.AnythingOfType("common.Order")).Return(buyResponse, nil)
	bybitAdapter.On("PlaceOrder", mock.Anything, mock.AnythingOfType("common.Order")).Return(sellResponse, nil)

	// Execute the trade
	ctx := context.Background()
	result, err := engine.Execute(ctx, opportunity)

	// Verify results
	assert.NoError(t, err)
	assert.Equal(t, "PARTIAL", result.Status)

	// Verify mock calls
	binanceAdapter.AssertExpectations(t)
	bybitAdapter.AssertExpectations(t)
}

func TestGetActiveExecutions(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockExchangeAdapter{}
	bybitAdapter := &MockExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create execution engine
	config := Config{
		MaxConcurrentExecutions: 2,
		ExecutionTimeout:        5 * time.Second,
		RetryAttempts:           1,
		RetryDelay:              100 * time.Millisecond,
		MaxSignalAge:            100 * time.Millisecond,
		MaxRTT:                  800 * time.Millisecond,
	}

	engine := NewExecutionEngine(adapters, config, logger)

	// Initially no active executions
	activeExecutions := engine.GetActiveExecutions()
	assert.Empty(t, activeExecutions)
}

func TestCancelExecution(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Create mock adapters
	binanceAdapter := &MockExchangeAdapter{}
	bybitAdapter := &MockExchangeAdapter{}

	adapters := map[common.Exchange]adapters.ExchangeAdapter{
		common.ExchangeBinance: binanceAdapter,
		common.ExchangeBybit:   bybitAdapter,
	}

	// Create execution engine
	config := Config{
		MaxConcurrentExecutions: 2,
		ExecutionTimeout:        5 * time.Second,
		RetryAttempts:           1,
		RetryDelay:              100 * time.Millisecond,
		MaxSignalAge:            100 * time.Millisecond,
		MaxRTT:                  800 * time.Millisecond,
	}

	engine := NewExecutionEngine(adapters, config, logger)

	// Try to cancel non-existent execution
	err := engine.CancelExecution("non-existent-id")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "execution not found")
}
