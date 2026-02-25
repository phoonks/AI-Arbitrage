package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"
)

// CoinGeckoService handles fetching cryptocurrency data from CoinGecko API
type CoinGeckoService struct {
	logger     *zap.Logger
	httpClient *http.Client
	baseURL    string
}

// NewCoinGeckoService creates a new CoinGecko service
func NewCoinGeckoService(logger *zap.Logger) *CoinGeckoService {
	return &CoinGeckoService{
		logger: logger,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		baseURL: "https://api.coingecko.com/api/v3",
	}
}

// FetchTop50 fetches the top 50 cryptocurrencies by market cap from CoinGecko
func (s *CoinGeckoService) FetchTop50(ctx context.Context) ([]CoinGeckoAsset, error) {
	url := fmt.Sprintf("%s/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=50&page=1&sparkline=false", s.baseURL)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch data: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("CoinGecko API returned status %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var assets []CoinGeckoAsset
	if err := json.Unmarshal(body, &assets); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	s.logger.Info("Fetched top 50 cryptocurrencies from CoinGecko",
		zap.Int("count", len(assets)))

	return assets, nil
}

// SyncTop50ToPairs fetches top 50 from CoinGecko and syncs to asset_pairs table
func (s *CoinGeckoService) SyncTop50ToPairs(ctx context.Context, repo *AssetPairRepository) (int, error) {
	// Fetch top 50 from CoinGecko
	assets, err := s.FetchTop50(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch top 50: %w", err)
	}

	// Create trading pairs with USDT as quote asset
	quoteAsset := "USDT"
	addedCount := 0

	for _, asset := range assets {
		// Convert symbol to uppercase
		baseAsset := strings.ToUpper(asset.Symbol)
		symbol := fmt.Sprintf("%s/%s", baseAsset, quoteAsset)

		// Create asset pair
		pair := &AssetPair{
			Symbol:           symbol,
			BaseAsset:        baseAsset,
			QuoteAsset:       quoteAsset,
			Enabled:          true,
			MinTradeValueUSD: 100.0, // Default minimum trade value
		}

		// Upsert (insert or update)
		if err := repo.Upsert(ctx, pair); err != nil {
			s.logger.Warn("Failed to upsert asset pair",
				zap.String("symbol", symbol),
				zap.Error(err))
			continue
		}

		addedCount++
		s.logger.Debug("Synced asset pair",
			zap.String("symbol", symbol),
			zap.String("coingecko_id", asset.ID))
	}

	s.logger.Info("Sync completed",
		zap.Int("total_assets", len(assets)),
		zap.Int("synced_pairs", addedCount))

	return addedCount, nil
}
