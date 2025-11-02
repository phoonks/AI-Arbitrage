package detector

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

// MockMarketDataManager implements the MarketDataManager interface for testing
type MockMarketDataManager struct {
	orderbooks map[string]map[common.Exchange]*common.OrderbookSnapshot
	connected  map[common.Exchange]bool
}

func NewMockMarketDataManager() *MockMarketDataManager {
	return &MockMarketDataManager{
		orderbooks: make(map[string]map[common.Exchange]*common.OrderbookSnapshot),
		connected:  make(map[common.Exchange]bool),
	}
}

func (m *MockMarketDataManager) Subscribe(ctx context.Context, exchange common.Exchange, symbol string) error {
	return nil
}

func (m *MockMarketDataManager) GetOrderbook(exchange common.Exchange, symbol string) (*common.OrderbookSnapshot, error) {
	if m.orderbooks[symbol] == nil {
		return nil, fmt.Errorf("no orderbook data for symbol: %s", symbol)
	}

	snapshot, exists := m.orderbooks[symbol][exchange]
	if !exists {
		return nil, fmt.Errorf("no orderbook data for exchange: %s", exchange)
	}

	return snapshot, nil
}

func (m *MockMarketDataManager) GetTopOfBook(exchange common.Exchange, symbol string) (bestBid, bestAsk float64, err error) {
	orderbook, err := m.GetOrderbook(exchange, symbol)
	if err != nil {
		return 0, 0, err
	}

	if len(orderbook.Bids) == 0 || len(orderbook.Asks) == 0 {
		return 0, 0, fmt.Errorf("insufficient orderbook data")
	}

	bestBid = orderbook.Bids[0].Price
	bestAsk = orderbook.Asks[0].Price

	return bestBid, bestAsk, nil
}

func (m *MockMarketDataManager) IsConnected(exchange common.Exchange) bool {
	return m.connected[exchange]
}

func (m *MockMarketDataManager) Close() error {
	return nil
}

func (m *MockMarketDataManager) SetOrderbook(exchange common.Exchange, symbol string, snapshot *common.OrderbookSnapshot) {
	if m.orderbooks[symbol] == nil {
		m.orderbooks[symbol] = make(map[common.Exchange]*common.OrderbookSnapshot)
	}
	m.orderbooks[symbol][exchange] = snapshot
}

func (m *MockMarketDataManager) SetConnected(exchange common.Exchange, connected bool) {
	m.connected[exchange] = connected
}

func TestDetector(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	mockMarketData := NewMockMarketDataManager()

	config := &Config{
		Symbols:                 []string{"BTC/USDT"},
		MinNetProfitPct:         0.2,
		MinTradeValueUSD:        100,
		MaxPctOfBalancePerTrade: 0.01,
		BookDepthLevels:         20,
		MaxBookLatencyMs:        1000,
		Exchanges:               []common.Exchange{common.ExchangeBinance, common.ExchangeBybit},
		BinanceFeeRate:          0.001,
		BybitFeeRate:            0.001,
		UpdateInterval:          1 * time.Second,
	}

	detector := NewDetector(mockMarketData, config, logger)

	// Test Start
	ctx := context.Background()
	err := detector.Start(ctx)
	if err != nil {
		t.Errorf("Failed to start detector: %v", err)
	}

	// Test Stop
	err = detector.Stop()
	if err != nil {
		t.Errorf("Failed to stop detector: %v", err)
	}
}

