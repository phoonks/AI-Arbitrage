package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// Config holds the complete application configuration
type Config struct {
	ConfigFile string           `mapstructure:"config_file"`
	Server     ServerConfig     `mapstructure:"server"`
	Exchanges  ExchangesConfig  `mapstructure:"exchanges"`
	Trading    TradingConfig    `mapstructure:"trading"`
	Database   DatabaseConfig   `mapstructure:"database"`
	Monitoring MonitoringConfig `mapstructure:"monitoring"`
	Risk       RiskConfig       `mapstructure:"risk"`
}

// ServerConfig holds server configuration
type ServerConfig struct {
	Port         int    `mapstructure:"port"`
	Host         string `mapstructure:"host"`
	ReadTimeout  int    `mapstructure:"read_timeout"`
	WriteTimeout int    `mapstructure:"write_timeout"`
}

// ExchangesConfig holds exchange configurations
type ExchangesConfig struct {
	Binance BinanceConfig `mapstructure:"binance"`
	Bybit   BybitConfig   `mapstructure:"bybit"`
}

// BinanceConfig holds Binance-specific configuration
type BinanceConfig struct {
	Enabled   bool    `mapstructure:"enabled"`
	APIKey    string  `mapstructure:"api_key"`
	SecretKey string  `mapstructure:"secret_key"`
	BaseURL   string  `mapstructure:"base_url"`
	WSBaseURL string  `mapstructure:"ws_base_url"`
	Testnet   bool    `mapstructure:"testnet"`
	FeeRate   float64 `mapstructure:"fee_rate"`
}

// BybitConfig holds Bybit-specific configuration
type BybitConfig struct {
	Enabled   bool    `mapstructure:"enabled"`
	APIKey    string  `mapstructure:"api_key"`
	SecretKey string  `mapstructure:"secret_key"`
	BaseURL   string  `mapstructure:"base_url"`
	WSBaseURL string  `mapstructure:"ws_base_url"`
	Testnet   bool    `mapstructure:"testnet"`
	FeeRate   float64 `mapstructure:"fee_rate"`
}

// TradingConfig holds trading configuration
type TradingConfig struct {
	Symbols                 []string `mapstructure:"symbols"`
	MinNetProfitPct         float64  `mapstructure:"min_net_profit_pct"`
	MinTradeValueUSD        float64  `mapstructure:"min_trade_value_usd"`
	MaxPctOfBalancePerTrade float64  `mapstructure:"max_pct_of_balance_per_trade"`
	OrderType               string   `mapstructure:"order_type"`
	MaxConcurrentTrades     int      `mapstructure:"max_concurrent_trades"`
	BookDepthLevels         int      `mapstructure:"book_depth_levels"`
	MaxBookLatencyMs        int      `mapstructure:"max_book_latency_ms"`
	ExecutionTimeoutMs      int      `mapstructure:"execution_timeout_ms"`
	MonitorOnly             bool     `mapstructure:"monitor_only"` // If true, only monitor and save opportunities without trading
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	Host              string `mapstructure:"host"`
	Port              int    `mapstructure:"port"`
	User              string `mapstructure:"user"`
	Password          string `mapstructure:"password"`
	Database          string `mapstructure:"database"`
	SSLMode           string `mapstructure:"ssl_mode"`
	MaxConns          int    `mapstructure:"max_conns"`
	MinConns          int    `mapstructure:"min_conns"`
	MaxConnLife       int    `mapstructure:"max_conn_life"`
	ReconcileInterval int    `mapstructure:"reconcile_interval"`
}

// MonitoringConfig holds monitoring configuration
type MonitoringConfig struct {
	PrometheusEnabled bool   `mapstructure:"prometheus_enabled"`
	PrometheusPort    int    `mapstructure:"prometheus_port"`
	GrafanaEnabled    bool   `mapstructure:"grafana_enabled"`
	GrafanaPort       int    `mapstructure:"grafana_port"`
	AlertWebhookURL   string `mapstructure:"alert_webhook_url"`
}

// RiskConfig holds risk management configuration
type RiskConfig struct {
	MaxExposurePerAsset  float64 `mapstructure:"max_exposure_per_asset"`
	StopLossThresholdPct float64 `mapstructure:"stop_loss_threshold_pct"`
	CircuitBreakerErrors int     `mapstructure:"circuit_breaker_errors"`
	CircuitBreakerWindow int     `mapstructure:"circuit_breaker_window"`
	PartialFillPolicy    string  `mapstructure:"partial_fill_policy"`
	MaxSlippagePct       float64 `mapstructure:"max_slippage_pct"`
	BalanceBufferPct     float64 `mapstructure:"balance_buffer_pct"`
	PositionRebalancePct float64 `mapstructure:"position_rebalance_pct"`
}

