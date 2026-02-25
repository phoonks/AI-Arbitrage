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
	BinanceBid   float64
	BinanceAsk   float64
	BybitBid     float64
	BybitAsk     float64
	SpreadPct    float64
	Direction    string
	NetProfitPct float64
	BinanceValid bool
	BybitValid   bool
}

func main() {
	// Initialize logger
	logger, err := common.NewLogger()
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer logger.Sync()

	fmt.Println("🔍 Checking spreads between Binance and Bybit...")
	fmt.Println()

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Failed to load configuration", zap.Error(err))
	}

	// Create adapter factory
	adapterFactory := adapters.NewAdapterFactory(logger)

	// Initialize Binance adapter
	binanceConfig := adapters.BinanceConfig{
		APIKey:    cfg.Exchanges.Binance.APIKey,
		SecretKey: cfg.Exchanges.Binance.SecretKey,
		BaseURL:   cfg.Exchanges.Binance.BaseURL,
		WSBaseURL: cfg.Exchanges.Binance.WSBaseURL,
		Testnet:   cfg.Exchanges.Binance.Testnet,
	}

	binanceAdapter, err := adapterFactory.CreateBinanceAdapter(binanceConfig)
	if err != nil {
		logger.Fatal("Failed to create Binance adapter", zap.Error(err))
	}

	// Initialize Bybit adapter
	bybitConfig := adapters.BybitConfig{
		APIKey:    cfg.Exchanges.Bybit.APIKey,
		SecretKey: cfg.Exchanges.Bybit.SecretKey,
		BaseURL:   cfg.Exchanges.Bybit.BaseURL,
		WSBaseURL: cfg.Exchanges.Bybit.WSBaseURL,
		Testnet:   cfg.Exchanges.Bybit.Testnet,
	}

	bybitAdapter, err := adapterFactory.CreateBybitAdapter(bybitConfig)
	if err != nil {
		logger.Fatal("Failed to create Bybit adapter", zap.Error(err))
	}

	// Test symbols - including popular meme coins
	testSymbols := []string{
		// Major coins
		"BTC/USDT",
		"ETH/USDT",
		"SOL/USDT",
		"BNB/USDT",
		"XRP/USDT",

		// Popular meme coins
		"DOGE/USDT",
		"SHIB/USDT",
		"PEPE/USDT",
		"FLOKI/USDT",
		"BONK/USDT",
		"WIF/USDT",
		"BOME/USDT",

		// Other altcoins
		"AVAX/USDT",
		"LINK/USDT",
		"UNI/USDT",
		"MATIC/USDT",
		"DOT/USDT",
		"ADA/USDT",
	}

	ctx := context.Background()
	var spreads []SpreadInfo

	fmt.Println("Fetching orderbook data...")
	fmt.Println()

	for _, symbol := range testSymbols {
		spread := checkSpread(ctx, symbol, binanceAdapter, bybitAdapter, cfg)
		if spread != nil {
			spreads = append(spreads, *spread)
		}
		time.Sleep(100 * time.Millisecond) // Rate limiting
	}

	// Sort by net profit percentage (descending)
	sort.Slice(spreads, func(i, j int) bool {
		return spreads[i].NetProfitPct > spreads[j].NetProfitPct
	})

	// Display results
	fmt.Println(strings.Repeat("=", 120))
	fmt.Println("SPREAD ANALYSIS RESULTS (Sorted by Net Profit %)")
	fmt.Println(strings.Repeat("=", 120))
	fmt.Printf("%-15s %-12s %-12s %-12s %-12s %-10s %-20s %-10s\n",
		"SYMBOL", "BIN_BID", "BIN_ASK", "BYB_BID", "BYB_ASK", "SPREAD%", "DIRECTION", "NET_PROFIT%")
	fmt.Println(strings.Repeat("-", 120))

	for _, s := range spreads {
		if !s.BinanceValid || !s.BybitValid {
			continue
		}

		// Color code based on profitability
		profitIndicator := "  "
		if s.NetProfitPct >= 0.2 {
			profitIndicator = "🟢" // Good opportunity
		} else if s.NetProfitPct >= 0.1 {
			profitIndicator = "🟡" // Marginal
		} else if s.NetProfitPct > 0 {
			profitIndicator = "⚪" // Small spread
		}

		fmt.Printf("%s %-13s $%-11.6f $%-11.6f $%-11.6f $%-11.6f %-9.4f%% %-20s %-9.4f%%\n",
			profitIndicator,
			s.Symbol,
			s.BinanceBid,
			s.BinanceAsk,
			s.BybitBid,
			s.BybitAsk,
			s.SpreadPct,
			s.Direction,
			s.NetProfitPct)
	}

	fmt.Println()
	fmt.Println("Legend:")
	fmt.Println("🟢 = Net profit >= 0.2% (Good opportunity)")
	fmt.Println("🟡 = Net profit >= 0.1% (Marginal)")
	fmt.Println("⚪ = Net profit > 0% (Small spread)")
	fmt.Println()
	fmt.Println("Note: Net profit % accounts for 0.1% trading fees on both exchanges")

	// Close adapters
	binanceAdapter.Close()
	bybitAdapter.Close()
}

func checkSpread(ctx context.Context, symbol string, binance, bybit adapters.ExchangeAdapter, cfg *config.Config) *SpreadInfo {
	spread := &SpreadInfo{
		Symbol: symbol,
	}

	// Get Binance orderbook
	binanceBook, err := binance.GetSnapshot(ctx, symbol)
	if err != nil {
		spread.BinanceValid = false
	} else if len(binanceBook.Bids) > 0 && len(binanceBook.Asks) > 0 {
		spread.BinanceBid = binanceBook.Bids[0].Price
		spread.BinanceAsk = binanceBook.Asks[0].Price
		spread.BinanceValid = true
	}

	// Get Bybit orderbook
	bybitBook, err := bybit.GetSnapshot(ctx, symbol)
	if err != nil {
		spread.BybitValid = false
	} else if len(bybitBook.Bids) > 0 && len(bybitBook.Asks) > 0 {
		spread.BybitBid = bybitBook.Bids[0].Price
		spread.BybitAsk = bybitBook.Asks[0].Price
		spread.BybitValid = true
	}

	if !spread.BinanceValid || !spread.BybitValid {
		return spread
	}

	// Calculate spreads in both directions
	feeRate := 0.001 // 0.1% per trade

	// Direction 1: Buy on Binance, Sell on Bybit
	buyPrice1 := spread.BinanceAsk
	sellPrice1 := spread.BybitBid
	grossProfit1 := sellPrice1 - buyPrice1
	netProfit1 := grossProfit1 - (buyPrice1 * feeRate) - (sellPrice1 * feeRate)
	netProfitPct1 := (netProfit1 / buyPrice1) * 100

	// Direction 2: Buy on Bybit, Sell on Binance
	buyPrice2 := spread.BybitAsk
	sellPrice2 := spread.BinanceBid
	grossProfit2 := sellPrice2 - buyPrice2
	netProfit2 := grossProfit2 - (buyPrice2 * feeRate) - (sellPrice2 * feeRate)
	netProfitPct2 := (netProfit2 / buyPrice2) * 100

	// Choose the better direction
	if netProfitPct1 > netProfitPct2 {
		spread.Direction = "Binance→Bybit"
		spread.SpreadPct = (grossProfit1 / buyPrice1) * 100
		spread.NetProfitPct = netProfitPct1
	} else {
		spread.Direction = "Bybit→Binance"
		spread.SpreadPct = (grossProfit2 / buyPrice2) * 100
		spread.NetProfitPct = netProfitPct2
	}

	return spread
}