func TestDetectorConfig(t *testing.T) {
	config := &Config{
		Symbols:                 []string{"BTC/USDT", "ETH/USDT"},
		MinNetProfitPct:         0.25,
		MinTradeValueUSD:        200,
		MaxPctOfBalancePerTrade: 0.02,
		BookDepthLevels:         25,
		MaxBookLatencyMs:        500,
		Exchanges:               []common.Exchange{common.ExchangeBinance, common.ExchangeBybit},
		BinanceFeeRate:          0.0015,
		BybitFeeRate:            0.0015,
		UpdateInterval:          500 * time.Millisecond,
	}

	// Test config properties
	if len(config.Symbols) != 2 {
		t.Errorf("Expected 2 symbols, got %d", len(config.Symbols))
	}

	if config.MinNetProfitPct != 0.25 {
		t.Errorf("Expected MinNetProfitPct 0.25, got %f", config.MinNetProfitPct)
	}

	if config.MinTradeValueUSD != 200 {
		t.Errorf("Expected MinTradeValueUSD 200, got %f", config.MinTradeValueUSD)
	}

	if config.BinanceFeeRate != 0.0015 {
		t.Errorf("Expected BinanceFeeRate 0.0015, got %f", config.BinanceFeeRate)
	}

	if config.UpdateInterval != 500*time.Millisecond {
		t.Errorf("Expected UpdateInterval 500ms, got %v", config.UpdateInterval)
	}
}

func TestCalculateNetProfit(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	detector := &Detector{
		logger: logger,
	}

	// Test profitable trade
	buyPrice := 50000.0
	sellPrice := 50100.0
	volume := 1.0
	buyFeeRate := 0.001
	sellFeeRate := 0.001

	netProfit, netProfitPct := detector.calculateNetProfit(buyPrice, sellPrice, volume, buyFeeRate, sellFeeRate)

	expectedGrossProfit := (sellPrice - buyPrice) * volume
	expectedFees := (buyPrice * volume * buyFeeRate) + (sellPrice * volume * sellFeeRate)
	expectedNetProfit := expectedGrossProfit - expectedFees
	expectedNetProfitPct := (expectedNetProfit / (buyPrice * volume)) * 100

	if netProfit != expectedNetProfit {
		t.Errorf("Expected net profit %f, got %f", expectedNetProfit, netProfit)
	}

	if netProfitPct != expectedNetProfitPct {
		t.Errorf("Expected net profit percentage %f, got %f", expectedNetProfitPct, netProfitPct)
	}

	// Test unprofitable trade
	buyPrice = 50000.0
	sellPrice = 49900.0
	volume = 1.0

	netProfit, netProfitPct = detector.calculateNetProfit(buyPrice, sellPrice, volume, buyFeeRate, sellFeeRate)

	if netProfit >= 0 {
		t.Errorf("Expected negative net profit for unprofitable trade, got %f", netProfit)
	}

	if netProfitPct >= 0 {
		t.Errorf("Expected negative net profit percentage for unprofitable trade, got %f", netProfitPct)
	}
}

func TestWalkOrderbook(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	detector := &Detector{
		logger: logger,
	}

	// Test walking asks (buy side)
	asks := []common.PriceLevel{
		{Price: 50000.0, Quantity: 1.0},
		{Price: 50001.0, Quantity: 2.0},
		{Price: 50002.0, Quantity: 1.5},
		{Price: 50010.0, Quantity: 3.0},
	}

	targetPrice := 50002.0
	volume := detector.walkOrderbook(asks, targetPrice, true) // isBuy = true

	expectedVolume := 1.0 + 2.0 + 1.5 // Should include first 3 levels
	if volume != expectedVolume {
		t.Errorf("Expected volume %f, got %f", expectedVolume, volume)
	}

	// Test walking bids (sell side)
	bids := []common.PriceLevel{
		{Price: 50000.0, Quantity: 1.0},
		{Price: 49999.0, Quantity: 2.0},
		{Price: 49998.0, Quantity: 1.5},
		{Price: 49990.0, Quantity: 3.0},
	}

	targetPrice = 49998.0
	volume = detector.walkOrderbook(bids, targetPrice, false) // isBuy = false

	expectedVolume = 1.0 + 2.0 + 1.5 // Should include first 3 levels
	if volume != expectedVolume {
		t.Errorf("Expected volume %f, got %f", expectedVolume, volume)
	}
}

func TestEstimateSlippage(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	detector := &Detector{
		logger: logger,
	}

	// Test slippage estimation
	exchange := common.ExchangeBinance
	volume := 1.0

	slippage := detector.estimateSlippage(exchange, volume)

	if slippage <= 0 {
		t.Errorf("Expected positive slippage, got %f", slippage)
	}

	// Test with larger volume
	volume = 10.0
	slippage2 := detector.estimateSlippage(exchange, volume)

	if slippage2 <= slippage {
		t.Errorf("Expected higher slippage for larger volume, got %f vs %f", slippage2, slippage)
	}
}

