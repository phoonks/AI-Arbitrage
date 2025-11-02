package main

import (
	"context"
	"fmt"
	"log"
	"os"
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

	// Empty adapter map for storage manager (not needed for viewing)
	storageManager, err := storage.NewManager(storageConfig, nil, logger)
	if err != nil {
		logger.Fatal("Failed to initialize storage manager", zap.Error(err))
	}

	ctx := context.Background()

	// Display menu
	for {
		fmt.Println("\n╔═══════════════════════════════════════════════════════════╗")
		fmt.Println("║        Arbitrage Opportunity Viewer                      ║")
		fmt.Println("╚═══════════════════════════════════════════════════════════╝")
		fmt.Println("\n[1] View Recent Opportunities (Last 20)")
		fmt.Println("[2] View Top Opportunities by Profit % (Last 24h)")
		fmt.Println("[3] View Opportunity Statistics (Last 24h)")
		fmt.Println("[4] View Execution Rate Analysis")
		fmt.Println("[5] View Opportunities by Symbol")
		fmt.Println("[6] Exit")
		fmt.Print("\nSelect option: ")

		var choice int
		fmt.Scanln(&choice)

		switch choice {
		case 1:
			viewRecentOpportunities(ctx, storageManager)
		case 2:
			viewTopOpportunities(ctx, storageManager)
		case 3:
			viewOpportunityStats(ctx, storageManager)
		case 4:
			viewExecutionRateAnalysis(ctx, storageManager)
		case 5:
			viewOpportunitiesBySymbol(ctx, storageManager)
		case 6:
			fmt.Println("\n👋 Goodbye!")
			os.Exit(0)
		default:
			fmt.Println("❌ Invalid option, please try again")
		}
	}
}

func viewRecentOpportunities(ctx context.Context, manager *storage.Manager) {
	opportunities, err := manager.GetPersistence().GetRecentOpportunities(ctx, 20)
	if err != nil {
		fmt.Printf("❌ Error: %v\n", err)
		return
	}

	if len(opportunities) == 0 {
		fmt.Println("\n📭 No opportunities found in database")
		return
	}

	fmt.Println("\n╔═══════════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                        Recent Arbitrage Opportunities                            ║")
	fmt.Println("╚═══════════════════════════════════════════════════════════════════════════════════╝")

	for i, opp := range opportunities {
		executed := "❌ Missed"
		if opp.Executed {
			executed = "✅ Executed"
		}

		fmt.Printf("\n[%d] %s\n", i+1, executed)
		fmt.Printf("    ID: %s\n", opp.OpportunityID)
		fmt.Printf("    Symbol: %s\n", opp.Symbol)
		fmt.Printf("    Direction: %s\n", opp.Direction)
		fmt.Printf("    Buy: %s @ $%.2f\n", opp.BuyExchange, opp.BuyPrice)
		fmt.Printf("    Sell: %s @ $%.2f\n", opp.SellExchange, opp.SellPrice)
		fmt.Printf("    Volume: %.4f\n", opp.ExecutableVolume)
		fmt.Printf("    💰 Est. Profit: $%.2f (%.4f%%)\n", opp.EstimatedNetProfit, opp.EstimatedNetProfitPct)
		fmt.Printf("    📊 Confidence: %.2f\n", opp.Confidence)
		fmt.Printf("    🕐 Time: %s\n", opp.CreatedAt.Format("2006-01-02 15:04:05"))
		fmt.Println("    " + string([]rune{'─'})[0:80])
	}

	fmt.Printf("\n📊 Total opportunities displayed: %d\n", len(opportunities))
}

func viewTopOpportunities(ctx context.Context, manager *storage.Manager) {
	opportunities, err := manager.GetPersistence().GetTopOpportunities(ctx, 10, 24)
	if err != nil {
		fmt.Printf("❌ Error: %v\n", err)
		return
	}

	if len(opportunities) == 0 {
		fmt.Println("\n📭 No opportunities found in the last 24 hours")
		return
	}

	fmt.Println("\n╔═══════════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                  Top 10 Opportunities by Profit % (Last 24h)                     ║")
	fmt.Println("╚═══════════════════════════════════════════════════════════════════════════════════╝")

	for i, opp := range opportunities {
		executed := "❌"
		if opp.Executed {
			executed = "✅"
		}

		fmt.Printf("\n[%d] %s %s - %.4f%% profit potential\n", i+1, executed, opp.Symbol, opp.EstimatedNetProfitPct)
		fmt.Printf("    Buy: %s @ $%.2f → Sell: %s @ $%.2f\n",
			opp.BuyExchange, opp.BuyPrice, opp.SellExchange, opp.SellPrice)
		fmt.Printf("    💰 Est. Profit: $%.2f on %.4f volume\n", opp.EstimatedNetProfit, opp.ExecutableVolume)
		fmt.Printf("    🕐 %s\n", opp.CreatedAt.Format("2006-01-02 15:04:05"))
	}

	fmt.Printf("\n🏆 Highest profit opportunity: %.4f%%\n", opportunities[0].EstimatedNetProfitPct)
}

