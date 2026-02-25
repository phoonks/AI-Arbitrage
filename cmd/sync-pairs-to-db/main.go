package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/config"
	"github.com/ai-arbitrage/spot-arbitrage/internal/storage"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

func main() {
	logger, err := common.NewLogger()
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer logger.Sync()

	fmt.Println("🔄 Syncing trading pairs to database...")
	fmt.Println()

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("Failed to load configuration", zap.Error(err))
	}

	// Connect to database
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
		logger.Fatal("Failed to connect to database", zap.Error(err))
	}
	defer db.Close()

	fmt.Println("✅ Connected to database")
	fmt.Println()

	// Fetch pairs from all exchanges
	allPairs := make(map[string]map[string]bool)

	exchanges := []struct {
		name    string
		fetcher func() ([]string, error)
	}{
		{"binance", fetchBinancePairs},
		{"bybit", fetchBybitPairs},
		{"okx", fetchOKXPairs},
		{"kucoin", fetchKuCoinPairs},
		{"gate", fetchGatePairs},
		{"bitget", fetchBitgetPairs},
	}

	for _, ex := range exchanges {
		fmt.Printf("📥 Fetching from %s...\n", strings.ToUpper(ex.name))
		pairs, err := ex.fetcher()
		if err != nil {
			logger.Warn("Failed to fetch pairs", zap.String("exchange", ex.name), zap.Error(err))
			continue
		}
		fmt.Printf("   ✅ Found %d pairs\n", len(pairs))

		for _, pair := range pairs {
			if allPairs[pair] == nil {
				allPairs[pair] = make(map[string]bool)
			}
			allPairs[pair][ex.name] = true
		}
		time.Sleep(500 * time.Millisecond)
	}

	fmt.Println()

	// Find common pairs
	type PairInfo struct {
		Symbol    string
		Exchanges []string
		Count     int
	}

	var commonPairs []PairInfo
	for symbol, exchanges := range allPairs {
		if len(exchanges) >= 2 {
			exchangeList := make([]string, 0, len(exchanges))
			for ex := range exchanges {
				exchangeList = append(exchangeList, ex)
			}
			sort.Strings(exchangeList)
			commonPairs = append(commonPairs, PairInfo{
				Symbol:    symbol,
				Exchanges: exchangeList,
				Count:     len(exchanges),
			})
		}
	}

	sort.Slice(commonPairs, func(i, j int) bool {
		if commonPairs[i].Count != commonPairs[j].Count {
			return commonPairs[i].Count > commonPairs[j].Count
		}
		return commonPairs[i].Symbol < commonPairs[j].Symbol
	})

	fmt.Printf("Found %d pairs on 2+ exchanges\n", len(commonPairs))
	fmt.Println()

	// Save to database
	assetPairRepo := storage.NewAssetPairRepository(db.Pool())

	fmt.Println("💾 Saving to database...")
	savedCount := 0
	updatedCount := 0
	skippedCount := 0

	for _, pair := range commonPairs {
		// Only save pairs on 3+ exchanges (better liquidity)
		if pair.Count < 3 {
			skippedCount++
			continue
		}

		existing, err := assetPairRepo.GetBySymbol(ctx, pair.Symbol)

		if err != nil {
			// Create new pair
			newPair := &storage.AssetPair{
				Symbol:           pair.Symbol,
				BaseAsset:        extractBase(pair.Symbol),
				QuoteAsset:       "USDT",
				Enabled:          pair.Count >= 4, // Enable if on 4+ exchanges
				MinTradeValueUSD: 100.0,
			}

			if err := assetPairRepo.Create(ctx, newPair); err != nil {
				logger.Warn("Failed to create pair", zap.String("symbol", pair.Symbol), zap.Error(err))
				continue
			}
			savedCount++
		} else {
			// Update existing
			existing.Enabled = pair.Count >= 4
			if err := assetPairRepo.Update(ctx, existing); err != nil {
				logger.Warn("Failed to update pair", zap.String("symbol", pair.Symbol), zap.Error(err))
				continue
			}
			updatedCount++
		}
	}

	fmt.Println()
	fmt.Println("✅ Sync completed!")
	fmt.Printf("   New pairs: %d\n", savedCount)
	fmt.Printf("   Updated: %d\n", updatedCount)
	fmt.Printf("   Skipped (< 3 exchanges): %d\n", skippedCount)
	fmt.Println()

	// Show statistics
	countStats := make(map[int]int)
	for _, pair := range commonPairs {
		if pair.Count >= 3 {
			countStats[pair.Count]++
		}
	}

	fmt.Println("📊 Saved pairs by exchange count:")
	for count := 6; count >= 3; count-- {
		if countStats[count] > 0 {
			enabled := "✅ ENABLED"
			if count < 4 {
				enabled = "⚪ DISABLED"
			}
			fmt.Printf("   %d exchanges: %d pairs %s\n", count, countStats[count], enabled)
		}
	}

	fmt.Println()
	fmt.Println("💡 Pairs on 4+ exchanges are enabled for trading")
	fmt.Println("💡 Run your engine to start monitoring these pairs!")
}