func TestCalculateConfidence(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	mockMarketData := NewMockMarketDataManager()
	detector := &Detector{
		logger:            logger,
		marketDataManager: mockMarketData,
	}

	symbol := "BTC/USDT"
	buyExchange := common.ExchangeBinance
	sellExchange := common.ExchangeBybit

	// Test with both exchanges connected
	mockMarketData.SetConnected(buyExchange, true)
	mockMarketData.SetConnected(sellExchange, true)

	confidence := detector.calculateConfidence(symbol, buyExchange, sellExchange)

	if confidence <= 0 || confidence > 1 {
		t.Errorf("Expected confidence between 0 and 1, got %f", confidence)
	}

	// Test with one exchange disconnected
	mockMarketData.SetConnected(buyExchange, false)
	mockMarketData.SetConnected(sellExchange, true)

	confidence2 := detector.calculateConfidence(symbol, buyExchange, sellExchange)

	if confidence2 >= confidence {
		t.Errorf("Expected lower confidence with disconnected exchange, got %f vs %f", confidence2, confidence)
	}
}

func TestGenerateOpportunityID(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	detector := &Detector{
		logger: logger,
	}

	symbol := "BTC/USDT"
	direction := common.ArbDirectionBinanceBuyBybitSell

	id1 := detector.generateOpportunityID(symbol, direction)
	id2 := detector.generateOpportunityID(symbol, direction)

	// IDs should be different (timestamp-based)
	if id1 == id2 {
		t.Errorf("Expected different IDs, got same ID: %s", id1)
	}

	// IDs should contain symbol and direction
	if !strings.Contains(id1, symbol) {
		t.Errorf("Expected ID to contain symbol %s, got %s", symbol, id1)
	}

	if !strings.Contains(id1, string(direction)) {
		t.Errorf("Expected ID to contain direction %s, got %s", direction, id1)
	}
}

func TestMetrics(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	detector := &Detector{
		logger:  logger,
		metrics: &Metrics{},
	}

	// Test initial metrics
	metrics := detector.GetMetrics()

	if metrics["opportunities_detected"] != int64(0) {
		t.Errorf("Expected 0 opportunities detected, got %v", metrics["opportunities_detected"])
	}

	if metrics["total_profit"] != float64(0) {
		t.Errorf("Expected 0 total profit, got %v", metrics["total_profit"])
	}

	// Test updating metrics
	opportunity := common.ArbitrageOpportunity{
		ID:                    "test-opportunity-1",
		Symbol:                "BTC/USDT",
		Direction:             common.ArbDirectionBinanceBuyBybitSell,
		EstimatedNetProfit:    100.0,
		EstimatedNetProfitPct: 0.2,
		ExecutableVolume:      1.0,
		CreatedAt:             time.Now(),
	}

	detector.updateMetrics(opportunity)

	metrics = detector.GetMetrics()

	if metrics["opportunities_detected"] != int64(1) {
		t.Errorf("Expected 1 opportunity detected, got %v", metrics["opportunities_detected"])
	}

	if metrics["total_profit"] != float64(100.0) {
		t.Errorf("Expected 100.0 total profit, got %v", metrics["total_profit"])
	}
}

