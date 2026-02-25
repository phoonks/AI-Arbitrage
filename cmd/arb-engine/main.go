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
	"github.com/ai-arbitrage/spot-arbitrage/internal/execution"
	"github.com/ai-arbitrage/spot-arbitrage/internal/marketdata"
	"github.com/ai-arbitrage/spot-arbitrage/internal/metrics"
	"github.com/ai-arbitrage/spot-arbitrage/internal/risk"
	"github.com/ai-arbitrage/spot-arbitrage/internal/storage"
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

	logger.Info("Starting AI Arbitrage Engine")

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Failed to load configuration", zap.Error(err))
	}

	// Initialize metrics
	metrics.Init()

	// Create adapter factory
	adapterFactory := adapters.NewAdapterFactory(logger)

	// Initialize exchange adapters
	var exchangeAdapters []adapters.ExchangeAdapter

	if cfg.Exchanges.Binance.Enabled {
		binanceConfig := adapters.BinanceConfig{
			APIKey:    cfg.Exchanges.Binance.APIKey,
			SecretKey: cfg.Exchanges.Binance.SecretKey,
			BaseURL:   cfg.Exchanges.Binance.BaseURL,
			WSBaseURL: cfg.Exchanges.Binance.WSBaseURL,
			Testnet:   cfg.Exchanges.Binance.Testnet,
		}

		binanceAdapter, err := adapterFactory.CreateBinanceAdapter(binanceConfig)
		if err != nil {
			logger.Fatal("Failed to create Binance adapter", zap.Error(err))
		}
		exchangeAdapters = append(exchangeAdapters, binanceAdapter)
		logger.Info("Binance adapter created successfully")
	}

	if cfg.Exchanges.Bybit.Enabled {
		bybitConfig := adapters.BybitConfig{
			APIKey:    cfg.Exchanges.Bybit.APIKey,
			SecretKey: cfg.Exchanges.Bybit.SecretKey,
			BaseURL:   cfg.Exchanges.Bybit.BaseURL,
			WSBaseURL: cfg.Exchanges.Bybit.WSBaseURL,
			Testnet:   cfg.Exchanges.Bybit.Testnet,
		}

		bybitAdapter, err := adapterFactory.CreateBybitAdapter(bybitConfig)
		if err != nil {
			logger.Fatal("Failed to create Bybit adapter", zap.Error(err))
		}
		exchangeAdapters = append(exchangeAdapters, bybitAdapter)
		logger.Info("Bybit adapter created successfully")
	}

	// Initialize OKX adapter
	okxConfig := adapters.OKXConfig{
		APIKey:    "",
		SecretKey: "",
		BaseURL:   "https://www.okx.com",
		WSBaseURL: "wss://ws.okx.com:8443/ws/v5/public",
	}
	okxAdapter, err := adapterFactory.CreateOKXAdapter(okxConfig)
	if err != nil {
		logger.Warn("Failed to create OKX adapter", zap.Error(err))
	} else {
		exchangeAdapters = append(exchangeAdapters, okxAdapter)
		logger.Info("OKX adapter created successfully")
	}

	// Initialize KuCoin adapter
	kucoinConfig := adapters.KuCoinConfig{
		APIKey:    "",
		SecretKey: "",
		BaseURL:   "https://api.kucoin.com",
	}
	kucoinAdapter, err := adapterFactory.CreateKuCoinAdapter(kucoinConfig)
	if err != nil {
		logger.Warn("Failed to create KuCoin adapter", zap.Error(err))
	} else {
		exchangeAdapters = append(exchangeAdapters, kucoinAdapter)
		logger.Info("KuCoin adapter created successfully")
	}

	// Initialize Gate.io adapter
	gateConfig := adapters.GateConfig{
		APIKey:    "",
		SecretKey: "",
		BaseURL:   "https://api.gateio.ws",
		WSBaseURL: "wss://api.gateio.ws/ws/v4/",
	}
	gateAdapter, err := adapterFactory.CreateGateAdapter(gateConfig)
	if err != nil {
		logger.Warn("Failed to create Gate.io adapter", zap.Error(err))
	} else {
		exchangeAdapters = append(exchangeAdapters, gateAdapter)
		logger.Info("Gate.io adapter created successfully")
	}

	// Initialize Bitget adapter
	bitgetConfig := adapters.BitgetConfig{
		APIKey:    "",
		SecretKey: "",
		BaseURL:   "https://api.bitget.com",
		WSBaseURL: "wss://ws.bitget.com/v2/ws/public",
	}
	bitgetAdapter, err := adapterFactory.CreateBitgetAdapter(bitgetConfig)
	if err != nil {
		logger.Warn("Failed to create Bitget adapter", zap.Error(err))
	} else {
		exchangeAdapters = append(exchangeAdapters, bitgetAdapter)
		logger.Info("Bitget adapter created successfully")
	}

	// Test adapter connectivity
	for _, adapter := range exchangeAdapters {
		logger.Info("Testing adapter connectivity",
			zap.String("exchange", string(adapter.GetName())))

		// Test basic functionality
		testCtx, testCancel := context.WithTimeout(context.Background(), 10*time.Second)

		// Test balance retrieval (will fail without real API keys, but tests the interface)
		_, err := adapter.GetBalance(testCtx)
		if err != nil {
			logger.Warn("Balance retrieval failed (expected without real API keys)",
				zap.String("exchange", string(adapter.GetName())),
				zap.Error(err))
		} else {
			logger.Info("Balance retrieval successful",
				zap.String("exchange", string(adapter.GetName())))
		}

		testCancel()
	}

	// Create main context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Create adapter map for market data manager
	adapterMap := make(map[common.Exchange]adapters.ExchangeAdapter)
	for _, adapter := range exchangeAdapters {
		adapterMap[adapter.GetName()] = adapter
	}

	// Initialize Storage Manager (Phase 5) - FIRST, so we can load symbols from DB
	fmt.Println("🔧 Initializing Storage Manager (Database)...")
	storageConfig := storage.ManagerConfig{
		Database: storage.DatabaseConfig{
			Host:            cfg.Database.Host,
			Port:            cfg.Database.Port,
			User:            cfg.Database.User,
			Password:        cfg.Database.Password,
			Database:        cfg.Database.Database,
			SSLMode:         cfg.Database.SSLMode,
			MaxConns:        cfg.Database.MaxConns,
			MinConns:        cfg.Database.MinConns,
			MaxConnLifetime: time.Duration(cfg.Database.MaxConnLife) * time.Second,
			MaxConnIdleTime: 5 * time.Minute,
		},
		ReconciliationInterval:  time.Duration(cfg.Database.ReconcileInterval) * time.Second,
		BalanceSnapshotInterval: 30 * time.Second,
		DataCleanupInterval:     24 * time.Hour,
		BalanceRetentionDays:    30,
		MonitorOnly:             cfg.Trading.MonitorOnly, // Pass monitor-only flag
	}

	storageManager, err := storage.NewManager(storageConfig, adapterMap, logger)
	if err != nil {
		logger.Warn("Failed to initialize storage manager (continuing without database)",
			zap.Error(err))
		storageManager = nil
	} else {
		// Start storage manager with background tasks
		if err := storageManager.Start(ctx, storageConfig); err != nil {
			logger.Warn("Failed to start storage manager", zap.Error(err))
			storageManager = nil
		} else {
			logger.Info("Storage Manager started successfully",
				zap.String("host", cfg.Database.Host),
				zap.Int("port", cfg.Database.Port))
		}
	}

	// Determine which symbols to use (load from database if available)
	var tradingSymbols []string

	if storageManager != nil {
		assetPairRepo := storage.NewAssetPairRepository(storageManager.GetDatabase().Pool())
		enabledPairs, err := assetPairRepo.GetEnabled(ctx)
		if err != nil {
			logger.Warn("Failed to load symbols from database, using config file",
				zap.Error(err))
			tradingSymbols = cfg.Trading.Symbols
		} else if len(enabledPairs) > 0 {
			// Use symbols from database
			for _, pair := range enabledPairs {
				tradingSymbols = append(tradingSymbols, pair.Symbol)
			}
			logger.Info("✅ Loaded trading symbols from database",
				zap.Int("count", len(tradingSymbols)))
			// Log first 10 symbols
			if len(tradingSymbols) <= 10 {
				logger.Info("Trading symbols", zap.Strings("symbols", tradingSymbols))
			} else {
				logger.Info("Trading symbols (first 10)", zap.Strings("symbols", tradingSymbols[:10]))
			}
		} else {
			// No pairs in database, use config
			logger.Warn("No enabled pairs in database, using config file")
			tradingSymbols = cfg.Trading.Symbols
		}
	} else {
		// No database connection, use config
		logger.Info("No database connection, using symbols from config file")
		tradingSymbols = cfg.Trading.Symbols
	}

	// Initialize Market Data Manager with loaded symbols
	marketDataConfig := &marketdata.Config{
		BookDepthLevels:  cfg.Trading.BookDepthLevels,
		MaxBookLatencyMs: cfg.Trading.MaxBookLatencyMs,
		ResyncInterval:   5 * time.Second,
		Symbols:          tradingSymbols,
		Exchanges: []common.Exchange{
			common.ExchangeBinance,
			common.ExchangeBybit,
			common.ExchangeOKX,
			common.ExchangeKuCoin,
			common.ExchangeGate,
			common.ExchangeBitget,
		},
	}

	marketDataManager := marketdata.NewManager(adapterMap, marketDataConfig, logger)

	// Start Market Data Manager
	if err := marketDataManager.Start(ctx); err != nil {
		logger.Fatal("Failed to start market data manager", zap.Error(err))
	}
	logger.Info("Market Data Manager started successfully")

	// Initialize Opportunity Detector (Cross-Exchange Arbitrage)
	detectorConfig := &detector.Config{
		Symbols:                 tradingSymbols,
		MinNetProfitPct:         cfg.Trading.MinNetProfitPct,
		MinTradeValueUSD:        cfg.Trading.MinTradeValueUSD,
		MaxPctOfBalancePerTrade: cfg.Trading.MaxPctOfBalancePerTrade,
		BookDepthLevels:         cfg.Trading.BookDepthLevels,
		MaxBookLatencyMs:        cfg.Trading.MaxBookLatencyMs,
		Exchanges: []common.Exchange{
			common.ExchangeBinance,
			common.ExchangeBybit,
			common.ExchangeOKX,
			common.ExchangeKuCoin,
			common.ExchangeGate,
			common.ExchangeBitget,
		},
		BinanceFeeRate: cfg.Exchanges.Binance.FeeRate,
		BybitFeeRate:   cfg.Exchanges.Bybit.FeeRate,
		OKXFeeRate:     0.001,  // 0.1% default
		KuCoinFeeRate:  0.001,  // 0.1% default
		GateFeeRate:    0.0015, // 0.15% default
		BitgetFeeRate:  0.001,  // 0.1% default
		UpdateInterval: 1 * time.Second,
	}

	opportunityDetector := detector.NewDetector(marketDataManager, detectorConfig, logger)

	// Start Opportunity Detector
	if err := opportunityDetector.Start(ctx); err != nil {
		logger.Fatal("Failed to start opportunity detector", zap.Error(err))
	}
	logger.Info("Opportunity Detector started successfully")

	// Initialize Triangular Arbitrage Detector (Single-Exchange Arbitrage)
	var triangularDetector *detector.TriangularDetector
	if storageManager != nil && cfg.Exchanges.Binance.Enabled {
		triangularConfig := &detector.TriangularConfig{
			Exchange:        common.ExchangeBinance,
			UpdateInterval:  5 * time.Second, // Check every 5 seconds
			MinProfitPct:    0.05,            // 0.05% minimum profit
			FeeRate:         cfg.Exchanges.Binance.FeeRate,
			StartAmount:     100.0, // Your 100 USDT
			MaxPathsToCheck: 10,
		}

		triangularRepo := storage.NewTriangularRepository(storageManager.GetDatabase().Pool(), logger)
		triangularDetector = detector.NewTriangularDetector(
			common.ExchangeBinance,
			adapterMap[common.ExchangeBinance],
			marketDataManager,
			triangularRepo,
			triangularConfig,
			logger,
		)

		// Start Triangular Detector
		if err := triangularDetector.Start(ctx); err != nil {
			logger.Warn("Failed to start triangular detector", zap.Error(err))
			triangularDetector = nil
		} else {
			logger.Info("🔺 Triangular Arbitrage Detector started successfully",
				zap.String("exchange", "binance"),
				zap.Float64("start_amount", 100.0),
				zap.Float64("min_profit_pct", 0.05))
		}
	}

	// Subscribe to arbitrage opportunities
	opportunityChan := make(chan common.ArbitrageOpportunity, 100)
	if err := opportunityDetector.SubscribeToOpportunities(opportunityChan); err != nil {
		logger.Fatal("Failed to subscribe to opportunities", zap.Error(err))
	}

	// Check if running in monitor-only mode
	var executionEngine *execution.ExecutionEngineImpl
	var riskController *risk.RiskControllerImpl

	if cfg.Trading.MonitorOnly {
		logger.Info("🔍 Running in MONITOR-ONLY mode - opportunities will be detected and saved but NOT executed")

		// Start opportunity processing goroutine WITHOUT execution
		go processOpportunitiesMonitorOnly(ctx, opportunityChan, storageManager, logger)
	} else {
		logger.Info("💰 Running in TRADING mode - opportunities will be detected, saved, and executed")

		// Initialize Execution Engine
		fmt.Println("🔧 Initializing Execution Engine...")
		executionConfig := execution.Config{
			MaxConcurrentExecutions: cfg.Trading.MaxConcurrentTrades,
			ExecutionTimeout:        time.Duration(cfg.Trading.ExecutionTimeoutMs) * time.Millisecond,
			RetryAttempts:           3,
			RetryDelay:              1 * time.Second,
			PartialFillThreshold:    0.1, // 10% threshold for partial fills
		}

		executionEngine = execution.NewExecutionEngine(adapterMap, executionConfig, logger)

		// Start Execution Engine
		if err := executionEngine.Start(ctx); err != nil {
			logger.Fatal("Failed to start execution engine", zap.Error(err))
		}
		logger.Info("Execution Engine started successfully")

		// Initialize Risk Controller
		fmt.Println("🔧 Initializing Risk Controller...")
		riskConfig := risk.Config{
			MaxExposurePerAsset:  cfg.Risk.MaxExposurePerAsset,
			StopLossThresholdPct: cfg.Risk.StopLossThresholdPct,
			CircuitBreakerErrors: cfg.Risk.CircuitBreakerErrors,
			CircuitBreakerWindow: time.Duration(cfg.Risk.CircuitBreakerWindow) * time.Second,
			PartialFillPolicy:    cfg.Risk.PartialFillPolicy,
			MaxSlippagePct:       cfg.Risk.MaxSlippagePct,
			BalanceBufferPct:     cfg.Risk.BalanceBufferPct,
			PositionRebalancePct: cfg.Risk.PositionRebalancePct,
			MinTradeValueUSD:     cfg.Trading.MinTradeValueUSD,
			MaxTradeValueUSD:     cfg.Trading.MinTradeValueUSD * 100, // 100x minimum as maximum
		}

		riskController = risk.NewRiskController(adapterMap, riskConfig, logger)

		// Start Risk Controller
		if err := riskController.Start(ctx); err != nil {
			logger.Fatal("Failed to start risk controller", zap.Error(err))
		}
		logger.Info("Risk Controller started successfully")

		// Start opportunity processing goroutine with execution
		go processOpportunitiesWithExecution(ctx, opportunityChan, executionEngine, riskController, storageManager, logger)
	}

	// Start health endpoint
	go startHealthServer(cfg.Server.Port, logger)

	logger.Info("Arbitrage engine initialized successfully",
		zap.String("version", "1.0.0-rc1"),
		zap.String("config_file", cfg.ConfigFile),
		zap.Bool("database_enabled", storageManager != nil))

	// Wait for shutdown signal
	<-sigChan
	logger.Info("Received shutdown signal, gracefully shutting down...")

	cancel()

	// Stop Execution Engine (only if not in monitor-only mode)
	if executionEngine != nil {
		logger.Info("Stopping Execution Engine")
		if err := executionEngine.Stop(); err != nil {
			logger.Error("Failed to stop execution engine", zap.Error(err))
		}
	}

	// Stop Risk Controller
	logger.Info("Stopping Risk Controller")
	if err := riskController.Stop(); err != nil {
		logger.Error("Failed to stop risk controller", zap.Error(err))
	}

	// Stop Opportunity Detector
	logger.Info("Stopping Opportunity Detector")
	if err := opportunityDetector.Stop(); err != nil {
		logger.Error("Failed to stop opportunity detector", zap.Error(err))
	}

	// Stop Triangular Detector
	if triangularDetector != nil {
		logger.Info("Stopping Triangular Arbitrage Detector")
		if err := triangularDetector.Stop(); err != nil {
			logger.Error("Failed to stop triangular detector", zap.Error(err))
		}
	}

	// Stop Market Data Manager
	logger.Info("Stopping Market Data Manager")
	if err := marketDataManager.Stop(); err != nil {
		logger.Error("Failed to stop market data manager", zap.Error(err))
	}

	// Stop Storage Manager
	if storageManager != nil {
		logger.Info("Stopping Storage Manager")
		if err := storageManager.Stop(); err != nil {
			logger.Error("Failed to stop storage manager", zap.Error(err))
		}
	}

	// Close all exchange adapters
	for _, adapter := range exchangeAdapters {
		logger.Info("Closing adapter", zap.String("exchange", string(adapter.GetName())))
		if err := adapter.Close(); err != nil {
			logger.Error("Failed to close adapter",
				zap.String("exchange", string(adapter.GetName())),
				zap.Error(err))
		}
	}

	// Give components time to cleanup
	time.Sleep(2 * time.Second)
	logger.Info("Shutdown complete")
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