// Load loads configuration from file and environment variables
func Load() (*Config, error) {
	v := viper.New()

	// Set default values
	setDefaults(v)

	// Set config file
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")
	v.AddConfigPath("./config")

	// Enable environment variable support
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Read config file
	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
		// Config file not found, use defaults and env vars
	}

	// Load environment variables
	loadEnvVars(v)

	var config Config
	if err := v.Unmarshal(&config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// Validate configuration
	if err := validateConfig(&config); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &config, nil
}

// setDefaults sets default configuration values
func setDefaults(v *viper.Viper) {
	// Server defaults
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.read_timeout", 30)
	v.SetDefault("server.write_timeout", 30)

	// Exchange defaults
	v.SetDefault("exchanges.binance.enabled", true)
	v.SetDefault("exchanges.binance.base_url", "https://api.binance.com")
	v.SetDefault("exchanges.binance.ws_base_url", "wss://stream.binance.com:9443/ws")
	v.SetDefault("exchanges.binance.testnet", false)
	v.SetDefault("exchanges.binance.fee_rate", 0.001)

	v.SetDefault("exchanges.bybit.enabled", true)
	v.SetDefault("exchanges.bybit.base_url", "https://api.bybit.com")
	v.SetDefault("exchanges.bybit.ws_base_url", "wss://stream.bybit.com/v5/public/spot")
	v.SetDefault("exchanges.bybit.testnet", false)
	v.SetDefault("exchanges.bybit.fee_rate", 0.001)

	// Trading defaults
	v.SetDefault("trading.symbols", []string{"BTC/USDT", "ETH/USDT"})
	v.SetDefault("trading.min_net_profit_pct", 0.2)
	v.SetDefault("trading.min_trade_value_usd", 100)
	v.SetDefault("trading.max_pct_of_balance_per_trade", 0.01)
	v.SetDefault("trading.order_type", "LIMIT_IOC")
	v.SetDefault("trading.max_concurrent_trades", 4)
	v.SetDefault("trading.book_depth_levels", 20)
	v.SetDefault("trading.max_book_latency_ms", 1000)
	v.SetDefault("trading.execution_timeout_ms", 5000)
	v.SetDefault("trading.monitor_only", false)

	// Database defaults
	v.SetDefault("database.host", "localhost")
	v.SetDefault("database.port", 5432)
	v.SetDefault("database.user", "arbitrage")
	v.SetDefault("database.password", "password")
	v.SetDefault("database.database", "arbitrage_db")
	v.SetDefault("database.ssl_mode", "disable")
	v.SetDefault("database.max_conns", 10)
	v.SetDefault("database.min_conns", 2)
	v.SetDefault("database.max_conn_life", 3600)
	v.SetDefault("database.reconcile_interval", 5)

	// Monitoring defaults
	v.SetDefault("monitoring.prometheus_enabled", true)
	v.SetDefault("monitoring.prometheus_port", 9090)
	v.SetDefault("monitoring.grafana_enabled", true)
	v.SetDefault("monitoring.grafana_port", 3000)

	// Risk defaults
	v.SetDefault("risk.max_exposure_per_asset", 0.1)
	v.SetDefault("risk.stop_loss_threshold_pct", 0.2)
	v.SetDefault("risk.circuit_breaker_errors", 5)
	v.SetDefault("risk.circuit_breaker_window", 300)
	v.SetDefault("risk.partial_fill_policy", "conservative")
	v.SetDefault("risk.max_slippage_pct", 0.1)
	v.SetDefault("risk.balance_buffer_pct", 0.05)
	v.SetDefault("risk.position_rebalance_pct", 0.3)
}

// loadEnvVars loads configuration from environment variables
func loadEnvVars(v *viper.Viper) {
	// Server config
	if port := os.Getenv("SERVER_PORT"); port != "" {
		v.Set("server.port", port)
	}

	// Database config
	if dbHost := os.Getenv("DB_HOST"); dbHost != "" {
		v.Set("database.host", dbHost)
	}
	if dbPort := os.Getenv("DB_PORT"); dbPort != "" {
		v.Set("database.port", dbPort)
	}
	if dbUser := os.Getenv("DB_USER"); dbUser != "" {
		v.Set("database.user", dbUser)
	}
	if dbPassword := os.Getenv("DB_PASSWORD"); dbPassword != "" {
		v.Set("database.password", dbPassword)
	}
	if dbName := os.Getenv("DB_NAME"); dbName != "" {
		v.Set("database.database", dbName)
	}

	// Exchange configs
	if binanceAPIKey := os.Getenv("BINANCE_API_KEY"); binanceAPIKey != "" {
		v.Set("exchanges.binance.api_key", binanceAPIKey)
	}
	if binanceSecretKey := os.Getenv("BINANCE_SECRET_KEY"); binanceSecretKey != "" {
		v.Set("exchanges.binance.secret_key", binanceSecretKey)
	}
	if bybitAPIKey := os.Getenv("BYBIT_API_KEY"); bybitAPIKey != "" {
		v.Set("exchanges.bybit.api_key", bybitAPIKey)
	}
	if bybitSecretKey := os.Getenv("BYBIT_SECRET_KEY"); bybitSecretKey != "" {
		v.Set("exchanges.bybit.secret_key", bybitSecretKey)
	}

	// Trading config
	if monitorOnly := os.Getenv("TRADING_MONITOR_ONLY"); monitorOnly != "" {
		v.Set("trading.monitor_only", monitorOnly == "true" || monitorOnly == "1")
	}
}

