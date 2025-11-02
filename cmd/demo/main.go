package main

import (
	"context"
	"log"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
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

	logger.Info("Starting Exchange Adapters Demo")

	// Create adapter factory
	factory := adapters.NewAdapterFactory(logger)

	// Create Binance adapter (with test credentials)
	binanceConfig := adapters.BinanceConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
		BaseURL:   "https://api.binance.com",
		WSBaseURL: "wss://stream.binance.com:9443/ws",
		Testnet:   false,
	}

	binanceAdapter, err := factory.CreateBinanceAdapter(binanceConfig)
	if err != nil {
		logger.Fatal("Failed to create Binance adapter", zap.Error(err))
	}

	// Create Bybit adapter (with test credentials)
	bybitConfig := adapters.BybitConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
		BaseURL:   "https://api.bybit.com",
		WSBaseURL: "wss://stream.bybit.com/v5/public/spot",
		Testnet:   false,
	}

	bybitAdapter, err := factory.CreateBybitAdapter(bybitConfig)
	if err != nil {
		logger.Fatal("Failed to create Bybit adapter", zap.Error(err))
	}

	// Test basic functionality
	ctx := context.Background()

	// Test orderbook snapshots
	logger.Info("Testing orderbook snapshots...")

	binanceSnapshot, err := binanceAdapter.GetSnapshot(ctx, "BTC/USDT")
	if err != nil {
		logger.Warn("Binance snapshot failed (expected without real API keys)", zap.Error(err))
	} else {
		logger.Info("Binance snapshot successful",
			zap.String("symbol", binanceSnapshot.Symbol),
			zap.Int("bids_count", len(binanceSnapshot.Bids)),
			zap.Int("asks_count", len(binanceSnapshot.Asks)))
	}

	bybitSnapshot, err := bybitAdapter.GetSnapshot(ctx, "BTC/USDT")
	if err != nil {
		logger.Warn("Bybit snapshot failed (expected without real API keys)", zap.Error(err))
	} else {
		logger.Info("Bybit snapshot successful",
			zap.String("symbol", bybitSnapshot.Symbol),
			zap.Int("bids_count", len(bybitSnapshot.Bids)),
			zap.Int("asks_count", len(bybitSnapshot.Asks)))
	}

	// Test order placement
	logger.Info("Testing order placement...")

	order := common.Order{
		ClientOrderID: "demo-order-123",
		Symbol:        "BTC/USDT",
		Side:          common.OrderSideBuy,
		Type:          common.OrderTypeLimitIOC,
		Quantity:      0.001,
		Price:         50000.0,
	}

	binanceOrderResp, err := binanceAdapter.PlaceOrder(ctx, order)
	if err != nil {
		logger.Warn("Binance order placement failed (expected without real API keys)", zap.Error(err))
	} else {
		logger.Info("Binance order placed successfully",
			zap.String("order_id", binanceOrderResp.OrderID),
			zap.String("status", string(binanceOrderResp.Status)))
	}

	bybitOrderResp, err := bybitAdapter.PlaceOrder(ctx, order)
	if err != nil {
		logger.Warn("Bybit order placement failed (expected without real API keys)", zap.Error(err))
	} else {
		logger.Info("Bybit order placed successfully",
			zap.String("order_id", bybitOrderResp.OrderID),
			zap.String("status", string(bybitOrderResp.Status)))
	}

	// Test balance retrieval
	logger.Info("Testing balance retrieval...")

	binanceBalances, err := binanceAdapter.GetBalance(ctx)
	if err != nil {
		logger.Warn("Binance balance retrieval failed (expected without real API keys)", zap.Error(err))
	} else {
		logger.Info("Binance balances retrieved", zap.Int("count", len(binanceBalances)))
	}

	bybitBalances, err := bybitAdapter.GetBalance(ctx)
	if err != nil {
		logger.Warn("Bybit balance retrieval failed (expected without real API keys)", zap.Error(err))
	} else {
		logger.Info("Bybit balances retrieved", zap.Int("count", len(bybitBalances)))
	}

	// Test WebSocket subscription (will fail without real connection)
	logger.Info("Testing WebSocket subscription...")

	orderbookChan := make(chan common.OrderbookEvent, 10)

	err = binanceAdapter.SubscribeOrderbook(ctx, "BTC/USDT", orderbookChan)
	if err != nil {
		logger.Warn("Binance WebSocket subscription failed (expected without real connection)", zap.Error(err))
	} else {
		logger.Info("Binance WebSocket subscription successful")

		// Wait for a few seconds to see if we get any events
		timeout := time.After(3 * time.Second)
		select {
		case event := <-orderbookChan:
			logger.Info("Received orderbook event",
				zap.String("exchange", string(event.Exchange)),
				zap.String("symbol", event.Symbol),
				zap.Int("bids_count", len(event.Bids)),
				zap.Int("asks_count", len(event.Asks)))
		case <-timeout:
			logger.Info("No orderbook events received within timeout (expected without real connection)")
		}
	}

	// Cleanup
	logger.Info("Cleaning up adapters...")

	if err := binanceAdapter.Close(); err != nil {
		logger.Error("Failed to close Binance adapter", zap.Error(err))
	}

	if err := bybitAdapter.Close(); err != nil {
		logger.Error("Failed to close Bybit adapter", zap.Error(err))
	}

	logger.Info("Exchange Adapters Demo completed successfully!")
}