// processOpportunitiesMonitorOnly processes arbitrage opportunities without execution (monitor-only mode)
func processOpportunitiesMonitorOnly(ctx context.Context, opportunityChan <-chan common.ArbitrageOpportunity, storageManager *storage.Manager, logger *zap.Logger) {
	logger.Info("Starting opportunity processor in MONITOR-ONLY mode",
		zap.Bool("persistence_enabled", storageManager != nil))

	opportunityCount := 0

	for {
		select {
		case <-ctx.Done():
			logger.Info("Opportunity processor stopped")
			return
		case opportunity := <-opportunityChan:
			opportunityCount++

			// Derive human-friendly metrics
			buyEx := string(opportunity.Buy.Exchange)
			sellEx := string(opportunity.Sell.Exchange)
			buyPrice := opportunity.Buy.Price
			sellPrice := opportunity.Sell.Price
			spreadUSD := sellPrice - buyPrice
			var spreadPct float64
			if buyPrice > 0 {
				spreadPct = (spreadUSD / buyPrice) * 100
			}
			var signalAgeMs int64
			if opportunity.DetectedAt > 0 {
				signalAgeMs = (time.Now().UnixNano() - opportunity.DetectedAt) / 1e6
			}

			logger.Info("💡 Arbitrage Opportunity Detected (Monitor-Only)",
				zap.Int("n", opportunityCount),
				zap.String("id", opportunity.ID),
				zap.String("symbol", opportunity.Symbol),
				zap.String("direction", string(opportunity.Direction)),
				zap.String("buy_ex", buyEx),
				zap.Float64("buy_price", buyPrice),
				zap.String("sell_ex", sellEx),
				zap.Float64("sell_price", sellPrice),
				zap.Float64("spread_usd", spreadUSD),
				zap.Float64("spread_pct", spreadPct),
				zap.Float64("est_net_usd", opportunity.EstimatedNetProfit),
				zap.Float64("est_net_pct", opportunity.EstimatedNetProfitPct),
				zap.Float64("volume", opportunity.ExecutableVolume),
				zap.Float64("confidence", opportunity.Confidence),
				zap.Int64("signal_age_ms", signalAgeMs))

			// Persist opportunity to database (if enabled)
			if storageManager != nil {
				persistCtx, persistCancel := context.WithTimeout(context.Background(), 5*time.Second)
				if err := storageManager.GetPersistence().PersistOpportunity(persistCtx, opportunity); err != nil {
					logger.Warn("Failed to persist opportunity", zap.Error(err))
				} else {
					logger.Info("✅ Opportunity saved to database", zap.String("id", opportunity.ID))
				}
				persistCancel()
			}
		}
	}
}

