package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
)

func main() {
	logger, _ := common.NewLogger()
	defer logger.Sync()

	fmt.Println("🔄 Finding common trading pairs across all exchanges...")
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
			fmt.Printf("   ❌ Error: %v\n", err)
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

	// Analyze results
	fmt.Println()
	fmt.Println("📊 Analysis Results:")
	fmt.Println()

	type PairInfo struct {
		Symbol    string
		Exchanges []string
		Count     int
	}

	var results []PairInfo
	for symbol, exchanges := range allPairs {
		if len(exchanges) >= 2 {
			exchangeList := make([]string, 0, len(exchanges))
			for ex := range exchanges {
				exchangeList = append(exchangeList, ex)
			}
			sort.Strings(exchangeList)
			results = append(results, PairInfo{
				Symbol:    symbol,
				Exchanges: exchangeList,
				Count:     len(exchanges),
			})
		}
	}

	// Sort by exchange count (descending)
	sort.Slice(results, func(i, j int) bool {
		if results[i].Count != results[j].Count {
			return results[i].Count > results[j].Count
		}
		return results[i].Symbol < results[j].Symbol
	})

	// Statistics
	countStats := make(map[int]int)
	for _, r := range results {
		countStats[r.Count]++
	}

	fmt.Println("Pairs by exchange count:")
	for count := 6; count >= 2; count-- {
		if countStats[count] > 0 {
			fmt.Printf("  %d exchanges: %d pairs\n", count, countStats[count])
		}
	}

	// Show top pairs (on all 6 exchanges)
	fmt.Println()
	fmt.Println("🌟 Pairs available on ALL 6 exchanges:")
	fmt.Println()
	for _, r := range results {
		if r.Count == 6 {
			fmt.Printf("  %s\n", r.Symbol)
		}
	}

	// Show pairs on 5 exchanges
	fmt.Println()
	fmt.Println("⭐ Pairs available on 5 exchanges:")
	fmt.Println()
	count := 0
	for _, r := range results {
		if r.Count == 5 {
			fmt.Printf("  %s (missing: %s)\n", r.Symbol, findMissing(r.Exchanges))
			count++
			if count >= 20 {
				fmt.Printf("  ... and %d more\n", countStats[5]-20)
				break
			}
		}
	}

	fmt.Println()
	fmt.Println("💡 Recommendation: Use pairs on 4+ exchanges for best arbitrage opportunities")
	fmt.Println("💡 These pairs have better liquidity and more arbitrage paths")
}

func findMissing(has []string) string {
	all := []string{"binance", "bybit", "okx", "kucoin", "gate", "bitget"}
	hasMap := make(map[string]bool)
	for _, ex := range has {
		hasMap[ex] = true
	}
	for _, ex := range all {
		if !hasMap[ex] {
			return ex
		}
	}
	return ""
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
