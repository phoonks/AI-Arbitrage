package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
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

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Failed to load configuration", zap.Error(err))
	}

	// Initialize storage manager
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
	}

	storageManager, err := storage.NewManager(storageConfig, nil, logger)
	if err != nil {
		logger.Fatal("Failed to initialize storage manager", zap.Error(err))
	}

	ctx := context.Background()

	// List of pairs that are causing errors (not available on Bybit)
	unavailablePairs := []string{
		"ZEC/USDT",
		"TAO/USDT",
		"XMR/USDT",
		"USDS/USDT",
	}

	fmt.Println("🧹 Cleaning up unavailable trading pairs...")
	fmt.Println()

	for _, symbol := range unavailablePairs {
		// Delete from asset_pairs table
		query := `DELETE FROM asset_pairs WHERE symbol = $1`
		_, err := storageManager.GetDatabase().Pool().Exec(ctx, query, symbol)
		if err != nil {
			fmt.Printf("❌ Failed to delete %s: %v\n", symbol, err)
		} else {
			fmt.Printf("✅ Removed %s\n", symbol)
		}
	}

	fmt.Println()
	fmt.Println("✨ Cleanup complete!")
	fmt.Println()
	fmt.Println("Remaining pairs in database:")

	// Show remaining pairs
	rows, err := storageManager.GetDatabase().Pool().Query(ctx, `
		SELECT symbol, base_asset, quote_asset 
		FROM asset_pairs 
		ORDER BY symbol
	`)
	if err != nil {
		logger.Fatal("Failed to query pairs", zap.Error(err))
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var symbol, base, quote string
		if err := rows.Scan(&symbol, &base, &quote); err != nil {
			continue
		}
		fmt.Printf("  ✅ %s (%s/%s)\n", symbol, base, quote)
		count++
	}

	fmt.Printf("\n📊 Total active pairs: %d\n", count)
}
