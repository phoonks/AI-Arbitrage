package main

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

type SpreadInfo struct {
	Symbol       string
	BuyExchange  string
	BuyPrice     float64
	SellExchange string
	SellPrice    float64
	SpreadPct    float64
	NetProfitPct float64
	Valid        bool
}

func main() {
	// Initialize logger
	logger, err := common.NewLogger()
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer logger.Sync()

	fmt.Println("🔍 Checking spreads across 6 exchanges: Binance, Bybit, OKX, KuCoin, Gate.io, Bitget...")
	fmt.Println()

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Failed to load configuration", zap.Error(err))
	}

	// Create adapter factory
	adapterFactory := adapters.NewAdapterFactory(logger)

	// Initialize all adapters
	exchanges := make(map[string]adapters.ExchangeAdapter)

	// Binance
	binanceConfig := adapters.BinanceConfig{
		APIKey:    cfg.Exchanges.Binance.APIKey,
		SecretKey: cfg.Exchanges.Binance.SecretKey,
		BaseURL:   cfg.Exchanges.Binance.BaseURL,
		WSBaseURL: cfg.Exchanges.Binance.WSBaseURL,
		Testnet:   cfg.Exchanges.Binance.Testnet,
	}
	binanceAdapter, _ := adapterFactory.CreateBinanceAdapter(binanceConfig)
	exchanges["Binance"] = binanceAdapter

	// Bybit
	bybitConfig := adapters.BybitConfig{
		APIKey:    cfg.Exchanges.Bybit.APIKey,
		SecretKey: cfg.Exchanges.Bybit.SecretKey,
		BaseURL:   cfg.Exchanges.Bybit.BaseURL,
		WSBaseURL: cfg.Exchanges.Bybit.WSBaseURL,
		Testnet:   cfg.Exchanges.Bybit.Testnet,
	}
	bybitAdapter, _ := adapterFactory.CreateBybitAdapter(bybitConfig)
	exchanges["Bybit"] = bybitAdapter

	// OKX
	okxConfig := adapters.OKXConfig{
		APIKey:    "",
		SecretKey: "",
		BaseURL:   "https://www.okx.com",
		WSBaseURL: "wss://ws.okx.com:8443/ws/v5/public",
	}
	okxAdapter, _ := adapterFactory.CreateOKXAdapter(okxConfig)
	exchanges["OKX"] = okxAdapter

	// KuCoin
	kucoinConfig := adapters.KuCoinConfig{
		APIKey:    "",
		SecretKey: "",
		BaseURL:   "https://api.kucoin.com",
	}
	kucoinAdapter, _ := adapterFactory.CreateKuCoinAdapter(kucoinConfig)
	exchanges["KuCoin"] = kucoinAdapter

	// Gate.io
	gateConfig := adapters.GateConfig{
		APIKey:    "",
		SecretKey: "",
		BaseURL:   "https://api.gateio.ws",
		WSBaseURL: "wss://api.gateio.ws/ws/v4/",
	}
	gateAdapter, _ := adapterFactory.CreateGateAdapter(gateConfig)
	exchanges["Gate.io"] = gateAdapter

	// Bitget
	bitgetConfig := adapters.BitgetConfig{
		APIKey:    "",
		SecretKey: "",
		BaseURL:   "https://api.bitget.com",
		WSBaseURL: "wss://ws.bitget.com/v2/ws/public",
	}
	bitgetAdapter, _ := adapterFactory.CreateBitgetAdapter(bitgetConfig)
	exchanges["Bitget"] = bitgetAdapter

	// Test symbols
	testSymbols := []string{
		"BTC/USDT",
		"ETH/USDT",
		"SOL/USDT",
		"BNB/USDT",
		"XRP/USDT",
		"DOGE/USDT",
		"SHIB/USDT",
		"PEPE/USDT",
		"ADA/USDT",
		"AVAX/USDT",
		"DOT/USDT",
		"MATIC/USDT",
		"LINK/USDT",
		"UNI/USDT",
	}

	ctx := context.Background()
	var allSpreads []SpreadInfo

	fmt.Println("Fetching orderbook data from all exchanges...")
	fmt.Println()

	for _, symbol := range testSymbols {
		fmt.Printf("Checking %s...\n", symbol)
		spreads := findBestSpread(ctx, symbol, exchanges)
		if spreads != nil && spreads.Valid {
			allSpreads = append(allSpreads, *spreads)
		}
		time.Sleep(300 * time.Millisecond) // Rate limiting
	}

	// Sort by net profit percentage (descending)
	sort.Slice(allSpreads, func(i, j int) bool {
		return allSpreads[i].NetProfitPct > allSpreads[j].NetProfitPct
	})

	// Display results
	fmt.Println(strings.Repeat("=", 130))
	fmt.Println("BEST ARBITRAGE OPPORTUNITIES (Sorted by Net Profit %)")
	fmt.Println(strings.Repeat("=", 130))
	fmt.Printf("%-15s %-15s %-12s %-15s %-12s %-10s %-10s\n",
		"SYMBOL", "BUY_EXCHANGE", "BUY_PRICE", "SELL_EXCHANGE", "SELL_PRICE", "SPREAD%", "NET_PROFIT%")
	fmt.Println(strings.Repeat("-", 130))

	for _, s := range allSpreads {
		// Color code based on profitability
		profitIndicator := "  "
		if s.NetProfitPct >= 0.2 {
			profitIndicator = "🟢" // Good opportunity
		} else if s.NetProfitPct >= 0.1 {
			profitIndicator = "🟡" // Marginal
		} else if s.NetProfitPct > 0 {
			profitIndicator = "⚪" // Small spread
		} else {
			profitIndicator = "🔴" // Negative
		}

		fmt.Printf("%s %-13s %-15s $%-11.6f %-15s $%-11.6f %-9.4f%% %-9.4f%%\n",
			profitIndicator,
			s.Symbol,
			s.BuyExchange,
			s.BuyPrice,
			s.SellExchange,
			s.SellPrice,
			s.SpreadPct,
			s.NetProfitPct)
	}

	fmt.Println()
	fmt.Println("Legend:")
	fmt.Println("🟢 = Net profit >= 0.2% (Good opportunity)")
	fmt.Println("🟡 = Net profit >= 0.1% (Marginal)")
	fmt.Println("⚪ = Net profit > 0% (Small spread)")
	fmt.Println("🔴 = Net profit < 0% (Negative after fees)")
	fmt.Println()
	fmt.Println("Note: Net profit % accounts for 0.1% trading fees on each exchange (0.2% total)")

	// Close all adapters
	for _, adapter := range exchanges {
		adapter.Close()
	}
}

