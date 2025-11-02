package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/storage"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
)

func main() {
	logger, _ := common.NewLogger()

	// Database configuration
	dbConfig := storage.DatabaseConfig{
		Host:            getEnv("DB_HOST", "localhost"),
		Port:            getEnvInt("DB_PORT", 5432),
		User:            getEnv("DB_USER", "arbitrage"),
		Password:        getEnv("DB_PASSWORD", ""),
		Database:        getEnv("DB_NAME", "arbitrage_db"),
		SSLMode:         getEnv("DB_SSLMODE", "disable"),
		MaxConns:        10,
		MinConns:        2,
		MaxConnLifetime: 1 * time.Hour,
		MaxConnIdleTime: 5 * time.Minute,
	}

	// Connect to database
	db, err := storage.NewDatabase(dbConfig, logger)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	ctx := context.Background()

	// Create repositories
	tradeRepo := storage.NewTradeRepository(db, logger)
	opportunityRepo := storage.NewOpportunityRepository(db.Pool(), logger)

	fmt.Println("===========================================")
	fmt.Println("   AI ARBITRAGE - DATABASE VIEWER")
	fmt.Println("===========================================\n")

	// Get PnL Summary (last 24 hours)
	summary, err := tradeRepo.GetPnLSummary(ctx, time.Now().Add(-24*time.Hour), time.Now())
	if err != nil {
		log.Printf("Error getting PnL summary: %v", err)
	} else {
		fmt.Println("📊 PnL SUMMARY (Last 24 Hours)")
		fmt.Println("-------------------------------------------")
		fmt.Printf("Total Trades:      %d\n", summary.TotalTrades)
		fmt.Printf("Successful:        %d\n", summary.SuccessfulTrades)
		fmt.Printf("Failed:            %d\n", summary.FailedTrades)
		fmt.Printf("Win Rate:          %.2f%%\n", summary.WinRate)
		fmt.Printf("Total PnL:         $%.2f\n", summary.TotalPnL)
		fmt.Printf("Average PnL:       $%.2f\n", summary.AvgPnL)
		fmt.Printf("Total Fees:        $%.2f\n", summary.TotalFees)
		fmt.Println()
	}

	// Get recent trades
	trades, err := tradeRepo.GetRecentTrades(ctx, 10)
	if err != nil {
		log.Printf("Error getting recent trades: %v", err)
	} else {
		fmt.Println("📈 RECENT TRADES (Last 10)")
		fmt.Println("-------------------------------------------")
		if len(trades) == 0 {
			fmt.Println("No trades found")
		} else {
			for i, trade := range trades {
				fmt.Printf("\n%d. Trade ID: %s\n", i+1, trade.TradeID)
				fmt.Printf("   Symbol:     %s\n", trade.Symbol)
				fmt.Printf("   Direction:  %s\n", trade.Direction)
				fmt.Printf("   Quantity:   %.8f\n", trade.Quantity)
				fmt.Printf("   Buy Price:  $%.2f\n", trade.AvgBuyPrice)
				fmt.Printf("   Sell Price: $%.2f\n", trade.AvgSellPrice)
				fmt.Printf("   Net PnL:    $%.4f (%.2f%%)\n", trade.NetPnL, trade.NetPnLPct)
				fmt.Printf("   Status:     %s\n", trade.Status)
				fmt.Printf("   Time:       %s\n", trade.CreatedAt.Format("2006-01-02 15:04:05"))
			}
		}
		fmt.Println()
	}

	// Get daily PnL (last 7 days)
	dailyPnL, err := tradeRepo.GetDailyPnL(ctx, time.Now().AddDate(0, 0, -7), time.Now())
	if err != nil {
		log.Printf("Error getting daily PnL: %v", err)
	} else {
		fmt.Println("📅 DAILY PnL (Last 7 Days)")
		fmt.Println("-------------------------------------------")
		if len(dailyPnL) == 0 {
			fmt.Println("No daily data available")
		} else {
			for _, day := range dailyPnL {
				avgPnL := 0.0
				if day.TradeCount > 0 {
					avgPnL = day.TotalPnL / float64(day.TradeCount)
				}
				fmt.Printf("%s | Trades: %3d | PnL: $%8.2f | Avg: $%6.2f\n",
					day.Date.Format("2006-01-02"),
					day.TradeCount,
					day.TotalPnL,
					avgPnL)
			}
		}
		fmt.Println()
	}

	// Get Opportunity Statistics (last 24 hours)
	fmt.Println("🎯 OPPORTUNITY STATISTICS (Last 24 Hours)")
	fmt.Println("-------------------------------------------")
	stats, err := opportunityRepo.GetExecutionStats(ctx, 24)
	if err != nil {
		log.Printf("Error getting opportunity stats: %v", err)
		fmt.Println("Note: Opportunities table may not exist or may be empty")
	} else {
		fmt.Printf("Total Opportunities:  %d\n", stats.TotalOpportunities)
		fmt.Printf("Executed:             %d\n", stats.ExecutedCount)
		fmt.Printf("Missed:               %d\n", stats.MissedCount)
		fmt.Printf("Execution Rate:       %.2f%%\n", stats.ExecutionRate)
		fmt.Printf("Avg Profit %%:         %.4f%%\n", stats.AvgProfitPct)
		fmt.Printf("Max Profit %%:         %.4f%%\n", stats.MaxProfitPct)
		fmt.Printf("Min Profit %%:         %.4f%%\n", stats.MinProfitPct)
		fmt.Printf("Total Est. Profit:    $%.2f\n", stats.TotalEstimatedProfit)
		fmt.Printf("Avg Confidence:       %.4f\n", stats.AvgConfidence)
		fmt.Println()
	}

	// Get Recent Opportunities (last 5)
	fmt.Println("🔍 RECENT OPPORTUNITIES (Last 5)")
	fmt.Println("-------------------------------------------")
	opportunities, err := opportunityRepo.GetRecent(ctx, 5)
	if err != nil {
		log.Printf("Error getting recent opportunities: %v", err)
		fmt.Println("No opportunities found")
	} else if len(opportunities) == 0 {
		fmt.Println("No opportunities found in database")
		fmt.Println("Note: Start the arbitrage engine to begin detecting opportunities")
	} else {
		for i, opp := range opportunities {
			executed := "❌ Missed"
			if opp.Executed {
				executed = "✅ Executed"
			}
			fmt.Printf("\n%d. %s - %s\n", i+1, executed, opp.Symbol)
			fmt.Printf("   ID:          %s\n", opp.OpportunityID)
			fmt.Printf("   Direction:   %s\n", opp.Direction)
			fmt.Printf("   Buy:         %s @ $%.2f\n", opp.BuyExchange, opp.BuyPrice)
			fmt.Printf("   Sell:        %s @ $%.2f\n", opp.SellExchange, opp.SellPrice)
			fmt.Printf("   Volume:      %.4f\n", opp.ExecutableVolume)
			fmt.Printf("   Profit %%:     %.4f%%\n", opp.EstimatedNetProfitPct)
			fmt.Printf("   Est. Profit: $%.2f\n", opp.EstimatedNetProfit)
			fmt.Printf("   Confidence:  %.2f\n", opp.Confidence)
			fmt.Printf("   Time:        %s\n", opp.CreatedAt.Format("2006-01-02 15:04:05"))
		}
		fmt.Println()
	}

	fmt.Println("===========================================")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var result int
		fmt.Sscanf(value, "%d", &result)
		return result
	}
	return defaultValue
}
