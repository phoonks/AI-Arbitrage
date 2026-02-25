package common

import (
	"time"
)

// Exchange represents supported exchanges
type Exchange string

const (
	ExchangeBinance Exchange = "binance"
	ExchangeBybit   Exchange = "bybit"
	ExchangeOKX     Exchange = "okx"
	ExchangeKuCoin  Exchange = "kucoin"
	ExchangeGate    Exchange = "gate"
	ExchangeBitget  Exchange = "bitget"
)

// OrderSide represents buy or sell
type OrderSide string

const (
	OrderSideBuy  OrderSide = "BUY"
	OrderSideSell OrderSide = "SELL"
)

// OrderType represents order types
type OrderType string

const (
	OrderTypeLimit     OrderType = "LIMIT"
	OrderTypeLimitIOC  OrderType = "LIMIT_IOC"
	OrderTypeMarket    OrderType = "MARKET"
	OrderTypeStopLimit OrderType = "STOP_LIMIT"
)

// OrderStatus represents order status
type OrderStatus string

const (
	OrderStatusNew             OrderStatus = "NEW"
	OrderStatusPartiallyFilled OrderStatus = "PARTIALLY_FILLED"
	OrderStatusFilled          OrderStatus = "FILLED"
	OrderStatusCanceled        OrderStatus = "CANCELED"
	OrderStatusRejected        OrderStatus = "REJECTED"
	OrderStatusExpired         OrderStatus = "EXPIRED"
)

// ArbitrageDirection represents arbitrage direction
type ArbitrageDirection string

const (
	ArbDirectionBinanceBuyBybitSell ArbitrageDirection = "BINANCE_BUY_BYBIT_SELL"
	ArbDirectionBybitBuyBinanceSell ArbitrageDirection = "BYBIT_BUY_BINANCE_SELL"
)

// PriceLevel represents a price level in the orderbook
type PriceLevel struct {
	Price    float64 `json:"price"`
	Quantity float64 `json:"quantity"`
}

// OrderbookSnapshot represents a complete orderbook snapshot
type OrderbookSnapshot struct {
	Exchange     Exchange     `json:"exchange"`
	Symbol       string       `json:"symbol"`
	Bids         []PriceLevel `json:"bids"`
	Asks         []PriceLevel `json:"asks"`
	LastUpdateID int64        `json:"lastUpdateId"`
	Timestamp    time.Time    `json:"timestamp"`
	SourceTime   time.Time    `json:"sourceTime"`
}

// OrderbookEvent represents an orderbook update event
type OrderbookEvent struct {
	Exchange     Exchange     `json:"exchange"`
	Symbol       string       `json:"symbol"`
	Bids         []PriceLevel `json:"bids"`
	Asks         []PriceLevel `json:"asks"`
	LastUpdateID int64        `json:"lastUpdateId"`
	Timestamp    time.Time    `json:"timestamp"`
	SourceTime   time.Time    `json:"sourceTime"`
	IsSnapshot   bool         `json:"isSnapshot"`
}

// Order represents an order request
type Order struct {
	ClientID      string    `json:"clientId"` // Added for execution engine
	ClientOrderID string    `json:"clientOrderId"`
	Symbol        string    `json:"symbol"`
	Side          OrderSide `json:"side"`
	Type          OrderType `json:"type"`
	Quantity      float64   `json:"quantity"`
	Price         float64   `json:"price,omitempty"`
	TimeInForce   string    `json:"timeInForce,omitempty"`
	Exchange      Exchange  `json:"exchange"`
	FeeRate       float64   `json:"feeRate,omitempty"`
}

// OrderResponse represents the response from placing an order
type OrderResponse struct {
	OrderID          string      `json:"orderId"`
	ClientOrderID    string      `json:"clientOrderId"`
	Symbol           string      `json:"symbol"`
	Side             OrderSide   `json:"side"`
	Type             OrderType   `json:"type"`
	Quantity         float64     `json:"quantity"`
	Price            float64     `json:"price"`
	ExecutedQuantity float64     `json:"executedQuantity"`
	ExecutedPrice    float64     `json:"executedPrice"`
	Fee              float64     `json:"fee"`
	Status           OrderStatus `json:"status"`
	Timestamp        time.Time   `json:"timestamp"`
}

// Balance represents account balance
type Balance struct {
	Asset     string  `json:"asset"`
	Available float64 `json:"available"`
	Locked    float64 `json:"locked"`
	Total     float64 `json:"total"`
}

