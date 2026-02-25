package detector

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/internal/storage"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

// TriangularDetector detects triangular arbitrage opportunities on a single exchange
type TriangularDetector struct {
	exchange          common.Exchange
	adapter           adapters.ExchangeAdapter
	marketDataManager adapters.MarketDataManager
	repository        *storage.TriangularRepository
	config            *TriangularConfig
	logger            *zap.Logger
	stopChan          chan struct{}
	wg                sync.WaitGroup
	metrics           *TriangularMetrics
}

// TriangularConfig holds triangular detector configuration
type TriangularConfig struct {
	Exchange        common.Exchange
	UpdateInterval  time.Duration
	MinProfitPct    float64
	FeeRate         float64
	StartAmount     float64 // Amount to start with (e.g., 100 USDT)
	MaxPathsToCheck int     // Maximum number of paths to check per cycle
}

// TriangularMetrics holds triangular detector metrics
type TriangularMetrics struct {
	OpportunitiesDetected int64
	TotalEstimatedProfit  float64
	LastOpportunityTime   time.Time
	Mutex                 sync.RWMutex
}

// TriangularPath represents a triangular arbitrage path
type TriangularPath struct {
	Name        string
	Step1Market string
	Step2Market string
	Step3Market string
}

// NewTriangularDetector creates a new triangular detector
func NewTriangularDetector(
	exchange common.Exchange,
	adapter adapters.ExchangeAdapter,
	marketDataManager adapters.MarketDataManager,
	repository *storage.TriangularRepository,
	config *TriangularConfig,
	logger *zap.Logger,
) *TriangularDetector {
	return &TriangularDetector{
		exchange:          exchange,
		adapter:           adapter,
		marketDataManager: marketDataManager,
		repository:        repository,
		config:            config,
		logger:            logger,
		stopChan:          make(chan struct{}),
		metrics:           &TriangularMetrics{},
	}
}

// Start starts the triangular detector
func (d *TriangularDetector) Start(ctx context.Context) error {
	d.logger.Info("Starting Triangular Arbitrage Detector",
		zap.String("exchange", string(d.exchange)))

	d.wg.Add(1)
	go d.detectLoop(ctx)

	d.logger.Info("Triangular Arbitrage Detector started successfully")
	return nil
}

// Stop stops the triangular detector
func (d *TriangularDetector) Stop() error {
	d.logger.Info("Stopping Triangular Arbitrage Detector")
	close(d.stopChan)
	d.wg.Wait()
	d.logger.Info("Triangular Arbitrage Detector stopped")
	return nil
}

// detectLoop continuously detects triangular arbitrage opportunities
func (d *TriangularDetector) detectLoop(ctx context.Context) {
	defer d.wg.Done()

	ticker := time.NewTicker(d.config.UpdateInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-d.stopChan:
			return
		case <-ticker.C:
			d.checkTriangularOpportunities(ctx)
		}
	}
}

// checkTriangularOpportunities checks for triangular arbitrage opportunities
func (d *TriangularDetector) checkTriangularOpportunities(ctx context.Context) {
	// Common triangular paths for major pairs
	paths := []TriangularPath{
		{"USDT→BTC→ETH→USDT", "BTC/USDT", "ETH/BTC", "ETH/USDT"},
		{"USDT→BTC→BNB→USDT", "BTC/USDT", "BNB/BTC", "BNB/USDT"},
		{"USDT→ETH→BNB→USDT", "ETH/USDT", "BNB/ETH", "BNB/USDT"},
		{"USDT→BTC→SOL→USDT", "BTC/USDT", "SOL/BTC", "SOL/USDT"},
		{"USDT→ETH→SOL→USDT", "ETH/USDT", "SOL/ETH", "SOL/USDT"},
		{"USDT→BNB→ETH→USDT", "BNB/USDT", "ETH/BNB", "ETH/USDT"},
		{"USDT→BTC→XRP→USDT", "BTC/USDT", "XRP/BTC", "XRP/USDT"},
		{"USDT→ETH→XRP→USDT", "ETH/USDT", "XRP/ETH", "XRP/USDT"},
		{"USDT→BTC→ADA→USDT", "BTC/USDT", "ADA/BTC", "ADA/USDT"},
		{"USDT→ETH→ADA→USDT", "ETH/USDT", "ADA/ETH", "ADA/USDT"},
	}

	// Check each path
	for _, path := range paths {
		d.checkPath(ctx, path)
	}
}

