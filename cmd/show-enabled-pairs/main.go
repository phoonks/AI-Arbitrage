package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
	"github.com/ai-arbitrage/spot-arbitrage/internal/storage"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
)

func main() {
	logger, _ := common.NewLogger()
	defer logger.Sync()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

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
		log.Fatal(err)
	}
	defer db.Close()

	assetPairRepo := storage.NewAssetPairRepository(db.Pool())
	enabledPairs, err := assetPairRepo.GetEnabled(ctx)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("🎯 Currently Enabled Trading Pairs:")
	fmt.Println()
	fmt.Printf("Total: %d pairs\n", len(enabledPairs))
	fmt.Println()

	for i, pair := range enabledPairs {
		fmt.Printf("%2d. %s\n", i+1, pair.Symbol)
	}

	fmt.Println()
	fmt.Printf("📊 Monitoring Stats:\n")
	fmt.Printf("   Pairs: %d\n", len(enabledPairs))
	fmt.Printf("   Exchanges: 6 (Binance, Bybit, OKX, KuCoin, Gate.io, Bitget)\n")
	fmt.Printf("   WebSocket Connections: %d\n", len(enabledPairs)*6)
	fmt.Printf("   Arbitrage Routes per Pair: 30\n")
	fmt.Printf("   Total Arbitrage Paths: %d\n", len(enabledPairs)*30)
}