// UserEvent represents user stream events (order updates, fills)
type UserEvent struct {
	Type      string      `json:"type"`
	OrderID   string      `json:"orderId"`
	Symbol    string      `json:"symbol"`
	Side      OrderSide   `json:"side"`
	Quantity  float64     `json:"quantity"`
	Price     float64     `json:"price"`
	Status    OrderStatus `json:"status"`
	Timestamp time.Time   `json:"timestamp"`
}

// ArbitrageOpportunity represents a detected arbitrage opportunity
type ArbitrageOpportunity struct {
	ID                    string             `json:"id"`
	Symbol                string             `json:"symbol"`
	Direction             ArbitrageDirection `json:"direction"`
	Buy                   ArbitrageLeg       `json:"buy"`
	Sell                  ArbitrageLeg       `json:"sell"`
	EstimatedNetProfit    float64            `json:"estimatedNetProfit"`
	EstimatedNetProfitPct float64            `json:"estimatedNetProfitPct"`
	ExecutableVolume      float64            `json:"executableVolume"`
	Confidence            float64            `json:"confidence"`
	CreatedAt             time.Time          `json:"createdAt"`
	DetectedAt            int64              `json:"detectedAt"` // Nanosecond timestamp for latency tracking
}

// ArbitrageLeg represents one leg of an arbitrage trade
type ArbitrageLeg struct {
	Exchange          Exchange `json:"exchange"`
	Price             float64  `json:"price"`
	ExecutableQty     float64  `json:"executableQty"`
	FeeRate           float64  `json:"feeRate"`
	EstimatedSlippage float64  `json:"estimatedSlippage"`
}

// ExecutionRequest represents an execution request for an arbitrage opportunity
type ExecutionRequest struct {
	ExecutionID   string             `json:"executionId"`
	OpportunityID string             `json:"opportunityId"`
	Symbol        string             `json:"symbol"`
	Direction     ArbitrageDirection `json:"direction"`
	BuyOrder      Order              `json:"buyOrder"`
	SellOrder     Order              `json:"sellOrder"`
	CreatedAt     time.Time          `json:"createdAt"`
	TimeoutMs     int64              `json:"timeoutMs"`
}

// ExecutionResult represents the result of an execution
type ExecutionResult struct {
	ExecutionID    string         `json:"executionId"`
	OpportunityID  string         `json:"opportunityId"`
	Status         string         `json:"status"` // SUCCESS, PARTIAL, FAILED
	BuyResult      OrderResponse  `json:"buyResult"`
	SellResult     OrderResponse  `json:"sellResult"`
	NetProfit      float64        `json:"netProfit"`
	NetProfitPct   float64        `json:"netProfitPct"`
	ExecutionTime  time.Duration  `json:"executionTime"`
	CreatedAt      time.Time      `json:"createdAt"`
	LatencyMetrics LatencyMetrics `json:"latencyMetrics"`
}

// LatencyMetrics tracks detailed latency information
type LatencyMetrics struct {
	SignalAge          int64 `json:"signalAge"`          // Time from detection to execution (ns)
	BuyOrderLatency    int64 `json:"buyOrderLatency"`    // Buy order placement latency (ns)
	SellOrderLatency   int64 `json:"sellOrderLatency"`   // Sell order placement latency (ns)
	TotalExecutionTime int64 `json:"totalExecutionTime"` // Total time from start to finish (ns)
	RTT                int64 `json:"rtt"`                // Round-trip time (ns)
}

// RiskCheck represents risk validation result
type RiskCheck struct {
	Passed              bool      `json:"passed"`
	Reason              string    `json:"reason,omitempty"`
	BalanceCheck        bool      `json:"balanceCheck"`
	ExposureCheck       bool      `json:"exposureCheck"`
	CircuitBreakerCheck bool      `json:"circuitBreakerCheck"`
	SlippageCheck       bool      `json:"slippageCheck"`
	VolumeCheck         bool      `json:"volumeCheck"`
	SignalAgeCheck      bool      `json:"signalAgeCheck"`
	Timestamp           time.Time `json:"timestamp"`
}

// TradeRecord represents a completed trade for PnL tracking
type TradeRecord struct {
	ExecutionID  string    `json:"executionId"`
	Symbol       string    `json:"symbol"`
	Direction    string    `json:"direction"`
	NetProfit    float64   `json:"netProfit"`
	NetProfitPct float64   `json:"netProfitPct"`
	ExecutedAt   time.Time `json:"executedAt"`
}