func TestOpportunitySubscription(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	detector := &Detector{
		logger: logger,
	}

	// Create opportunity channel
	ch := make(chan common.ArbitrageOpportunity, 10)

	// Subscribe to opportunities
	err := detector.SubscribeToOpportunities(ch)
	if err != nil {
		t.Errorf("Failed to subscribe to opportunities: %v", err)
	}

	// Create test opportunity
	opportunity := common.ArbitrageOpportunity{
		ID:                    "test-opportunity-1",
		Symbol:                "BTC/USDT",
		Direction:             common.ArbDirectionBinanceBuyBybitSell,
		EstimatedNetProfit:    50.0,
		EstimatedNetProfitPct: 0.1,
		ExecutableVolume:      0.5,
		CreatedAt:             time.Now(),
	}

	// Emit opportunity
	detector.emitOpportunity(opportunity)

	// Check if opportunity was received
	select {
	case receivedOpportunity := <-ch:
		if receivedOpportunity.ID != opportunity.ID {
			t.Errorf("Expected opportunity ID %s, got %s", opportunity.ID, receivedOpportunity.ID)
		}
		if receivedOpportunity.Symbol != opportunity.Symbol {
			t.Errorf("Expected symbol %s, got %s", opportunity.Symbol, receivedOpportunity.Symbol)
		}
		if receivedOpportunity.EstimatedNetProfit != opportunity.EstimatedNetProfit {
			t.Errorf("Expected profit %f, got %f", opportunity.EstimatedNetProfit, receivedOpportunity.EstimatedNetProfit)
		}
	case <-time.After(1 * time.Second):
		t.Error("Timeout waiting for opportunity")
	}
}

func TestArbitrageOpportunity(t *testing.T) {
	opportunity := common.ArbitrageOpportunity{
		ID:        "arb-BTC/USDT-BINANCE_BUY_BYBIT_SELL-1234567890",
		Symbol:    "BTC/USDT",
		Direction: common.ArbDirectionBinanceBuyBybitSell,
		Buy: common.ArbitrageLeg{
			Exchange:          common.ExchangeBinance,
			Price:             50000.0,
			ExecutableQty:     1.0,
			FeeRate:           0.001,
			EstimatedSlippage: 0.001,
		},
		Sell: common.ArbitrageLeg{
			Exchange:          common.ExchangeBybit,
			Price:             50100.0,
			ExecutableQty:     1.0,
			FeeRate:           0.001,
			EstimatedSlippage: 0.001,
		},
		EstimatedNetProfit:    95.0,
		EstimatedNetProfitPct: 0.19,
		ExecutableVolume:      1.0,
		Confidence:            0.9,
		CreatedAt:             time.Now(),
	}

	// Test opportunity properties
	if opportunity.ID == "" {
		t.Error("Expected non-empty ID")
	}

	if opportunity.Symbol != "BTC/USDT" {
		t.Errorf("Expected symbol BTC/USDT, got %s", opportunity.Symbol)
	}

	if opportunity.Direction != common.ArbDirectionBinanceBuyBybitSell {
		t.Errorf("Expected direction BINANCE_BUY_BYBIT_SELL, got %s", opportunity.Direction)
	}

	if opportunity.Buy.Exchange != common.ExchangeBinance {
		t.Errorf("Expected buy exchange Binance, got %s", opportunity.Buy.Exchange)
	}

	if opportunity.Sell.Exchange != common.ExchangeBybit {
		t.Errorf("Expected sell exchange Bybit, got %s", opportunity.Sell.Exchange)
	}

	if opportunity.EstimatedNetProfit <= 0 {
		t.Errorf("Expected positive net profit, got %f", opportunity.EstimatedNetProfit)
	}

	if opportunity.Confidence <= 0 || opportunity.Confidence > 1 {
		t.Errorf("Expected confidence between 0 and 1, got %f", opportunity.Confidence)
	}
}

func TestArbitrageLeg(t *testing.T) {
	leg := common.ArbitrageLeg{
		Exchange:          common.ExchangeBinance,
		Price:             50000.0,
		ExecutableQty:     1.5,
		FeeRate:           0.001,
		EstimatedSlippage: 0.0005,
	}

	// Test leg properties
	if leg.Exchange != common.ExchangeBinance {
		t.Errorf("Expected exchange Binance, got %s", leg.Exchange)
	}

	if leg.Price != 50000.0 {
		t.Errorf("Expected price 50000.0, got %f", leg.Price)
	}

	if leg.ExecutableQty != 1.5 {
		t.Errorf("Expected executable quantity 1.5, got %f", leg.ExecutableQty)
	}

	if leg.FeeRate != 0.001 {
		t.Errorf("Expected fee rate 0.001, got %f", leg.FeeRate)
	}

	if leg.EstimatedSlippage != 0.0005 {
		t.Errorf("Expected estimated slippage 0.0005, got %f", leg.EstimatedSlippage)
	}
}
