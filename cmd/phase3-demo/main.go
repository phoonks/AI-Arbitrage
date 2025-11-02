package main

import (
	"context"
	"log"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/internal/detector"
	"github.com/ai-arbitrage/spot-arbitrage/internal/marketdata"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

func main() {
	// Initialize logger
	logger, err := common.NewLogger()
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer logger.Sync()

	logger.Info("Starting Phase 3 Demo: Market Data & Detector")

	// Create mock adapters for demonstration
	mockAdapters := make(map[common.Exchange]adapters.ExchangeAdapter)

	// Create mock orderbook data
	mockOrderbooks := createMockOrderbooks()

	// Create Market Data Manager
	marketDataConfig := &marketdata.Config{
		BookDepthLevels:  20,
		MaxBookLatencyMs: 1000,
		ResyncInterval:   5 * time.Second,
		Symbols:          []string{"BTC/USDT", "ETH/USDT"},
		Exchanges:        []common.Exchange{common.ExchangeBinance, common.ExchangeBybit},
	}

	marketDataManager := marketdata.NewManager(mockAdapters, marketDataConfig, logger)

	// Create Opportunity Detector
	detectorConfig := &detector.Config{
		Symbols:                 []string{"BTC/USDT", "ETH/USDT"},
		MinNetProfitPct:         0.1,  // 0.1% minimum profit threshold
		MinTradeValueUSD:        50,   // $50 minimum trade value
		MaxPctOfBalancePerTrade: 0.01, // 1% of balance per trade
		BookDepthLevels:         20,
		MaxBookLatencyMs:        1000,
		Exchanges:               []common.Exchange{common.ExchangeBinance, common.ExchangeBybit},
		BinanceFeeRate:          0.001, // 0.1% fee
		BybitFeeRate:            0.001, // 0.1% fee
		UpdateInterval:          2 * time.Second,
	}

	opportunityDetector := detector.NewDetector(marketDataManager, detectorConfig, logger)

	// Create context
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Start Market Data Manager
	if err := marketDataManager.Start(ctx); err != nil {
		logger.Fatal("Failed to start market data manager", zap.Error(err))
	}
	logger.Info("Market Data Manager started successfully")

	// Start Opportunity Detector
	if err := opportunityDetector.Start(ctx); err != nil {
		logger.Fatal("Failed to start opportunity detector", zap.Error(err))
	}
	logger.Info("Opportunity Detector started successfully")

	// Subscribe to arbitrage opportunities
	opportunityChan := make(chan common.ArbitrageOpportunity, 100)
	if err := opportunityDetector.SubscribeToOpportunities(opportunityChan); err != nil {
		logger.Fatal("Failed to subscribe to opportunities", zap.Error(err))
	}

	// Start opportunity processing goroutine
	go processOpportunities(ctx, opportunityChan, logger)

	// Simulate market data updates
	go simulateMarketData(ctx, marketDataManager, mockOrderbooks, logger)

	// Wait for context to complete
	<-ctx.Done()
	logger.Info("Demo completed")

	// Stop components
	opportunityDetector.Stop()
	marketDataManager.Stop()
}

// createMockOrderbooks creates mock orderbook data for demonstration
func createMockOrderbooks() map[string]map[common.Exchange]*common.OrderbookSnapshot {
	orderbooks := make(map[string]map[common.Exchange]*common.OrderbookSnapshot)

	// BTC/USDT orderbooks
	orderbooks["BTC/USDT"] = make(map[common.Exchange]*common.OrderbookSnapshot)

	// Binance BTC/USDT (slightly higher prices)
	orderbooks["BTC/USDT"][common.ExchangeBinance] = &common.OrderbookSnapshot{
		Exchange: common.ExchangeBinance,
		Symbol:   "BTC/USDT",
		Bids: []common.PriceLevel{
			{Price: 50000.0, Quantity: 1.0},
			{Price: 49999.0, Quantity: 2.0},
			{Price: 49998.0, Quantity: 1.5},
			{Price: 49997.0, Quantity: 3.0},
			{Price: 49996.0, Quantity: 2.5},
		},
		Asks: []common.PriceLevel{
			{Price: 50001.0, Quantity: 1.2},
			{Price: 50002.0, Quantity: 2.1},
			{Price: 50003.0, Quantity: 1.8},
			{Price: 50004.0, Quantity: 3.2},
			{Price: 50005.0, Quantity: 2.7},
		},
		LastUpdateID: 12345,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
	}

	// Bybit BTC/USDT (slightly lower prices - creates arbitrage opportunity)
	orderbooks["BTC/USDT"][common.ExchangeBybit] = &common.OrderbookSnapshot{
		Exchange: common.ExchangeBybit,
		Symbol:   "BTC/USDT",
		Bids: []common.PriceLevel{
			{Price: 50020.0, Quantity: 1.1}, // Higher bid than Binance ask
			{Price: 50019.0, Quantity: 2.2},
			{Price: 50018.0, Quantity: 1.6},
			{Price: 50017.0, Quantity: 3.1},
			{Price: 50016.0, Quantity: 2.6},
		},
		Asks: []common.PriceLevel{
			{Price: 50021.0, Quantity: 1.3},
			{Price: 50022.0, Quantity: 2.3},
			{Price: 50023.0, Quantity: 1.9},
			{Price: 50024.0, Quantity: 3.3},
			{Price: 50025.0, Quantity: 2.8},
		},
		LastUpdateID: 67890,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
	}

	// ETH/USDT orderbooks
	orderbooks["ETH/USDT"] = make(map[common.Exchange]*common.OrderbookSnapshot)

	// Binance ETH/USDT
	orderbooks["ETH/USDT"][common.ExchangeBinance] = &common.OrderbookSnapshot{
		Exchange: common.ExchangeBinance,
		Symbol:   "ETH/USDT",
		Bids: []common.PriceLevel{
			{Price: 3000.0, Quantity: 5.0},
			{Price: 2999.0, Quantity: 10.0},
			{Price: 2998.0, Quantity: 7.5},
			{Price: 2997.0, Quantity: 15.0},
			{Price: 2996.0, Quantity: 12.5},
		},
		Asks: []common.PriceLevel{
			{Price: 3001.0, Quantity: 6.0},
			{Price: 3002.0, Quantity: 11.0},
			{Price: 3003.0, Quantity: 8.5},
			{Price: 3004.0, Quantity: 16.0},
			{Price: 3005.0, Quantity: 13.5},
		},
		LastUpdateID: 11111,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
	}

	// Bybit ETH/USDT (creates arbitrage opportunity)
	orderbooks["ETH/USDT"][common.ExchangeBybit] = &common.OrderbookSnapshot{
		Exchange: common.ExchangeBybit,
		Symbol:   "ETH/USDT",
		Bids: []common.PriceLevel{
			{Price: 3010.0, Quantity: 5.5}, // Higher bid than Binance ask
			{Price: 3009.0, Quantity: 11.0},
			{Price: 3008.0, Quantity: 8.0},
			{Price: 3007.0, Quantity: 16.5},
			{Price: 3006.0, Quantity: 13.0},
		},
		Asks: []common.PriceLevel{
			{Price: 3011.0, Quantity: 6.5},
			{Price: 3012.0, Quantity: 12.0},
			{Price: 3013.0, Quantity: 9.0},
			{Price: 3014.0, Quantity: 17.0},
			{Price: 3015.0, Quantity: 14.0},
		},
		LastUpdateID: 22222,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
	}

	return orderbooks
}

// simulateMarketData simulates market data updates
func simulateMarketData(ctx context.Context, manager *marketdata.Manager, orderbooks map[string]map[common.Exchange]*common.OrderbookSnapshot, logger *zap.Logger) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Simulate price movements
			for symbol, exchanges := range orderbooks {
				for exchange, snapshot := range exchanges {
					// Add small random price movements
					priceChange := 0.1 // Small price change

					// Update bids
					for i := range snapshot.Bids {
						snapshot.Bids[i].Price += priceChange
					}

					// Update asks
					for i := range snapshot.Asks {
						snapshot.Asks[i].Price += priceChange
					}

					// Update timestamp
					snapshot.Timestamp = time.Now()
					snapshot.SourceTime = time.Now()
					snapshot.LastUpdateID++

					logger.Debug("Simulated market data update",
						zap.String("symbol", symbol),
						zap.String("exchange", string(exchange)),
						zap.Float64("top_bid", snapshot.Bids[0].Price),
						zap.Float64("top_ask", snapshot.Asks[0].Price))
				}
			}
		}
	}
}

