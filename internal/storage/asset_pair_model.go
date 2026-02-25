package storage

import (
	"time"

	"github.com/google/uuid"
)

// AssetPair represents a trading pair configuration stored in the database
type AssetPair struct {
	ID               uuid.UUID `db:"id"`
	Symbol           string    `db:"symbol"`      // e.g., BTC/USDT
	BaseAsset        string    `db:"base_asset"`  // e.g., BTC
	QuoteAsset       string    `db:"quote_asset"` // e.g., USDT
	Enabled          bool      `db:"enabled"`
	MinTradeValueUSD float64   `db:"min_trade_value_usd"`
	CreatedAt        time.Time `db:"created_at"`
	UpdatedAt        time.Time `db:"updated_at"`
}

// ExchangeConfig represents exchange configuration stored in the database
type ExchangeConfig struct {
	ID                 uuid.UUID `db:"id"`
	ExchangeName       string    `db:"exchange_name"` // binance, bybit, etc.
	Enabled            bool      `db:"enabled"`
	APIKeyEncrypted    *string   `db:"api_key_encrypted"`    // Encrypted API key
	SecretKeyEncrypted *string   `db:"secret_key_encrypted"` // Encrypted secret key
	BaseURL            *string   `db:"base_url"`             // REST API base URL
	WsURL              *string   `db:"ws_url"`               // WebSocket URL
	FeeRate            float64   `db:"fee_rate"`             // Trading fee rate
	Testnet            bool      `db:"testnet"`
	RateLimitPerSecond int       `db:"rate_limit_per_second"`
	ConfigJSON         *string   `db:"config_json"` // Additional config as JSON
	CreatedAt          time.Time `db:"created_at"`
	UpdatedAt          time.Time `db:"updated_at"`
}

// CoinGeckoAsset represents a cryptocurrency from CoinGecko API (simplified)
type CoinGeckoAsset struct {
	ID     string `json:"id"`     // e.g., "bitcoin"
	Symbol string `json:"symbol"` // e.g., "btc"
	Name   string `json:"name"`   // e.g., "Bitcoin"
}