func viewOpportunityStats(ctx context.Context, manager *storage.Manager) {
	stats, err := manager.GetPersistence().GetOpportunityStats(ctx, 24)
	if err != nil {
		fmt.Printf("❌ Error: %v\n", err)
		return
	}

	fmt.Println("\n╔═══════════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                    Opportunity Statistics (Last 24 hours)                        ║")
	fmt.Println("╚═══════════════════════════════════════════════════════════════════════════════════╝")

	fmt.Printf("\n📊 Total Opportunities: %d\n", stats.TotalOpportunities)
	fmt.Printf("✅ Executed: %d\n", stats.ExecutedCount)
	fmt.Printf("❌ Missed: %d\n", stats.MissedCount)
	fmt.Printf("📈 Execution Rate: %.2f%%\n", stats.ExecutionRate)

	fmt.Println("\n💰 Profit Analysis:")
	fmt.Printf("   Average Profit %%: %.4f%%\n", stats.AvgProfitPct)
	fmt.Printf("   Max Profit %%: %.4f%%\n", stats.MaxProfitPct)
	fmt.Printf("   Min Profit %%: %.4f%%\n", stats.MinProfitPct)
	fmt.Printf("   Total Est. Profit: $%.2f\n", stats.TotalEstimatedProfit)

	fmt.Println("\n📊 Confidence:")
	fmt.Printf("   Average Confidence: %.4f\n", stats.AvgConfidence)

	// System health indicator
	fmt.Println("\n🔍 System Health:")
	if stats.ExecutionRate >= 80 {
		fmt.Println("   ✅ Excellent - High execution rate")
	} else if stats.ExecutionRate >= 50 {
		fmt.Println("   ⚠️  Good - Moderate execution rate")
	} else if stats.ExecutionRate > 0 {
		fmt.Println("   ⚠️  Low - Consider reviewing risk parameters")
	} else {
		fmt.Println("   ❌ No executions - Check system configuration")
	}
}

func viewExecutionRateAnalysis(ctx context.Context, manager *storage.Manager) {
	// Get stats for different time periods
	stats1h, _ := manager.GetPersistence().GetOpportunityStats(ctx, 1)
	stats6h, _ := manager.GetPersistence().GetOpportunityStats(ctx, 6)
	stats24h, _ := manager.GetPersistence().GetOpportunityStats(ctx, 24)

	fmt.Println("\n╔═══════════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                         Execution Rate Analysis                                  ║")
	fmt.Println("╚═══════════════════════════════════════════════════════════════════════════════════╝")

	fmt.Println("\n📊 Last 1 Hour:")
	if stats1h != nil {
		fmt.Printf("   Opportunities: %d | Executed: %d | Rate: %.2f%% | Avg Profit: %.4f%%\n",
			stats1h.TotalOpportunities, stats1h.ExecutedCount, stats1h.ExecutionRate, stats1h.AvgProfitPct)
	} else {
		fmt.Println("   No data available")
	}

	fmt.Println("\n📊 Last 6 Hours:")
	if stats6h != nil {
		fmt.Printf("   Opportunities: %d | Executed: %d | Rate: %.2f%% | Avg Profit: %.4f%%\n",
			stats6h.TotalOpportunities, stats6h.ExecutedCount, stats6h.ExecutionRate, stats6h.AvgProfitPct)
	} else {
		fmt.Println("   No data available")
	}

	fmt.Println("\n📊 Last 24 Hours:")
	if stats24h != nil {
		fmt.Printf("   Opportunities: %d | Executed: %d | Rate: %.2f%% | Avg Profit: %.4f%%\n",
			stats24h.TotalOpportunities, stats24h.ExecutedCount, stats24h.ExecutionRate, stats24h.AvgProfitPct)
	} else {
		fmt.Println("   No data available")
	}

	// Trend analysis
	if stats1h != nil && stats24h != nil && stats24h.TotalOpportunities > 0 {
		fmt.Println("\n📈 Trend Analysis:")
		if stats1h.ExecutionRate > stats24h.ExecutionRate {
			fmt.Println("   ⬆️  Execution rate improving")
		} else if stats1h.ExecutionRate < stats24h.ExecutionRate {
			fmt.Println("   ⬇️  Execution rate declining")
		} else {
			fmt.Println("   ➡️  Execution rate stable")
		}
	}
}

func viewOpportunitiesBySymbol(ctx context.Context, manager *storage.Manager) {
	fmt.Print("\nEnter symbol (e.g., BTC/USDT): ")
	var symbol string
	fmt.Scanln(&symbol)

	opportunities, err := manager.GetOpportunityRepository().GetBySymbol(ctx, symbol, 20)
	if err != nil {
		fmt.Printf("❌ Error: %v\n", err)
		return
	}

	if len(opportunities) == 0 {
		fmt.Printf("\n📭 No opportunities found for %s\n", symbol)
		return
	}

	fmt.Printf("\n╔═══════════════════════════════════════════════════════════════════════════════════╗\n")
	fmt.Printf("║                    Opportunities for %s                                    \n", symbol)
	fmt.Printf("╚═══════════════════════════════════════════════════════════════════════════════════╝\n")

	var totalProfit float64
	var executedCount int

	for i, opp := range opportunities {
		executed := "❌"
		if opp.Executed {
			executed = "✅"
			executedCount++
		}

		totalProfit += opp.EstimatedNetProfit

		fmt.Printf("\n[%d] %s %.4f%% profit\n", i+1, executed, opp.EstimatedNetProfitPct)
		fmt.Printf("    %s @ $%.2f → %s @ $%.2f\n",
			opp.BuyExchange, opp.BuyPrice, opp.SellExchange, opp.SellPrice)
		fmt.Printf("    Est. Profit: $%.2f | %s\n",
			opp.EstimatedNetProfit, opp.CreatedAt.Format("15:04:05"))
	}

	fmt.Printf("\n📊 Summary for %s:\n", symbol)
	fmt.Printf("   Total Opportunities: %d\n", len(opportunities))
	fmt.Printf("   Executed: %d (%.1f%%)\n", executedCount, float64(executedCount)/float64(len(opportunities))*100)
	fmt.Printf("   Total Estimated Profit: $%.2f\n", totalProfit)
}
