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
	logger, err := common.NewLogger()
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer logger.Sync()

	fmt.Println("🔧 Enabling only top trading pairs...")
	fmt.Println()

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Failed to load configuration", zap.Error(err))
	}

	// Connect to database
	ctx := context.Background()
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
		MaxConnIdleTime: 5 * time.Minute,
	}

	db, err := storage.NewDatabase(dbConfig, logger)
	if err != nil {
		logger.Fatal("Failed to connect to database", zap.Error(err))
	}
	defer db.Close()

	assetPairRepo := storage.NewAssetPairRepository(db.Pool())

	// Top 50 most liquid pairs (on all major exchanges)
	topPairs := []string{
		"BTC/USDT", "ETH/USDT", "BNB/USDT", "SOL/USDT", "XRP/USDT",
		"ADA/USDT", "DOGE/USDT", "DOT/USDT", "MATIC/USDT", "LTC/USDT",
		"SHIB/USDT", "TRX/USDT", "AVAX/USDT", "LINK/USDT", "UNI/USDT",
		"ATOM/USDT", "ETC/USDT", "XLM/USDT", "FIL/USDT", "APT/USDT",
		"ARB/USDT", "OP/USDT", "NEAR/USDT", "ICP/USDT", "INJ/USDT",
		"SUI/USDT", "TON/USDT", "PEPE/USDT", "WIF/USDT", "BONK/USDT",
		"FLOKI/USDT", "SEI/USDT", "TIA/USDT", "JUP/USDT", "PENDLE/USDT",
		"ONDO/USDT", "WLD/USDT", "ORDI/USDT", "MEME/USDT", "BOME/USDT",
		"ENA/USDT", "ETHFI/USDT", "STRK/USDT", "ZRO/USDT", "ZK/USDT",
		"AAVE/USDT", "CRV/USDT", "MKR/USDT", "SNX/USDT", "COMP/USDT",
	}

	fmt.Printf("Enabling %d top pairs...\n", len(topPairs))
	fmt.Println()

	// First, disable ALL pairs
	query := `UPDATE asset_pairs SET enabled = false`
	_, err = db.Pool().Exec(ctx, query)
	if err != nil {
		logger.Fatal("Failed to disable all pairs", zap.Error(err))
	}
	fmt.Println("✅ Disabled all pairs")

	// Enable only top pairs
	enabledCount := 0
	notFoundCount := 0

	for _, symbol := range topPairs {
		pair, err := assetPairRepo.GetBySymbol(ctx, symbol)
		if err != nil {
			fmt.Printf("   ⚠️  %s not found in database\n", symbol)
			notFoundCount++
			continue
		}

		pair.Enabled = true
		if err := assetPairRepo.Update(ctx, pair); err != nil {
			logger.Warn("Failed to enable pair", zap.String("symbol", symbol), zap.Error(err))
			continue
		}

		enabledCount++
		fmt.Printf("   ✅ %s enabled\n", symbol)
	}

	fmt.Println()
	fmt.Println("📊 Summary:")
	fmt.Printf("   Enabled: %d pairs\n", enabledCount)
	fmt.Printf("   Not found: %d pairs\n", notFoundCount)
	fmt.Println()
	fmt.Printf("💡 Your engine will now monitor %d pairs × 6 exchanges = %d connections\n",
		enabledCount, enabledCount*6)
	fmt.Println("💡 This is much more manageable than 458 pairs (2,748 connections)")
	fmt.Println()
	fmt.Println("🚀 You can now start your engine safely!")
}
