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

func main() {
	logger, _ := common.NewLogger()
	defer logger.Sync()

	fmt.Println("🔍 Testing Detector - Checking for Opportunities...")
	fmt.Println()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	// Create adapters
	factory := adapters.NewAdapterFactory(logger)

	exchanges := make(map[string]adapters.ExchangeAdapter)

	// Binance
	binance, _ := factory.CreateBinanceAdapter(adapters.BinanceConfig{
		BaseURL: "https://api.binance.com",
	})
	exchanges["Binance"] = binance

	// Bybit
	bybit, _ := factory.CreateBybitAdapter(adapters.BybitConfig{
		BaseURL: "https://api.bybit.com",
	})
	exchanges["Bybit"] = bybit

	// OKX
	okx, _ := factory.CreateOKXAdapter(adapters.OKXConfig{
		BaseURL: "https://www.okx.com",
	})
	exchanges["OKX"] = okx

	// KuCoin
	kucoin, _ := factory.CreateKuCoinAdapter(adapters.KuCoinConfig{
		BaseURL: "https://api.kucoin.com",
	})
	exchanges["KuCoin"] = kucoin

	// Gate.io
	gate, _ := factory.CreateGateAdapter(adapters.GateConfig{
		BaseURL: "https://api.gateio.ws",
	})
	exchanges["Gate.io"] = gate

	// Bitget
	bitget, _ := factory.CreateBitgetAdapter(adapters.BitgetConfig{
		BaseURL: "https://api.bitget.com",
	})
	exchanges["Bitget"] = bitget

	// Test symbols
	testSymbols := []string{"BTC/USDT", "ETH/USDT", "SOL/USDT", "DOGE/USDT", "PEPE/USDT"}

	ctx := context.Background()

	for _, symbol := range testSymbols {
		fmt.Printf("\n📊 Checking %s:\n", symbol)

		prices := make(map[string]struct {
			Bid   float64
			Ask   float64
			Valid bool
		})

		// Fetch prices from all exchanges
		for name, adapter := range exchanges {
			book, err := adapter.GetSnapshot(ctx, symbol)
			if err != nil || len(book.Bids) == 0 || len(book.Asks) == 0 {
				fmt.Printf("   ❌ %s: Failed to get data\n", name)
				continue
			}

			prices[name] = struct {
				Bid   float64
				Ask   float64
				Valid bool
			}{
				Bid:   book.Bids[0].Price,
				Ask:   book.Asks[0].Price,
				Valid: true,
			}

			fmt.Printf("   ✅ %s: Bid=$%.6f Ask=$%.6f\n", name, book.Bids[0].Price, book.Asks[0].Price)
		}

		// Find best arbitrage
		var bestSpread float64
		var bestBuyEx, bestSellEx string
		var bestBuyPrice, bestSellPrice float64

		for buyEx, buyData := range prices {
			if !buyData.Valid {
				continue
			}
			for sellEx, sellData := range prices {
				if !sellData.Valid || buyEx == sellEx {
					continue
				}

				buyPrice := buyData.Ask
				sellPrice := sellData.Bid

				if sellPrice > buyPrice {
					spread := (sellPrice - buyPrice) / buyPrice * 100
					netProfit := spread - 0.2 // Subtract 0.2% fees

					if netProfit > bestSpread {
						bestSpread = netProfit
						bestBuyEx = buyEx
						bestSellEx = sellEx
						bestBuyPrice = buyPrice
						bestSellPrice = sellPrice
					}
				}
			}
		}

		if bestSpread > -0.5 {
			fmt.Printf("\n   💰 BEST OPPORTUNITY:\n")
			fmt.Printf("      Buy on %s: $%.6f\n", bestBuyEx, bestBuyPrice)
			fmt.Printf("      Sell on %s: $%.6f\n", bestSellEx, bestSellPrice)
			fmt.Printf("      Gross Spread: %.4f%%\n", (bestSellPrice-bestBuyPrice)/bestBuyPrice*100)
			fmt.Printf("      Net Profit (after 0.2%% fees): %.4f%%\n", bestSpread)

			if bestSpread > 0 {
				fmt.Printf("      ✅ PROFITABLE!\n")
			} else {
				fmt.Printf("      ❌ Not profitable after fees\n")
			}
		} else {
			fmt.Printf("\n   ⚠️  No arbitrage opportunity (all spreads < -0.5%%)\n")
		}

		time.Sleep(500 * time.Millisecond)
	}

	fmt.Println("\n" + strings.Repeat("=", 80))
	fmt.Println("💡 If you see opportunities here but not in your engine:")
	fmt.Println("   1. Check your config.yaml min_net_profit_pct setting")
	fmt.Println("   2. Check engine logs for WebSocket connection errors")
	fmt.Println("   3. Verify database is saving opportunities")
	fmt.Println("   4. Check if detector is actually running")
}
