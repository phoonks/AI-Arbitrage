package main

import (
	"fmt"
	"log"

	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
)

func main() {
	fmt.Println("🔍 Testing arb-engine components...")

	// Test logger
	fmt.Println("1. Testing logger...")
	logger, err := common.NewLogger()
	if err != nil {
		log.Fatalf("Logger error: %v", err)
	}
	defer logger.Sync()
	logger.Info("Logger test message")
	fmt.Println("✅ Logger working")

	// Test config
	fmt.Println("2. Testing config...")
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Config error: %v", err)
	}
	fmt.Printf("✅ Config loaded: Binance=%v, Bybit=%v\n",
		cfg.Exchanges.Binance.Enabled, cfg.Exchanges.Bybit.Enabled)

	fmt.Println("✅ All components working!")
}
