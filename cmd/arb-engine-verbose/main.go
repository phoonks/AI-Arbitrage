package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
	"github.com/ai-arbitrage/spot-arbitrage/internal/detector"
	"github.com/ai-arbitrage/spot-arbitrage/internal/marketdata"
	"github.com/ai-arbitrage/spot-arbitrage/internal/metrics"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

func main() {
	fmt.Println("🚀 Starting AI Arbitrage Engine...")

	// Initialize logger
	logger, err := common.NewLogger()
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer logger.Sync()

	fmt.Println("✅ Logger initialized")

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("❌ Failed to load configuration: %v\n", err)
		return
	}
	fmt.Println("✅ Configuration loaded")

	// Initialize metrics
	metrics.Init()
	fmt.Println("✅ Metrics initialized")

	// Create adapter factory
	adapterFactory := adapters.NewAdapterFactory(logger)

	// Initialize exchange adapters
	var exchangeAdapters []adapters.ExchangeAdapter

	if cfg.Exchanges.Binance.Enabled {
		fmt.Println("🔧 Creating Binance adapter...")
		binanceConfig := adapters.BinanceConfig{
			APIKey:    cfg.Exchanges.Binance.APIKey,
			SecretKey: cfg.Exchanges.Binance.SecretKey,
			BaseURL:   cfg.Exchanges.Binance.BaseURL,
			WSBaseURL: cfg.Exchanges.Binance.WSBaseURL,
			Testnet:   cfg.Exchanges.Binance.Testnet,
		}

		binanceAdapter, err := adapterFactory.CreateBinanceAdapter(binanceConfig)
		if err != nil {
			fmt.Printf("❌ Failed to create Binance adapter: %v\n", err)
			return
		}
		exchangeAdapters = append(exchangeAdapters, binanceAdapter)
		fmt.Println("✅ Binance adapter created")
	}

	if cfg.Exchanges.Bybit.Enabled {
		fmt.Println("🔧 Creating Bybit adapter...")
		bybitConfig := adapters.BybitConfig{
			APIKey:    cfg.Exchanges.Bybit.APIKey,
			SecretKey: cfg.Exchanges.Bybit.SecretKey,
			BaseURL:   cfg.Exchanges.Bybit.BaseURL,
			WSBaseURL: cfg.Exchanges.Bybit.WSBaseURL,
			Testnet:   cfg.Exchanges.Bybit.Testnet,
		}

		bybitAdapter, err := adapterFactory.CreateBybitAdapter(bybitConfig)
		if err != nil {
			fmt.Printf("❌ Failed to create Bybit adapter: %v\n", err)
			return
		}
		exchangeAdapters = append(exchangeAdapters, bybitAdapter)
		fmt.Println("✅ Bybit adapter created")
	}

	fmt.Printf("✅ Created %d exchange adapters\n", len(exchangeAdapters))

	// Test adapter connectivity
	fmt.Println("🔍 Testing adapter connectivity...")
	for _, adapter := range exchangeAdapters {
		fmt.Printf("Testing %s adapter...\n", adapter.GetName())

		// Test basic functionality
		testCtx, testCancel := context.WithTimeout(context.Background(), 10*time.Second)

		// Test balance retrieval (will fail without real API keys, but tests the interface)
		_, err := adapter.GetBalance(testCtx)
		if err != nil {
			fmt.Printf("⚠️  Balance retrieval failed for %s (expected without real API keys)\n", adapter.GetName())
		} else {
			fmt.Printf("✅ Balance retrieval successful for %s\n", adapter.GetName())
		}

		testCancel()
	}

	// Create main context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	fmt.Println("🔧 Initializing Market Data Manager...")

	// Initialize Market Data Manager
	marketDataConfig := &marketdata.Config{
		BookDepthLevels:  cfg.Trading.BookDepthLevels,
		MaxBookLatencyMs: cfg.Trading.MaxBookLatencyMs,
		ResyncInterval:   5 * time.Second,
		Symbols:          cfg.Trading.Symbols,
		Exchanges:        []common.Exchange{common.ExchangeBinance, common.ExchangeBybit},
	}

	// Create adapter map for market data manager
	adapterMap := make(map[common.Exchange]adapters.ExchangeAdapter)
	for _, adapter := range exchangeAdapters {
		adapterMap[adapter.GetName()] = adapter
	}

	marketDataManager := marketdata.NewManager(adapterMap, marketDataConfig, logger)

	// Start Market Data Manager
	if err := marketDataManager.Start(ctx); err != nil {
		fmt.Printf("❌ Failed to start market data manager: %v\n", err)
		return
	}
	fmt.Println("✅ Market Data Manager started")

	fmt.Println("🔧 Initializing Opportunity Detector...")

	// Initialize Opportunity Detector
	detectorConfig := &detector.Config{
		Symbols:                 cfg.Trading.Symbols,
		MinNetProfitPct:         cfg.Trading.MinNetProfitPct,
		MinTradeValueUSD:        cfg.Trading.MinTradeValueUSD,
		MaxPctOfBalancePerTrade: cfg.Trading.MaxPctOfBalancePerTrade,
		BookDepthLevels:         cfg.Trading.BookDepthLevels,
		MaxBookLatencyMs:        cfg.Trading.MaxBookLatencyMs,
		Exchanges:               []common.Exchange{common.ExchangeBinance, common.ExchangeBybit},
		BinanceFeeRate:          cfg.Exchanges.Binance.FeeRate,
		BybitFeeRate:            cfg.Exchanges.Bybit.FeeRate,
		UpdateInterval:          1 * time.Second,
	}

	opportunityDetector := detector.NewDetector(marketDataManager, detectorConfig, logger)

	// Start Opportunity Detector
	if err := opportunityDetector.Start(ctx); err != nil {
		fmt.Printf("❌ Failed to start opportunity detector: %v\n", err)
		return
	}
	fmt.Println("✅ Opportunity Detector started")

	// Subscribe to arbitrage opportunities
	opportunityChan := make(chan common.ArbitrageOpportunity, 100)
	if err := opportunityDetector.SubscribeToOpportunities(opportunityChan); err != nil {
		fmt.Printf("❌ Failed to subscribe to opportunities: %v\n", err)
		return
	}
	fmt.Println("✅ Subscribed to arbitrage opportunities")

	// Start opportunity processing goroutine
	go processOpportunities(ctx, opportunityChan, logger)
	fmt.Println("✅ Started opportunity processor")

	// Start health endpoint
	go startHealthServer(cfg.Server.Port, logger)
	fmt.Printf("✅ Started health server on port %d\n", cfg.Server.Port)

	fmt.Println("🎉 Arbitrage engine initialized successfully!")
	fmt.Println("📊 Monitoring for arbitrage opportunities...")
	fmt.Println("🌐 Health endpoint available at: http://localhost:8080/ping")
	fmt.Println("📈 Metrics available at: http://localhost:8080/metrics")
	fmt.Println("⏹️  Press Ctrl+C to stop")

	// Wait for shutdown signal
	<-sigChan
	fmt.Println("\n🛑 Received shutdown signal, gracefully shutting down...")

	cancel()

	// Stop Opportunity Detector
	fmt.Println("🛑 Stopping Opportunity Detector...")
	if err := opportunityDetector.Stop(); err != nil {
		fmt.Printf("❌ Failed to stop opportunity detector: %v\n", err)
	}

	// Stop Market Data Manager
	fmt.Println("🛑 Stopping Market Data Manager...")
	if err := marketDataManager.Stop(); err != nil {
		fmt.Printf("❌ Failed to stop market data manager: %v\n", err)
	}

	// Close all exchange adapters
	fmt.Println("🛑 Closing exchange adapters...")
	for _, adapter := range exchangeAdapters {
		fmt.Printf("Closing %s adapter...\n", adapter.GetName())
		if err := adapter.Close(); err != nil {
			fmt.Printf("❌ Failed to close %s adapter: %v\n", adapter.GetName(), err)
		}
	}

	// Give components time to cleanup
	time.Sleep(2 * time.Second)
	fmt.Println("✅ Shutdown complete")
}