// processOpportunities processes arbitrage opportunities
func processOpportunities(ctx context.Context, opportunityChan <-chan common.ArbitrageOpportunity, logger *zap.Logger) {
	logger.Info("Starting opportunity processor")

	opportunityCount := 0

	for {
		select {
		case <-ctx.Done():
			logger.Info("Opportunity processor stopped")
			return
		case opportunity := <-opportunityChan:
			opportunityCount++

			logger.Info("🎯 ARBITRAGE OPPORTUNITY DETECTED!",
				zap.Int("count", opportunityCount),
				zap.String("id", opportunity.ID),
				zap.String("symbol", opportunity.Symbol),
				zap.String("direction", string(opportunity.Direction)),
				zap.Float64("buy_price", opportunity.Buy.Price),
				zap.Float64("sell_price", opportunity.Sell.Price),
				zap.Float64("net_profit", opportunity.EstimatedNetProfit),
				zap.Float64("net_profit_pct", opportunity.EstimatedNetProfitPct),
				zap.Float64("executable_volume", opportunity.ExecutableVolume),
				zap.Float64("confidence", opportunity.Confidence),
				zap.String("buy_exchange", string(opportunity.Buy.Exchange)),
				zap.String("sell_exchange", string(opportunity.Sell.Exchange)))

			// Calculate potential profit
			tradeValue := opportunity.ExecutableVolume * opportunity.Buy.Price
			logger.Info("💰 Profit Analysis",
				zap.Float64("trade_value_usd", tradeValue),
				zap.Float64("profit_usd", opportunity.EstimatedNetProfit),
				zap.Float64("profit_percentage", opportunity.EstimatedNetProfitPct),
				zap.Float64("buy_fee", opportunity.Buy.Price*opportunity.ExecutableVolume*opportunity.Buy.FeeRate),
				zap.Float64("sell_fee", opportunity.Sell.Price*opportunity.ExecutableVolume*opportunity.Sell.FeeRate))

			// In Phase 4, this would trigger the execution engine
			logger.Info("📝 Opportunity logged (execution will be implemented in Phase 4)",
				zap.String("id", opportunity.ID))
		}
	}
}