// processOpportunitiesWithExecution processes arbitrage opportunities with execution
func processOpportunitiesWithExecution(ctx context.Context, opportunityChan <-chan common.ArbitrageOpportunity, executionEngine *execution.ExecutionEngineImpl, riskController *risk.RiskControllerImpl, storageManager *storage.Manager, logger *zap.Logger) {
	logger.Info("Starting opportunity processor with execution",
		zap.Bool("persistence_enabled", storageManager != nil))

	opportunityCount := 0
	executionCount := 0

	for {
		select {
		case <-ctx.Done():
			logger.Info("Opportunity processor stopped")
			return
		case opportunity := <-opportunityChan:
			opportunityCount++

			// Derive human-friendly metrics
			buyEx := string(opportunity.Buy.Exchange)
			sellEx := string(opportunity.Sell.Exchange)
			buyPrice := opportunity.Buy.Price
			sellPrice := opportunity.Sell.Price
			spreadUSD := sellPrice - buyPrice
			var spreadPct float64
			if buyPrice > 0 {
				spreadPct = (spreadUSD / buyPrice) * 100
			}
			var signalAgeMs int64
			if opportunity.DetectedAt > 0 {
				signalAgeMs = (time.Now().UnixNano() - opportunity.DetectedAt) / 1e6
			}

			logger.Info("Arbitrage Opportunity",
				zap.Int("n", opportunityCount),
				zap.String("id", opportunity.ID),
				zap.String("symbol", opportunity.Symbol),
				zap.String("direction", string(opportunity.Direction)),
				zap.String("buy_ex", buyEx),
				zap.Float64("buy_price", buyPrice),
				zap.String("sell_ex", sellEx),
				zap.Float64("sell_price", sellPrice),
				zap.Float64("spread_usd", spreadUSD),
				zap.Float64("spread_pct", spreadPct),
				zap.Float64("est_net_usd", opportunity.EstimatedNetProfit),
				zap.Float64("est_net_pct", opportunity.EstimatedNetProfitPct),
				zap.Float64("volume", opportunity.ExecutableVolume),
				zap.Float64("confidence", opportunity.Confidence),
				zap.Int64("signal_age_ms", signalAgeMs))

			// Persist opportunity to database (if enabled)
			if storageManager != nil {
				persistCtx, persistCancel := context.WithTimeout(context.Background(), 5*time.Second)
				if err := storageManager.GetPersistence().PersistOpportunity(persistCtx, opportunity); err != nil {
					logger.Warn("Failed to persist opportunity", zap.Error(err))
				}
				persistCancel()
			}

			// Risk validation
			riskCheck, err := riskController.ValidateOpportunity(ctx, opportunity)
			if err != nil {
				logger.Error("Risk validation failed",
					zap.String("opportunityID", opportunity.ID),
					zap.Error(err))
				continue
			}

			if !riskCheck.Passed {
				logger.Warn("Opportunity failed risk validation",
					zap.String("opportunityID", opportunity.ID),
					zap.String("reason", riskCheck.Reason),
					zap.Bool("balanceCheck", riskCheck.BalanceCheck),
					zap.Bool("exposureCheck", riskCheck.ExposureCheck),
					zap.Bool("circuitBreakerCheck", riskCheck.CircuitBreakerCheck),
					zap.Bool("slippageCheck", riskCheck.SlippageCheck),
					zap.Bool("volumeCheck", riskCheck.VolumeCheck))
				continue
			}

			logger.Info("Opportunity passed risk validation, executing trade",
				zap.String("opportunityID", opportunity.ID))

			// Execute the arbitrage trade
			executionCount++
			result, err := executionEngine.Execute(ctx, opportunity)
			if err != nil {
				logger.Error("Execution failed",
					zap.String("opportunityID", opportunity.ID),
					zap.String("executionID", result.ExecutionID),
					zap.Error(err))

				// Record error for circuit breaker
				riskController.RecordError(opportunity.Buy.Exchange, err)
				riskController.RecordError(opportunity.Sell.Exchange, err)
			} else {
				logger.Info("Execution completed successfully",
					zap.String("opportunityID", opportunity.ID),
					zap.String("executionID", result.ExecutionID),
					zap.String("status", result.Status),
					zap.Float64("netProfit", result.NetProfit),
					zap.Float64("netProfitPct", result.NetProfitPct),
					zap.Duration("executionTime", result.ExecutionTime))

				// Mark opportunity as executed in database
				if storageManager != nil {
					markCtx, markCancel := context.WithTimeout(context.Background(), 5*time.Second)
					if err := storageManager.GetPersistence().MarkOpportunityAsExecuted(markCtx, opportunity.ID); err != nil {
						logger.Warn("Failed to mark opportunity as executed", zap.Error(err))
					}
					markCancel()
				}

				// Persist trade execution to database (if enabled)
				if storageManager != nil {
					persistCtx, persistCancel := context.WithTimeout(context.Background(), 10*time.Second)

					// Persist buy order first
					_, err := storageManager.GetPersistence().PersistOrderWithExchange(
						persistCtx,
						result.BuyResult,
						string(opportunity.Buy.Exchange),
					)
					if err != nil {
						logger.Warn("Failed to persist buy order", zap.Error(err))
						persistCancel()
						continue
					}

					// Persist sell order
					_, err = storageManager.GetPersistence().PersistOrderWithExchange(
						persistCtx,
						result.SellResult,
						string(opportunity.Sell.Exchange),
					)
					if err != nil {
						logger.Warn("Failed to persist sell order", zap.Error(err))
						persistCancel()
						continue
					}

					// Now persist the trade (it will look up the orders by ClientOrderID)
					if err := storageManager.GetPersistence().PersistTrade(persistCtx, result); err != nil {
						logger.Warn("Failed to persist trade", zap.Error(err))
					}

					persistCancel()
				}
			}
		}
	}
}