// validateConfig validates the configuration
func validateConfig(config *Config) error {
	// Validate server config
	if config.Server.Port <= 0 || config.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", config.Server.Port)
	}

	// Validate database config
	if config.Database.Host == "" {
		return fmt.Errorf("database host is required")
	}
	if config.Database.Port <= 0 || config.Database.Port > 65535 {
		return fmt.Errorf("invalid database port: %d", config.Database.Port)
	}
	if config.Database.User == "" {
		return fmt.Errorf("database user is required")
	}
	if config.Database.Database == "" {
		return fmt.Errorf("database name is required")
	}

	// Validate trading config
	if len(config.Trading.Symbols) == 0 {
		return fmt.Errorf("at least one trading symbol is required")
	}
	// Allow negative min_net_profit_pct for monitoring purposes (to capture all spreads)
	if config.Trading.MinTradeValueUSD <= 0 {
		return fmt.Errorf("min_trade_value_usd must be positive")
	}

	// Validate exchange configs
	if !config.Exchanges.Binance.Enabled && !config.Exchanges.Bybit.Enabled {
		return fmt.Errorf("at least one exchange must be enabled")
	}

	if config.Exchanges.Binance.Enabled {
		// API keys are only required for trading, not for market data
		// For now, we'll allow empty API keys for market data testing
		if config.Exchanges.Binance.APIKey == "" || config.Exchanges.Binance.SecretKey == "" {
			// Log a warning but don't fail - this allows market data testing
			// In production, you would want to validate API keys
		}
	}

	if config.Exchanges.Bybit.Enabled {
		// API keys are only required for trading, not for market data
		// For now, we'll allow empty API keys for market data testing
		if config.Exchanges.Bybit.APIKey == "" || config.Exchanges.Bybit.SecretKey == "" {
			// Log a warning but don't fail - this allows market data testing
			// In production, you would want to validate API keys
		}
	}

	return nil
}

// GetDefaultConfig returns a default configuration
func GetDefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Port:         8080,
			Host:         "0.0.0.0",
			ReadTimeout:  30,
			WriteTimeout: 30,
		},
		Exchanges: ExchangesConfig{
			Binance: BinanceConfig{
				Enabled:   true,
				BaseURL:   "https://api.binance.com",
				WSBaseURL: "wss://stream.binance.com:9443/ws",
				Testnet:   false,
				FeeRate:   0.001,
			},
			Bybit: BybitConfig{
				Enabled:   true,
				BaseURL:   "https://api.bybit.com",
				WSBaseURL: "wss://stream.bybit.com/v5/public/spot",
				Testnet:   false,
				FeeRate:   0.001,
			},
		},
		Trading: TradingConfig{
			Symbols:                 []string{"BTC/USDT", "ETH/USDT"},
			MinNetProfitPct:         0.2,
			MinTradeValueUSD:        100,
			MaxPctOfBalancePerTrade: 0.01,
			OrderType:               "LIMIT_IOC",
			MaxConcurrentTrades:     4,
			BookDepthLevels:         20,
			MaxBookLatencyMs:        1000,
			ExecutionTimeoutMs:      5000,
			MonitorOnly:             false,
		},
		Database: DatabaseConfig{
			Host:              "localhost",
			Port:              5432,
			User:              "arbitrage",
			Password:          "password",
			Database:          "arbitrage_db",
			SSLMode:           "disable",
			MaxConns:          10,
			MinConns:          2,
			MaxConnLife:       3600,
			ReconcileInterval: 5,
		},
		Monitoring: MonitoringConfig{
			PrometheusEnabled: true,
			PrometheusPort:    9090,
			GrafanaEnabled:    true,
			GrafanaPort:       3000,
		},
		Risk: RiskConfig{
			MaxExposurePerAsset:  0.1,
			StopLossThresholdPct: 0.2,
			CircuitBreakerErrors: 5,
			CircuitBreakerWindow: 300,
			PartialFillPolicy:    "conservative",
			MaxSlippagePct:       0.1,
			BalanceBufferPct:     0.05,
			PositionRebalancePct: 0.3,
		},
	}
}
