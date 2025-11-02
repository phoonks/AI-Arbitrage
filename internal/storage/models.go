package storage

import (
	"time"

	"github.com/google/uuid"
)

// Order represents an order in the database
type Order struct {
	ID             uuid.UUID `json:"id" db:"id"`
	OrderID        string    `json:"orderId" db:"order_id"`
	ClientOrderID  string    `json:"clientOrderId" db:"client_order_id"`
	Exchange       string    `json:"exchange" db:"exchange"`
	Symbol         string    `json:"symbol" db:"symbol"`
	Side           string    `json:"side" db:"side"`
	Type           string    `json:"type" db:"type"`
	Quantity       float64   `json:"quantity" db:"quantity"`
	Price          float64   `json:"price" db:"price"`
	Status         string    `json:"status" db:"status"`
	FilledQuantity float64   `json:"filledQuantity" db:"filled_quantity"`
	AveragePrice   float64   `json:"averagePrice" db:"average_price"`
	Fees           float64   `json:"fees" db:"fees"`
	CreatedAt      time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt      time.Time `json:"updatedAt" db:"updated_at"`
}

// Trade represents a completed arbitrage trade
type Trade struct {
	ID            uuid.UUID `json:"id" db:"id"`
	TradeID       string    `json:"tradeId" db:"trade_id"`
	BuyOrderID    uuid.UUID `json:"buyOrderId" db:"buy_order_id"`
	SellOrderID   uuid.UUID `json:"sellOrderId" db:"sell_order_id"`
	Symbol        string    `json:"symbol" db:"symbol"`
	Direction     string    `json:"direction" db:"direction"`
	Quantity      float64   `json:"quantity" db:"quantity"`
	AvgBuyPrice   float64   `json:"avgBuyPrice" db:"avg_buy_price"`
	AvgSellPrice  float64   `json:"avgSellPrice" db:"avg_sell_price"`
	BuyFees       float64   `json:"buyFees" db:"buy_fees"`
	SellFees      float64   `json:"sellFees" db:"sell_fees"`
	NetPnL        float64   `json:"netPnL" db:"net_pnl"`
	NetPnLPct     float64   `json:"netPnLPct" db:"net_pnl_pct"`
	ExecutionTime int       `json:"executionTime" db:"execution_time_ms"`
	Status        string    `json:"status" db:"status"`
	CreatedAt     time.Time `json:"createdAt" db:"created_at"`
}

// BalanceSnapshot represents a balance snapshot at a point in time
type BalanceSnapshot struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Exchange  string    `json:"exchange" db:"exchange"`
	Asset     string    `json:"asset" db:"asset"`
	Available float64   `json:"available" db:"available"`
	Locked    float64   `json:"locked" db:"locked"`
	Total     float64   `json:"total" db:"total"`
	Timestamp time.Time `json:"timestamp" db:"timestamp"`
}

// ArbitrageOpportunity represents a detected arbitrage opportunity
type ArbitrageOpportunity struct {
	ID                    uuid.UUID `json:"id" db:"id"`
	OpportunityID         string    `json:"opportunityId" db:"opportunity_id"`
	Symbol                string    `json:"symbol" db:"symbol"`
	Direction             string    `json:"direction" db:"direction"`
	BuyExchange           string    `json:"buyExchange" db:"buy_exchange"`
	BuyPrice              float64   `json:"buyPrice" db:"buy_price"`
	SellExchange          string    `json:"sellExchange" db:"sell_exchange"`
	SellPrice             float64   `json:"sellPrice" db:"sell_price"`
	ExecutableVolume      float64   `json:"executableVolume" db:"executable_volume"`
	EstimatedNetProfit    float64   `json:"estimatedNetProfit" db:"estimated_net_profit"`
	EstimatedNetProfitPct float64   `json:"estimatedNetProfitPct" db:"estimated_net_profit_pct"`
	Confidence            float64   `json:"confidence" db:"confidence"`
	Executed              bool      `json:"executed" db:"executed"`
	CreatedAt             time.Time `json:"createdAt" db:"created_at"`
}

// RiskViolation represents a risk management violation
type RiskViolation struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	Type        string     `json:"type" db:"violation_type"`
	Description string     `json:"description" db:"description"`
	Severity    string     `json:"severity" db:"severity"`
	Resolved    bool       `json:"resolved" db:"resolved"`
	CreatedAt   time.Time  `json:"createdAt" db:"created_at"`
	ResolvedAt  *time.Time `json:"resolvedAt" db:"resolved_at"`
}

// SystemMetric represents a system metric at a point in time
type SystemMetric struct {
	ID          uuid.UUID `json:"id" db:"id"`
	MetricName  string    `json:"metricName" db:"metric_name"`
	MetricValue float64   `json:"metricValue" db:"metric_value"`
	Labels      string    `json:"labels" db:"labels"` // JSON string
	Timestamp   time.Time `json:"timestamp" db:"timestamp"`
}

// PnLSummary represents aggregated PnL data
type PnLSummary struct {
	TotalTrades      int     `json:"totalTrades"`
	SuccessfulTrades int     `json:"successfulTrades"`
	FailedTrades     int     `json:"failedTrades"`
	TotalPnL         float64 `json:"totalPnL"`
	AvgPnL           float64 `json:"avgPnL"`
	AvgPnLPct        float64 `json:"avgPnLPct"`
	BestTrade        float64 `json:"bestTrade"`
	WorstTrade       float64 `json:"worstTrade"`
	TotalFees        float64 `json:"totalFees"`
	WinRate          float64 `json:"winRate"`
}

// DailyPnL represents PnL aggregated by day
type DailyPnL struct {
	Date       time.Time `json:"date"`
	TradeCount int       `json:"tradeCount"`
	TotalPnL   float64   `json:"totalPnL"`
	AvgPnLPct  float64   `json:"avgPnLPct"`
	TotalFees  float64   `json:"totalFees"`
	BestTrade  float64   `json:"bestTrade"`
	WorstTrade float64   `json:"worstTrade"`
}
