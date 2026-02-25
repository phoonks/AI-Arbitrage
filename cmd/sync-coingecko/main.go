package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
	"github.com/ai-arbitrage/spot-arbitrage/internal/storage"
	"go.uber.org/zap"
)

func main() {
	// Initialize logger
	logger, err := zap.NewProduction()
	if err != nil {
		fmt.Printf("Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Failed to load configuration", zap.Error(err))
	}

	// Initialize database
	dbConfig := storage.DatabaseConfig{
		Host:            cfg.Database.Host,
		Port:            cfg.Database.Port,
		User:            cfg.Database.User,
		Password:        cfg.Database.Password,
		Database:        cfg.Database.Database,
		SSLMode:         cfg.Database.SSLMode,
		MaxConns:        cfg.Database.MaxConns,
		MinConns:        cfg.Database.MinConns,
		MaxConnLifetime: time.Duration(cfg.Database.MaxConnLife) * time.Second,
	}

	db, err := storage.NewDatabase(dbConfig, logger)
	if err != nil {
		logger.Fatal("Failed to connect to database", zap.Error(err))
	}
	defer db.Close()

	// Test database connection
	if err := db.Ping(context.Background()); err != nil {
		logger.Fatal("Failed to ping database", zap.Error(err))
	}

	logger.Info("Connected to database successfully")

	// Initialize repositories
	assetPairRepo := storage.NewAssetPairRepository(db.Pool())

	// Initialize CoinGecko service
	coinGeckoService := storage.NewCoinGeckoService(logger)

	// Sync top 50 cryptocurrencies
	ctx := context.Background()
	startTime := time.Now()

	logger.Info("Starting CoinGecko sync for top 50 cryptocurrencies...")

	syncedCount, err := coinGeckoService.SyncTop50ToPairs(ctx, assetPairRepo)
	if err != nil {
		logger.Fatal("Failed to sync top 50", zap.Error(err))
	}

	duration := time.Since(startTime)

	// Display results
	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("   CoinGecko Sync Complete - Top 50 Cryptocurrencies")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()
	fmt.Printf("✅ Synced Pairs: %d\n", syncedCount)
	fmt.Printf("⏱️  Duration: %v\n", duration)
	fmt.Println()

	// Get all enabled pairs
	enabledPairs, err := assetPairRepo.GetEnabled(ctx)
	if err != nil {
		logger.Error("Failed to get enabled pairs", zap.Error(err))
		return
	}

	fmt.Printf("📊 Total Enabled Trading Pairs: %d\n", len(enabledPairs))
	fmt.Println()

	// Display pairs
	if len(enabledPairs) > 0 {
		fmt.Println("Symbol          | Enabled | Min Trade Value")
		fmt.Println("────────────────┼─────────┼────────────────")
		for i, pair := range enabledPairs {
			if i >= 20 { // Show first 20
				fmt.Printf("... and %d more pairs\n", len(enabledPairs)-20)
				break
			}
			fmt.Printf("%-15s | %-7v | $%.2f\n",
				pair.Symbol,
				pair.Enabled,
				pair.MinTradeValueUSD)
		}
	}

	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()
	fmt.Println("💡 These pairs are now available for arbitrage trading!")
	fmt.Println("   Start the arbitrage engine to begin monitoring opportunities.")
	fmt.Println()

	logger.Info("Sync completed successfully",
		zap.Int("synced_pairs", syncedCount),
		zap.Duration("duration", duration))
}
