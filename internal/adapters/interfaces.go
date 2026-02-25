package adapters

import (
	"context"

	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
)

// ExchangeAdapter defines the interface for exchange adapters
type ExchangeAdapter interface {
	// GetName returns the exchange name
	GetName() common.Exchange

	// SubscribeOrderbook subscribes to orderbook updates for a symbol
	SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error

	// GetSnapshot gets a fresh orderbook snapshot
	GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error)

	// PlaceOrder places an order on the exchange
	PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error)

	// CancelOrder cancels an order by ID
	CancelOrder(ctx context.Context, orderID string) error

	// GetBalance gets account balances
	GetBalance(ctx context.Context) (map[string]common.Balance, error)

	// SubscribeUserStream subscribes to user stream events (order updates, fills)
	SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error

	// GetOrderStatus gets the status of a specific order
	GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error)

	// GetOpenOrders gets all open orders for a symbol
	GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error)

	// IsConnected checks if the adapter is connected to the exchange
	IsConnected() bool

	// Close closes the adapter and cleans up resources
	Close() error
}

// AdapterFactory creates exchange adapters
type AdapterFactory interface {
	CreateBinanceAdapter(config BinanceConfig) (ExchangeAdapter, error)
	CreateBybitAdapter(config BybitConfig) (ExchangeAdapter, error)
	CreateOKXAdapter(config OKXConfig) (ExchangeAdapter, error)
	CreateKuCoinAdapter(config KuCoinConfig) (ExchangeAdapter, error)
	CreateGateAdapter(config GateConfig) (ExchangeAdapter, error)
	CreateBitgetAdapter(config BitgetConfig) (ExchangeAdapter, error)
}

// BinanceConfig holds Binance-specific configuration
type BinanceConfig struct {
	APIKey    string `json:"apiKey"`
	SecretKey string `json:"secretKey"`
	BaseURL   string `json:"baseUrl"`
	WSBaseURL string `json:"wsBaseUrl"`
	Testnet   bool   `json:"testnet"`
}

// BybitConfig holds Bybit-specific configuration
type BybitConfig struct {
	APIKey    string `json:"apiKey"`
	SecretKey string `json:"secretKey"`
	BaseURL   string `json:"baseUrl"`
	WSBaseURL string `json:"wsBaseUrl"`
	Testnet   bool   `json:"testnet"`
}

// MarketDataManager defines the interface for market data management
type MarketDataManager interface {
	// Subscribe subscribes to market data for a symbol on an exchange
	Subscribe(ctx context.Context, exchange common.Exchange, symbol string) error

	// GetOrderbook gets the current orderbook for a symbol on an exchange
	GetOrderbook(exchange common.Exchange, symbol string) (*common.OrderbookSnapshot, error)

	// GetTopOfBook gets the top of book prices for a symbol on an exchange
	GetTopOfBook(exchange common.Exchange, symbol string) (bestBid, bestAsk float64, err error)

	// IsConnected checks if market data is flowing for an exchange
	IsConnected(exchange common.Exchange) bool

	// Close closes the market data manager
	Close() error
}

// OpportunityDetector defines the interface for detecting arbitrage opportunities
type OpportunityDetector interface {
	// Start starts the detector
	Start(ctx context.Context) error

	// Stop stops the detector
	Stop() error

	// SubscribeToOpportunities subscribes to arbitrage opportunities
	SubscribeToOpportunities(ch chan<- common.ArbitrageOpportunity) error

	// GetMetrics returns detector metrics
	GetMetrics() map[string]interface{}
}

// ExecutionEngine defines the interface for executing arbitrage trades
type ExecutionEngine interface {
	// Execute executes an arbitrage opportunity
	Execute(ctx context.Context, opportunity common.ArbitrageOpportunity) (common.ExecutionResult, error)

	// GetExecutionStatus gets the status of an execution
	GetExecutionStatus(executionID string) (common.ExecutionResult, error)

	// GetActiveExecutions gets all active executions
	GetActiveExecutions() []string

	// CancelExecution cancels an active execution
	CancelExecution(executionID string) error

	// Start starts the execution engine
	Start(ctx context.Context) error

	// Stop stops the execution engine
	Stop() error
}

// RiskController defines the interface for risk management
type RiskController interface {
	// ValidateOpportunity validates an arbitrage opportunity against risk rules
	ValidateOpportunity(ctx context.Context, opportunity common.ArbitrageOpportunity) (common.RiskCheck, error)

	// ValidateExecution validates an execution request against risk rules
	ValidateExecution(ctx context.Context, request common.ExecutionRequest) (common.RiskCheck, error)

	// GetPositionLimits gets current position limits
	GetPositionLimits() map[string]float64

	// UpdatePositionLimits updates position limits
	UpdatePositionLimits(limits map[string]float64) error

	// GetExposure gets current exposure for an asset
	GetExposure(asset string) float64

	// IsTradingEnabled checks if trading is enabled
	IsTradingEnabled() bool

	// SetTradingEnabled enables or disables trading
	SetTradingEnabled(enabled bool) error
}