func extractBase(symbol string) string {
	parts := strings.Split(symbol, "/")
	if len(parts) == 2 {
		return parts[0]
	}
	return symbol
}

func fetchBinancePairs() ([]string, error) {
	return fetchPairs("https://api.binance.com/api/v3/exchangeInfo", "binance")
}

func fetchBybitPairs() ([]string, error) {
	return fetchPairs("https://api.bybit.com/v5/market/instruments-info?category=spot", "bybit")
}

func fetchOKXPairs() ([]string, error) {
	return fetchPairs("https://www.okx.com/api/v5/public/instruments?instType=SPOT", "okx")
}

func fetchKuCoinPairs() ([]string, error) {
	return fetchPairs("https://api.kucoin.com/api/v1/symbols", "kucoin")
}

func fetchGatePairs() ([]string, error) {
	return fetchPairs("https://api.gateio.ws/api/v4/spot/currency_pairs", "gate")
}

func fetchBitgetPairs() ([]string, error) {
	return fetchPairs("https://api.bitget.com/api/v2/spot/public/symbols", "bitget")
}

func fetchPairs(url, exchange string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var pairs []string

	switch exchange {
	case "binance":
		var data struct {
			Symbols []struct {
				Symbol     string `json:"symbol"`
				BaseAsset  string `json:"baseAsset"`
				QuoteAsset string `json:"quoteAsset"`
				Status     string `json:"status"`
			} `json:"symbols"`
		}
		json.NewDecoder(resp.Body).Decode(&data)
		for _, s := range data.Symbols {
			if s.Status == "TRADING" && s.QuoteAsset == "USDT" {
				pairs = append(pairs, s.BaseAsset+"/USDT")
			}
		}

	case "bybit":
		var data struct {
			Result struct {
				List []struct {
					Symbol string `json:"symbol"`
					Status string `json:"status"`
				} `json:"list"`
			} `json:"result"`
		}
		json.NewDecoder(resp.Body).Decode(&data)
		for _, s := range data.Result.List {
			if s.Status == "Trading" && strings.HasSuffix(s.Symbol, "USDT") {
				base := strings.TrimSuffix(s.Symbol, "USDT")
				pairs = append(pairs, base+"/USDT")
			}
		}

	case "okx":
		var data struct {
			Data []struct {
				InstID string `json:"instId"`
				State  string `json:"state"`
			} `json:"data"`
		}
		json.NewDecoder(resp.Body).Decode(&data)
		for _, s := range data.Data {
			if s.State == "live" && strings.HasSuffix(s.InstID, "-USDT") {
				pairs = append(pairs, strings.ReplaceAll(s.InstID, "-", "/"))
			}
		}

	case "kucoin":
		var data struct {
			Data []struct {
				Symbol        string `json:"symbol"`
				QuoteCurrency string `json:"quoteCurrency"`
				EnableTrading bool   `json:"enableTrading"`
			} `json:"data"`
		}
		json.NewDecoder(resp.Body).Decode(&data)
		for _, s := range data.Data {
			if s.EnableTrading && s.QuoteCurrency == "USDT" {
				pairs = append(pairs, strings.ReplaceAll(s.Symbol, "-", "/"))
			}
		}

	case "gate":
		var data []struct {
			ID          string `json:"id"`
			Quote       string `json:"quote"`
			TradeStatus string `json:"trade_status"`
		}
		json.NewDecoder(resp.Body).Decode(&data)
		for _, s := range data {
			if s.TradeStatus == "tradable" && s.Quote == "USDT" {
				pairs = append(pairs, strings.ReplaceAll(s.ID, "_", "/"))
			}
		}

	case "bitget":
		var data struct {
			Data []struct {
				Symbol string `json:"symbol"`
				Status string `json:"status"`
			} `json:"data"`
		}
		json.NewDecoder(resp.Body).Decode(&data)
		for _, s := range data.Data {
			if s.Status == "online" && strings.HasSuffix(s.Symbol, "USDT") {
				base := strings.TrimSuffix(s.Symbol, "USDT")
				pairs = append(pairs, base+"/USDT")
			}
		}
	}

	return pairs, nil
}