func findBestSpread(ctx context.Context, symbol string, exchanges map[string]adapters.ExchangeAdapter) *SpreadInfo {
	// Fetch orderbooks from all exchanges with timeout
	prices := make(map[string]struct {
		Bid   float64
		Ask   float64
		Valid bool
	})

	for name, adapter := range exchanges {
		// Create timeout context for each exchange
		fetchCtx, cancel := context.WithTimeout(ctx, 5*time.Second)

		book, err := adapter.GetSnapshot(fetchCtx, symbol)
		cancel()

		if err != nil || len(book.Bids) == 0 || len(book.Asks) == 0 {
			prices[name] = struct {
				Bid   float64
				Ask   float64
				Valid bool
			}{Valid: false}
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
	}

	// Find best arbitrage opportunity across all exchange pairs
	var bestSpread *SpreadInfo
	feeRate := 0.001 // 0.1% per trade

	for buyExName, buyEx := range prices {
		if !buyEx.Valid {
			continue
		}

		for sellExName, sellEx := range prices {
			if !sellEx.Valid || buyExName == sellExName {
				continue
			}

			buyPrice := buyEx.Ask
			sellPrice := sellEx.Bid

			if sellPrice <= buyPrice {
				continue
			}

			// Calculate net profit
			grossProfit := sellPrice - buyPrice
			netProfit := grossProfit - (buyPrice * feeRate) - (sellPrice * feeRate)
			netProfitPct := (netProfit / buyPrice) * 100
			spreadPct := (grossProfit / buyPrice) * 100

			if bestSpread == nil || netProfitPct > bestSpread.NetProfitPct {
				bestSpread = &SpreadInfo{
					Symbol:       symbol,
					BuyExchange:  buyExName,
					BuyPrice:     buyPrice,
					SellExchange: sellExName,
					SellPrice:    sellPrice,
					SpreadPct:    spreadPct,
					NetProfitPct: netProfitPct,
					Valid:        true,
				}
			}
		}
	}

	return bestSpread
}
