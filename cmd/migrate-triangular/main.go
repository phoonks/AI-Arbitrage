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
)

func main() {
	logger, _ := common.NewLogger()
	defer logger.Sync()

	fmt.Println("🔄 Creating triangular_opportunities table...")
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

	// Read SQL file
	sqlBytes, err := os.ReadFile("scripts/add-triangular-table.sql")
	if err != nil {
		log.Fatal("Failed to read SQL file:", err)
	}

	// Execute SQL
	_, err = db.Pool().Exec(ctx, string(sqlBytes))
	if err != nil {
		log.Fatal("Failed to execute SQL:", err)
	}

	fmt.Println("✅ Table created successfully!")
	fmt.Println()
	fmt.Println("📊 Table: triangular_opportunities")
	fmt.Println("   - Stores triangular arbitrage opportunities")
	fmt.Println("   - Tracks 3-step trading paths")
	fmt.Println("   - Records profits and execution status")
	fmt.Println()
	fmt.Println("🚀 Ready to detect triangular arbitrage opportunities!")
}
