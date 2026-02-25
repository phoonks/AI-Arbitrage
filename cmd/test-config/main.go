package main

import (
	"fmt"
	"log"

	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	fmt.Printf("Monitor Only Mode: %v\n", cfg.Trading.MonitorOnly)
	fmt.Printf("Database Password: %s\n", cfg.Database.Password)

	if cfg.Trading.MonitorOnly {
		fmt.Println("✅ Monitor-only mode is ENABLED")
	} else {
		fmt.Println("❌ Monitor-only mode is DISABLED")
	}
}
