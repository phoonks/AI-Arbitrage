package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
	"github.com/ai-arbitrage/spot-arbitrage/internal/storage"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
)

func main() {
	logger, _ := common.NewLogger()
	defer logger.Sync()

	fmt.Println("🔺 Triangular Arbitrage Opportunities Viewer")
	fmt.Println(strings.Repeat("=", 70))
	fmt.Println()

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

	repo := storage.NewTriangularRepository(db.Pool(), logger)

	// Get recent opportunities
	opportunities, err := repo.GetRecent(ctx, 50)
	if err != nil {
		log.Fatal("Failed to get opportunities:", err)
	}

	if len(opportunities) == 0 {
		fmt.Println("❌ No triangular arbitrage opportunities found in database")
		fmt.Println()
		fmt.Println("💡 Run the arbitrage engine to detect opportunities:")
		fmt.Println("   go run cmd/arb-engine/main.go")
		return
	}

	fmt.Printf("📊 Found %d triangular arbitrage opportunities\n", len(opportunities))
	fmt.Println()

	// Get statistics
	stats, err := repo.GetStats(ctx, 24)
	if err == nil {
		fmt.Println("📈 Statistics (Last 24 hours):")
		fmt.Printf("   Total Opportunities: %d\n", stats.TotalOpportunities)
		fmt.Printf("   Executed: %d (%.1f%%)\n", stats.ExecutedCount, stats.ExecutionRate)
		fmt.Printf("   Avg Profit: %.4f%%\n", stats.AvgProfitPct)
		fmt.Printf("   Max Profit: %.4f%%\n", stats.MaxProfitPct)
		fmt.Printf("   Total Estimated Profit: $%.2f\n", stats.TotalEstimatedProfit)
		fmt.Println()
	}

	// Display opportunities
	fmt.Println("🔺 Recent Opportunities:")
	fmt.Println(strings.Repeat("-", 70))

	for i, opp := range opportunities {
		if i >= 20 {
			break // Show only first 20
		}

		fmt.Printf("\n%d. %s\n", i+1, opp.PathName)
		fmt.Printf("   Exchange: %s\n", opp.Exchange)
		fmt.Printf("   Created: %s\n", opp.CreatedAt.Format("2006-01-02 15:04:05"))
		fmt.Printf("   Path: %s → %s → %s\n", opp.Step1Market, opp.Step2Market, opp.Step3Market)
		fmt.Printf("   Start: $%.2f USDT\n", opp.StartAmount)
		fmt.Printf("   End: $%.2f USDT\n", opp.EndAmount)
		fmt.Printf("   Profit: $%.4f (%.4f%%)\n", opp.EstimatedProfit, opp.EstimatedProfitPct)

		if opp.Executed {
			fmt.Printf("   Status: ✅ EXECUTED")
			if opp.ExecutionID != nil {
				fmt.Printf(" (ID: %s)", *opp.ExecutionID)
			}
			fmt.Println()
		} else {
			fmt.Printf("   Status: ⏳ NOT EXECUTED\n")
		}
	}

	fmt.Println()
	fmt.Println(strings.Repeat("=", 70))
	fmt.Println("💡 Triangular arbitrage only needs funds on ONE exchange!")
	fmt.Println("💡 Your 100 USDT on Binance is enough to start trading!")
}
