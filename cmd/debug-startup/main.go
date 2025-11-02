package main

import (
	"fmt"
	"log"

	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
)

func main() {
	fmt.Println("🔍 Debugging arb-engine startup...")

	// Test logger initialization
	fmt.Println("1. Testing logger initialization...")
	logger, err := common.NewLogger()
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer logger.Sync()
	fmt.Println("✅ Logger initialized successfully")

	// Test configuration loading
	fmt.Println("2. Testing configuration loading...")
	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("❌ Failed to load configuration: %v\n", err)
		return
	}
	fmt.Println("✅ Configuration loaded successfully")

	// Test configuration values
	fmt.Printf("3. Configuration details:\n")
	fmt.Printf("   Binance enabled: %v\n", cfg.Exchanges.Binance.Enabled)
	fmt.Printf("   Bybit enabled: %v\n", cfg.Exchanges.Bybit.Enabled)
	fmt.Printf("   Symbols: %v\n", cfg.Trading.Symbols)
	fmt.Printf("   Min profit %: %.2f\n", cfg.Trading.MinNetProfitPct)

	fmt.Println("✅ All tests passed! The arb-engine should work now.")
}