// checkPath checks a specific triangular path for arbitrage opportunities
func (d *TriangularDetector) checkPath(ctx context.Context, path TriangularPath) {
	// Get orderbooks for all three markets
	book1, err1 := d.marketDataManager.GetOrderbook(d.exchange, path.Step1Market)
	book2, err2 := d.marketDataManager.GetOrderbook(d.exchange, path.Step2Market)
	book3, err3 := d.marketDataManager.GetOrderbook(d.exchange, path.Step3Market)

	if err1 != nil || err2 != nil || err3 != nil {
		// Markets not available, skip silently
		return
	}

	if len(book1.Asks) == 0 || len(book2.Asks) == 0 || len(book3.Bids) == 0 {
		return
	}

	// Calculate triangular arbitrage
	startAmount := d.config.StartAmount
	feeRate := d.config.FeeRate

	// Step 1: USDT → Asset1 (buy at ask price)
	price1 := book1.Asks[0].Price
	amount1 := startAmount / price1
	amount1AfterFee := amount1 * (1 - feeRate)

	// Step 2: Asset1 → Asset2 (buy at ask price)
	price2 := book2.Asks[0].Price
	amount2 := amount1AfterFee / price2
	amount2AfterFee := amount2 * (1 - feeRate)

	// Step 3: Asset2 → USDT (sell at bid price)
	price3 := book3.Bids[0].Price
	finalAmount := amount2AfterFee * price3
	finalAmountAfterFee := finalAmount * (1 - feeRate)

	profit := finalAmountAfterFee - startAmount
	profitPercent := (profit / startAmount) * 100

	// Check if profitable
	if profitPercent < d.config.MinProfitPct {
		return
	}

	// Create opportunity
	opportunity := &storage.TriangularOpportunity{
		OpportunityID:      d.generateOpportunityID(path.Name),
		Exchange:           string(d.exchange),
		PathName:           path.Name,
		Step1Market:        path.Step1Market,
		Step1Side:          "BUY",
		Step1Price:         price1,
		Step2Market:        path.Step2Market,
		Step2Side:          "BUY",
		Step2Price:         price2,
		Step3Market:        path.Step3Market,
		Step3Side:          "SELL",
		Step3Price:         price3,
		StartAmount:        startAmount,
		EndAmount:          finalAmountAfterFee,
		EstimatedProfit:    profit,
		EstimatedProfitPct: profitPercent,
		Confidence:         1.0,
		Executed:           false,
		CreatedAt:          time.Now(),
	}

	// Log opportunity
	d.logger.Info("🔺 Triangular Arbitrage Opportunity Detected",
		zap.String("exchange", string(d.exchange)),
		zap.String("path", path.Name),
		zap.Float64("start_amount", startAmount),
		zap.Float64("end_amount", finalAmountAfterFee),
		zap.Float64("profit_usdt", profit),
		zap.Float64("profit_pct", profitPercent),
		zap.Float64("step1_price", price1),
		zap.Float64("step2_price", price2),
		zap.Float64("step3_price", price3))

	// Save to database
	saveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := d.repository.Create(saveCtx, opportunity); err != nil {
		d.logger.Warn("Failed to save triangular opportunity",
			zap.String("opportunityID", opportunity.OpportunityID),
			zap.Error(err))
	} else {
		d.logger.Info("✅ Triangular opportunity saved to database",
			zap.String("opportunityID", opportunity.OpportunityID))
	}

	// Update metrics
	d.updateMetrics(opportunity)
}

// generateOpportunityID generates a unique opportunity ID
func (d *TriangularDetector) generateOpportunityID(pathName string) string {
	timestamp := time.Now().Unix()
	return fmt.Sprintf("tri-%s-%s-%d", d.exchange, pathName, timestamp)
}

// updateMetrics updates detector metrics
func (d *TriangularDetector) updateMetrics(opportunity *storage.TriangularOpportunity) {
	d.metrics.Mutex.Lock()
	defer d.metrics.Mutex.Unlock()

	d.metrics.OpportunitiesDetected++
	d.metrics.TotalEstimatedProfit += opportunity.EstimatedProfit
	d.metrics.LastOpportunityTime = opportunity.CreatedAt
}

// GetMetrics returns detector metrics
func (d *TriangularDetector) GetMetrics() map[string]interface{} {
	d.metrics.Mutex.RLock()
	defer d.metrics.Mutex.RUnlock()

	return map[string]interface{}{
		"opportunities_detected": d.metrics.OpportunitiesDetected,
		"total_estimated_profit": d.metrics.TotalEstimatedProfit,
		"last_opportunity_time":  d.metrics.LastOpportunityTime,
	}
}
