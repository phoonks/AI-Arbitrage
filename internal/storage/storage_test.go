package storage

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

// TestOrderModel tests the Order struct
func TestOrderModel(t *testing.T) {
	order := Order{
		ID:             uuid.New(),
		OrderID:        "test-order-123",
		ClientOrderID:  "client-123",
		Exchange:       "binance",
		Symbol:         "BTC/USDT",
		Side:           "BUY",
		Type:           "LIMIT",
		Quantity:       0.1,
		Price:          50000.0,
		Status:         "NEW",
		FilledQuantity: 0.0,
		AveragePrice:   0.0,
		Fees:           0.0,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	assert.NotEqual(t, uuid.Nil, order.ID)
	assert.Equal(t, "test-order-123", order.OrderID)
	assert.Equal(t, "BTC/USDT", order.Symbol)
}

// TestTradeModel tests the Trade struct
func TestTradeModel(t *testing.T) {
	trade := Trade{
		ID:            uuid.New(),
		TradeID:       "trade-123",
		BuyOrderID:    uuid.New(),
		SellOrderID:   uuid.New(),
		Symbol:        "BTC/USDT",
		Direction:     "BINANCE_BUY_BYBIT_SELL",
		Quantity:      0.1,
		AvgBuyPrice:   50000.0,
		AvgSellPrice:  50100.0,
		BuyFees:       5.0,
		SellFees:      5.01,
		NetPnL:        9.99,
		NetPnLPct:     0.02,
		ExecutionTime: 150,
		Status:        "completed",
		CreatedAt:     time.Now(),
	}

	assert.NotEqual(t, uuid.Nil, trade.ID)
	assert.Equal(t, "trade-123", trade.TradeID)
	assert.Greater(t, trade.NetPnL, 0.0)
}

// TestBalanceSnapshotModel tests the BalanceSnapshot struct
func TestBalanceSnapshotModel(t *testing.T) {
	snapshot := BalanceSnapshot{
		ID:        uuid.New(),
		Exchange:  "binance",
		Asset:     "BTC",
		Available: 10.0,
		Locked:    0.5,
		Total:     10.5,
		Timestamp: time.Now(),
	}

	assert.NotEqual(t, uuid.Nil, snapshot.ID)
	assert.Equal(t, "binance", snapshot.Exchange)
	assert.Equal(t, snapshot.Available+snapshot.Locked, snapshot.Total)
}

// TestPnLSummaryCalculation tests PnL summary calculations
func TestPnLSummaryCalculation(t *testing.T) {
	summary := PnLSummary{
		TotalTrades:      10,
		SuccessfulTrades: 8,
		FailedTrades:     2,
		TotalPnL:         100.0,
		AvgPnL:           10.0,
		AvgPnLPct:        0.2,
		BestTrade:        25.0,
		WorstTrade:       -5.0,
		TotalFees:        20.0,
	}

	// Calculate win rate
	winRate := float64(summary.SuccessfulTrades) / float64(summary.TotalTrades) * 100
	assert.Equal(t, 80.0, winRate)
}

// TestDailyPnLModel tests the DailyPnL struct
func TestDailyPnLModel(t *testing.T) {
	dailyPnL := DailyPnL{
		Date:       time.Now().Truncate(24 * time.Hour),
		TradeCount: 5,
		TotalPnL:   50.0,
		AvgPnLPct:  0.2,
		TotalFees:  10.0,
		BestTrade:  20.0,
		WorstTrade: 5.0,
	}

	assert.Equal(t, 5, dailyPnL.TradeCount)
	assert.Greater(t, dailyPnL.TotalPnL, 0.0)
}

// TestDatabaseConfig tests database configuration
func TestDatabaseConfig(t *testing.T) {
	config := DatabaseConfig{
		Host:            "localhost",
		Port:            5432,
		User:            "arbitrage",
		Password:        "password",
		Database:        "arbitrage_db",
		SSLMode:         "disable",
		MaxConns:        10,
		MinConns:        2,
		MaxConnLifetime: 3600 * time.Second,
		MaxConnIdleTime: 300 * time.Second,
	}

	assert.Equal(t, "localhost", config.Host)
	assert.Equal(t, 5432, config.Port)
	assert.Equal(t, 10, config.MaxConns)
}

// TestOrderLifecycle tests a complete order lifecycle
func TestOrderLifecycle(t *testing.T) {
	// Create new order
	order := Order{
		ID:             uuid.New(),
		OrderID:        "order-lifecycle-123",
		ClientOrderID:  "client-lifecycle-123",
		Exchange:       "binance",
		Symbol:         "ETH/USDT",
		Side:           "BUY",
		Type:           "LIMIT_IOC",
		Quantity:       1.0,
		Price:          3000.0,
		Status:         "NEW",
		FilledQuantity: 0.0,
		AveragePrice:   0.0,
		Fees:           0.0,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	// Simulate partial fill
	order.Status = "PARTIALLY_FILLED"
	order.FilledQuantity = 0.5
	order.AveragePrice = 3000.0
	order.Fees = 1.5
	order.UpdatedAt = time.Now()

	assert.Equal(t, "PARTIALLY_FILLED", order.Status)
	assert.Equal(t, 0.5, order.FilledQuantity)

	// Simulate full fill
	order.Status = "FILLED"
	order.FilledQuantity = 1.0
	order.Fees = 3.0
	order.UpdatedAt = time.Now()

	assert.Equal(t, "FILLED", order.Status)
	assert.Equal(t, order.Quantity, order.FilledQuantity)
}

// TestTradeCalculations tests trade profit calculations
func TestTradeCalculations(t *testing.T) {
	buyPrice := 50000.0
	sellPrice := 50500.0 // Wider spread to overcome fees
	quantity := 0.1
	buyFee := buyPrice * quantity * 0.001 // 0.1% fee
	sellFee := sellPrice * quantity * 0.001

	buyTotal := (buyPrice * quantity) + buyFee
	sellTotal := (sellPrice * quantity) - sellFee
	netPnL := sellTotal - buyTotal

	assert.Greater(t, netPnL, 0.0, "Trade should be profitable")

	netPnLPct := (netPnL / buyTotal) * 100
	assert.Greater(t, netPnLPct, 0.0)
	assert.Less(t, netPnLPct, 2.0) // Should be less than 2% for this example
}

// TestPersistenceService tests persistence service initialization
func TestPersistenceServiceInitialization(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	// Note: This test doesn't actually connect to a database
	// It just tests that the persistence service can be created
	// with nil repositories for testing purposes

	persistence := &PersistenceService{
		orderRepo:   nil,
		tradeRepo:   nil,
		balanceRepo: nil,
		logger:      logger,
	}

	assert.NotNil(t, persistence)
	assert.NotNil(t, persistence.logger)
}

// TestReconciliationServiceInitialization tests reconciliation service
func TestReconciliationServiceInitialization(t *testing.T) {
	logger, _ := zap.NewDevelopment()

	reconciliation := &ReconciliationService{
		orderRepo: nil,
		adapters:  nil,
		logger:    logger,
		interval:  5 * time.Second,
		stopChan:  make(chan struct{}),
	}

	assert.NotNil(t, reconciliation)
	assert.Equal(t, 5*time.Second, reconciliation.interval)
}

// TestBalanceSnapshotBatch tests batch balance snapshot creation
func TestBalanceSnapshotBatch(t *testing.T) {
	snapshots := []BalanceSnapshot{
		{
			ID:        uuid.New(),
			Exchange:  "binance",
			Asset:     "BTC",
			Available: 10.0,
			Locked:    0.0,
			Total:     10.0,
			Timestamp: time.Now(),
		},
		{
			ID:        uuid.New(),
			Exchange:  "binance",
			Asset:     "USDT",
			Available: 50000.0,
			Locked:    0.0,
			Total:     50000.0,
			Timestamp: time.Now(),
		},
		{
			ID:        uuid.New(),
			Exchange:  "bybit",
			Asset:     "BTC",
			Available: 5.0,
			Locked:    0.5,
			Total:     5.5,
			Timestamp: time.Now(),
		},
	}

	assert.Len(t, snapshots, 3)
	assert.Equal(t, "binance", snapshots[0].Exchange)
	assert.Equal(t, "bybit", snapshots[2].Exchange)
}

// TestManagerConfig tests storage manager configuration
func TestManagerConfig(t *testing.T) {
	config := ManagerConfig{
		Database: DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			User:     "test",
			Password: "test",
			Database: "test_db",
			SSLMode:  "disable",
			MaxConns: 10,
			MinConns: 2,
		},
		ReconciliationInterval:  5 * time.Second,
		BalanceSnapshotInterval: 30 * time.Second,
		DataCleanupInterval:     24 * time.Hour,
		BalanceRetentionDays:    30,
	}

	assert.Equal(t, 5*time.Second, config.ReconciliationInterval)
	assert.Equal(t, 30*time.Second, config.BalanceSnapshotInterval)
	assert.Equal(t, 30, config.BalanceRetentionDays)
}

// TestUUIDGeneration tests UUID generation for models
func TestUUIDGeneration(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()

	assert.NotEqual(t, id1, id2)
	assert.NotEqual(t, uuid.Nil, id1)
	assert.NotEqual(t, uuid.Nil, id2)
}

// Benchmark tests
func BenchmarkOrderCreation(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = Order{
			ID:             uuid.New(),
			OrderID:        "bench-order",
			ClientOrderID:  "bench-client",
			Exchange:       "binance",
			Symbol:         "BTC/USDT",
			Side:           "BUY",
			Type:           "LIMIT",
			Quantity:       0.1,
			Price:          50000.0,
			Status:         "NEW",
			FilledQuantity: 0.0,
			AveragePrice:   0.0,
			Fees:           0.0,
			CreatedAt:      time.Now(),
			UpdatedAt:      time.Now(),
		}
	}
}

func BenchmarkPnLCalculation(b *testing.B) {
	buyPrice := 50000.0
	sellPrice := 50100.0
	quantity := 0.1
	feeRate := 0.001

	for i := 0; i < b.N; i++ {
		buyFee := buyPrice * quantity * feeRate
		sellFee := sellPrice * quantity * feeRate
		buyTotal := (buyPrice * quantity) + buyFee
		sellTotal := (sellPrice * quantity) - sellFee
		_ = sellTotal - buyTotal
	}
}
