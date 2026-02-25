package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
)

type TriangularPath struct {
	Path          string
	Step1Market   string
	Step2Market   string
	Step3Market   string
	StartAmount   float64
	EndAmount     float64
	ProfitUSDT    float64
	ProfitPercent float64
}

func main() {
	logger, _ := common.NewLogger()
	defer logger.Sync()

	fmt.Println("🔺 Testing Triangular Arbitrage on Binance")
	fmt.Println(strings.Repeat("=", 60))
	fmt.Println()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	// Create Binance adapter
	factory := adapters.NewAdapterFactory(logger)
	binance, err := factory.CreateBinanceAdapter(adapters.BinanceConfig{
		APIKey:    cfg.Exchanges.Binance.APIKey,
		SecretKey: cfg.Exchanges.Binance.SecretKey,
		BaseURL:   "https://api.binance.com",
	})
	if err != nil {
		log.Fatal(err)
	}
	defer binance.Close()

	ctx := context.Background()
	startAmount := 100.0 // Your 100 USDT
	feeRate := 0.001     // 0.1% per trade

	fmt.Printf("💰 Starting Amount: %.2f USDT\n", startAmount)
	fmt.Printf("📊 Fee Rate: %.2f%% per trade\n", feeRate*100)
	fmt.Println()

	// Common triangular paths on Binance
	paths := []struct {
		name   string
		step1  string // USDT → Asset1
		step2  string // Asset1 → Asset2
		step3  string // Asset2 → USDT
		asset1 string
		asset2 string
	}{
		{"USDT→BTC→ETH→USDT", "BTC/USDT", "ETH/BTC", "ETH/USDT", "BTC", "ETH"},
		{"USDT→BTC→BNB→USDT", "BTC/USDT", "BNB/BTC", "BNB/USDT", "BTC", "BNB"},
		{"USDT→ETH→BNB→USDT", "ETH/USDT", "BNB/ETH", "BNB/USDT", "ETH", "BNB"},
		{"USDT→BTC→SOL→USDT", "BTC/USDT", "SOL/BTC", "SOL/USDT", "BTC", "SOL"},
		{"USDT→ETH→SOL→USDT", "ETH/USDT", "SOL/ETH", "SOL/USDT", "ETH", "SOL"},
		{"USDT→BNB→ETH→USDT", "BNB/USDT", "ETH/BNB", "ETH/USDT", "BNB", "ETH"},
	}

	var opportunities []TriangularPath

	for _, path := range paths {
		result := checkTriangularPath(ctx, binance, path.name, path.step1, path.step2, path.step3, startAmount, feeRate)
		if result != nil {
			opportunities = append(opportunities, *result)
		}
		time.Sleep(200 * time.Millisecond)
	}

	// Sort by profit
	if len(opportunities) == 0 {
		fmt.Println("❌ No profitable triangular arbitrage opportunities found")
		fmt.Println()
		fmt.Println("💡 This is normal - triangular arbitrage opportunities are rare")
		fmt.Println("💡 But when they appear, they're more profitable than cross-exchange!")
		return
	}

	fmt.Println("\n🎯 PROFITABLE OPPORTUNITIES FOUND:")
	fmt.Println(strings.Repeat("=", 60))

	for i, opp := range opportunities {
		fmt.Printf("\n%d. %s\n", i+1, opp.Path)
		fmt.Printf("   Start: %.2f USDT\n", opp.StartAmount)
		fmt.Printf("   End: %.2f USDT\n", opp.EndAmount)
		fmt.Printf("   Profit: %.4f USDT (%.4f%%)\n", opp.ProfitUSDT, opp.ProfitPercent)
		fmt.Printf("   Markets: %s → %s → %s\n", opp.Step1Market, opp.Step2Market, opp.Step3Market)
	}

	fmt.Println("\n💡 Triangular Arbitrage Benefits:")
	fmt.Println("   ✅ Only need funds on ONE exchange")
	fmt.Println("   ✅ No transfer delays or fees")
	fmt.Println("   ✅ Faster execution (all on Binance)")
	fmt.Println("   ✅ Your 100 USDT is enough to start!")
}

func checkTriangularPath(ctx context.Context, binance adapters.ExchangeAdapter, pathName, step1, step2, step3 string, startAmount, feeRate float64) *TriangularPath {
	// Get prices for all three markets
	book1, err1 := binance.GetSnapshot(ctx, step1)
	book2, err2 := binance.GetSnapshot(ctx, step2)
	book3, err3 := binance.GetSnapshot(ctx, step3)

	if err1 != nil || err2 != nil || err3 != nil {
		fmt.Printf("⚠️  %s: Failed to get market data\n", pathName)
		return nil
	}

	if len(book1.Asks) == 0 || len(book2.Asks) == 0 || len(book3.Bids) == 0 {
		return nil
	}

	// Step 1: USDT → Asset1 (buy at ask price)
	price1 := book1.Asks[0].Price
	amount1 := startAmount / price1
	amount1AfterFee := amount1 * (1 - feeRate)

	// Step 2: Asset1 → Asset2 (buy at ask price)
	price2 := book2.Asks[0].Price
	amount2 := amount1AfterFee / price2
	amount2AfterFee := amount2 * (1 - feeRate)

	// Step 3: Asset2 → USDT (sell at bid price)
	price3 := book3.Bids[0].Price
	finalAmount := amount2AfterFee * price3
	finalAmountAfterFee := finalAmount * (1 - feeRate)

	profit := finalAmountAfterFee - startAmount
	profitPercent := (profit / startAmount) * 100

	fmt.Printf("📊 %s\n", pathName)
	fmt.Printf("   Step 1: %.2f USDT → %.8f (price: %.2f)\n", startAmount, amount1AfterFee, price1)
	fmt.Printf("   Step 2: %.8f → %.8f (price: %.8f)\n", amount1AfterFee, amount2AfterFee, price2)
	fmt.Printf("   Step 3: %.8f → %.2f USDT (price: %.2f)\n", amount2AfterFee, finalAmountAfterFee, price3)
	fmt.Printf("   Result: %.4f USDT profit (%.4f%%)\n", profit, profitPercent)

	if profitPercent > 0.05 { // Profitable if > 0.05%
		fmt.Printf("   ✅ PROFITABLE!\n")
		return &TriangularPath{
			Path:          pathName,
			Step1Market:   step1,
			Step2Market:   step2,
			Step3Market:   step3,
			StartAmount:   startAmount,
			EndAmount:     finalAmountAfterFee,
			ProfitUSDT:    profit,
			ProfitPercent: profitPercent,
		}
	}

	return nil
}
