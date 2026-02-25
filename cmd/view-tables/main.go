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

	ctx := context.Background()

	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println("           AI ARBITRAGE - DATABASE TABLE VIEWER")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()

	// Get table counts
	tables := []string{
		"orders",
		"trades",
		"balances_snapshot",
		"arbitrage_opportunities",
		"asset_pairs",
		"exchange_configs",
		"risk_violations",
		"system_metrics",
	}

	fmt.Println("📊 TABLE ROW COUNTS")
	fmt.Println("───────────────────────────────────────────────────────────")
	fmt.Printf("%-30s | %s\n", "Table Name", "Row Count")
	fmt.Println("───────────────────────────────────────────────────────────")

	for _, table := range tables {
		var count int
		query := fmt.Sprintf("SELECT COUNT(*) FROM %s", table)
		err := db.Pool().QueryRow(ctx, query).Scan(&count)
		if err != nil {
			fmt.Printf("%-30s | Error: %v\n", table, err)
		} else {
			fmt.Printf("%-30s | %d\n", table, count)
		}
	}

	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()

	// Show asset pairs if any exist
	var assetPairCount int
	db.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM asset_pairs").Scan(&assetPairCount)

	if assetPairCount > 0 {
		fmt.Println("📋 ASSET PAIRS (First 20)")
		fmt.Println("───────────────────────────────────────────────────────────")
		fmt.Printf("%-20s | %-10s | %s\n", "Symbol", "Enabled", "Min Trade Value")
		fmt.Println("───────────────────────────────────────────────────────────")

		query := `
			SELECT symbol, enabled, min_trade_value_usd 
			FROM asset_pairs 
			ORDER BY symbol 
			LIMIT 20
		`
		rows, err := db.Pool().Query(ctx, query)
		if err != nil {
			fmt.Printf("Error querying asset pairs: %v\n", err)
		} else {
			defer rows.Close()
			for rows.Next() {
				var symbol string
				var enabled bool
				var minTradeValue float64
				if err := rows.Scan(&symbol, &enabled, &minTradeValue); err != nil {
					continue
				}
				enabledStr := "✅"
				if !enabled {
					enabledStr = "❌"
				}
				fmt.Printf("%-20s | %-10s | $%.2f\n", symbol, enabledStr, minTradeValue)
			}
		}
		fmt.Println()
	}

	// Show recent trades if any exist
	var tradeCount int
	db.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM trades").Scan(&tradeCount)

	if tradeCount > 0 {
		fmt.Println("💰 RECENT TRADES (Last 5)")
		fmt.Println("───────────────────────────────────────────────────────────")
		fmt.Printf("%-15s | %-10s | %s\n", "Symbol", "Net PnL", "Status")
		fmt.Println("───────────────────────────────────────────────────────────")

		query := `
			SELECT symbol, net_pnl, status 
			FROM trades 
			ORDER BY created_at DESC 
			LIMIT 5
		`
		rows, err := db.Pool().Query(ctx, query)
		if err != nil {
			fmt.Printf("Error querying trades: %v\n", err)
		} else {
			defer rows.Close()
			for rows.Next() {
				var symbol, status string
				var netPnl float64
				if err := rows.Scan(&symbol, &netPnl, &status); err != nil {
					continue
				}
				fmt.Printf("%-15s | $%-9.2f | %s\n", symbol, netPnl, status)
			}
		}
		fmt.Println()
	}

	// Show recent opportunities if any exist
	var oppCount int
	db.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM arbitrage_opportunities").Scan(&oppCount)

	if oppCount > 0 {
		fmt.Println("🎯 RECENT OPPORTUNITIES (Last 5)")
		fmt.Println("───────────────────────────────────────────────────────────")
		fmt.Printf("%-15s | %-10s | %s\n", "Symbol", "Profit %", "Executed")
		fmt.Println("───────────────────────────────────────────────────────────")

		query := `
			SELECT symbol, estimated_net_profit_pct, executed 
			FROM arbitrage_opportunities 
			ORDER BY created_at DESC 
			LIMIT 5
		`
		rows, err := db.Pool().Query(ctx, query)
		if err != nil {
			fmt.Printf("Error querying opportunities: %v\n", err)
		} else {
			defer rows.Close()
			for rows.Next() {
				var symbol string
				var profitPct float64
				var executed bool
				if err := rows.Scan(&symbol, &profitPct, &executed); err != nil {
					continue
				}
				executedStr := "✅"
				if !executed {
					executedStr = "❌"
				}
				fmt.Printf("%-15s | %-10.4f%% | %s\n", symbol, profitPct, executedStr)
			}
		}
		fmt.Println()
	}

	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Println()
	fmt.Println("💡 To view specific table data, use:")
	fmt.Println("   docker exec -it arb-postgres psql -U arbitrage -d arbitrage_db")
	fmt.Println("   Then run: SELECT * FROM <table_name>;")
	fmt.Println()
}