func startHealthServer(port int, logger *zap.Logger) {
	mux := http.NewServeMux()

	// Health check endpoint
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"status":"ok","timestamp":"%s"}`, time.Now().UTC().Format(time.RFC3339))
	})

	// Metrics endpoint
	mux.Handle("/metrics", metrics.Handler())

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: mux,
	}

	logger.Info("Starting health server", zap.Int("port", port))

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("Health server failed", zap.Error(err))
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

			fmt.Printf("\n🎯 ARBITRAGE OPPORTUNITY DETECTED! (#%d)\n", opportunityCount)
			fmt.Printf("   ID: %s\n", opportunity.ID)
			fmt.Printf("   Symbol: %s\n", opportunity.Symbol)
			fmt.Printf("   Direction: %s\n", opportunity.Direction)
			fmt.Printf("   Buy Price: $%.2f (%s)\n", opportunity.Buy.Price, opportunity.Buy.Exchange)
			fmt.Printf("   Sell Price: $%.2f (%s)\n", opportunity.Sell.Price, opportunity.Sell.Exchange)
			fmt.Printf("   Net Profit: $%.2f (%.4f%%)\n", opportunity.EstimatedNetProfit, opportunity.EstimatedNetProfitPct)
			fmt.Printf("   Executable Volume: %.4f\n", opportunity.ExecutableVolume)
			fmt.Printf("   Confidence: %.2f\n", opportunity.Confidence)
			fmt.Printf("   Timestamp: %s\n", opportunity.CreatedAt.Format(time.RFC3339))

			// TODO: In Phase 4, this will trigger the execution engine
			fmt.Println("📝 Opportunity logged (execution will be implemented in Phase 4)")
		}
	}
}
