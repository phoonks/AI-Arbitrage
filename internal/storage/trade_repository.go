package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// TradeRepository handles trade data persistence
type TradeRepository struct {
	db     *Database
	logger *zap.Logger
}

// NewTradeRepository creates a new trade repository
func NewTradeRepository(db *Database, logger *zap.Logger) *TradeRepository {
	return &TradeRepository{
		db:     db,
		logger: logger,
	}
}

// Create inserts a new trade into the database
func (r *TradeRepository) Create(ctx context.Context, trade *Trade) error {
	query := `
		INSERT INTO trades (
			id, trade_id, buy_order_id, sell_order_id, symbol, direction,
			quantity, avg_buy_price, avg_sell_price, buy_fees, sell_fees,
			net_pnl, net_pnl_pct, execution_time_ms, status, created_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16
		)`

	trade.ID = uuid.New()
	trade.CreatedAt = time.Now()

	_, err := r.db.Pool().Exec(ctx, query,
		trade.ID,
		trade.TradeID,
		trade.BuyOrderID,
		trade.SellOrderID,
		trade.Symbol,
		trade.Direction,
		trade.Quantity,
		trade.AvgBuyPrice,
		trade.AvgSellPrice,
		trade.BuyFees,
		trade.SellFees,
		trade.NetPnL,
		trade.NetPnLPct,
		trade.ExecutionTime,
		trade.Status,
		trade.CreatedAt,
	)

	if err != nil {
		r.logger.Error("Failed to create trade",
			zap.String("tradeID", trade.TradeID),
			zap.Error(err))
		return fmt.Errorf("failed to create trade: %w", err)
	}

	r.logger.Info("Trade created",
		zap.String("id", trade.ID.String()),
		zap.String("tradeID", trade.TradeID),
		zap.String("symbol", trade.Symbol),
		zap.Float64("netPnL", trade.NetPnL))

	return nil
}

// GetByID retrieves a trade by its ID
func (r *TradeRepository) GetByID(ctx context.Context, id uuid.UUID) (*Trade, error) {
	query := `
		SELECT id, trade_id, buy_order_id, sell_order_id, symbol, direction,
			   quantity, avg_buy_price, avg_sell_price, buy_fees, sell_fees,
			   net_pnl, net_pnl_pct, execution_time_ms, status, created_at
		FROM trades
		WHERE id = $1`

	var trade Trade
	err := r.db.Pool().QueryRow(ctx, query, id).Scan(
		&trade.ID,
		&trade.TradeID,
		&trade.BuyOrderID,
		&trade.SellOrderID,
		&trade.Symbol,
		&trade.Direction,
		&trade.Quantity,
		&trade.AvgBuyPrice,
		&trade.AvgSellPrice,
		&trade.BuyFees,
		&trade.SellFees,
		&trade.NetPnL,
		&trade.NetPnLPct,
		&trade.ExecutionTime,
		&trade.Status,
		&trade.CreatedAt,
	)

	if err == pgx.ErrNoRows {
		return nil, fmt.Errorf("trade not found: %s", id)
	}

	if err != nil {
		r.logger.Error("Failed to get trade",
			zap.String("id", id.String()),
			zap.Error(err))
		return nil, fmt.Errorf("failed to get trade: %w", err)
	}

	return &trade, nil
}

// GetRecentTrades retrieves recent trades with limit
func (r *TradeRepository) GetRecentTrades(ctx context.Context, limit int) ([]Trade, error) {
	query := `
		SELECT id, trade_id, buy_order_id, sell_order_id, symbol, direction,
			   quantity, avg_buy_price, avg_sell_price, buy_fees, sell_fees,
			   net_pnl, net_pnl_pct, execution_time_ms, status, created_at
		FROM trades
		ORDER BY created_at DESC
		LIMIT $1`

	rows, err := r.db.Pool().Query(ctx, query, limit)
	if err != nil {
		r.logger.Error("Failed to get recent trades", zap.Error(err))
		return nil, fmt.Errorf("failed to get recent trades: %w", err)
	}
	defer rows.Close()

	var trades []Trade
	for rows.Next() {
		var trade Trade
		err := rows.Scan(
			&trade.ID,
			&trade.TradeID,
			&trade.BuyOrderID,
			&trade.SellOrderID,
			&trade.Symbol,
			&trade.Direction,
			&trade.Quantity,
			&trade.AvgBuyPrice,
			&trade.AvgSellPrice,
			&trade.BuyFees,
			&trade.SellFees,
			&trade.NetPnL,
			&trade.NetPnLPct,
			&trade.ExecutionTime,
			&trade.Status,
			&trade.CreatedAt,
		)
		if err != nil {
			r.logger.Error("Failed to scan trade row", zap.Error(err))
			return nil, fmt.Errorf("failed to scan trade: %w", err)
		}
		trades = append(trades, trade)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating trades: %w", err)
	}

	return trades, nil
}

// GetTradesByDateRange retrieves trades within a date range
func (r *TradeRepository) GetTradesByDateRange(ctx context.Context, startDate, endDate time.Time) ([]Trade, error) {
	query := `
		SELECT id, trade_id, buy_order_id, sell_order_id, symbol, direction,
			   quantity, avg_buy_price, avg_sell_price, buy_fees, sell_fees,
			   net_pnl, net_pnl_pct, execution_time_ms, status, created_at
		FROM trades
		WHERE created_at >= $1 AND created_at <= $2
		ORDER BY created_at DESC`

	rows, err := r.db.Pool().Query(ctx, query, startDate, endDate)
	if err != nil {
		r.logger.Error("Failed to get trades by date range", zap.Error(err))
		return nil, fmt.Errorf("failed to get trades: %w", err)
	}
	defer rows.Close()

	var trades []Trade
	for rows.Next() {
		var trade Trade
		err := rows.Scan(
			&trade.ID,
			&trade.TradeID,
			&trade.BuyOrderID,
			&trade.SellOrderID,
			&trade.Symbol,
			&trade.Direction,
			&trade.Quantity,
			&trade.AvgBuyPrice,
			&trade.AvgSellPrice,
			&trade.BuyFees,
			&trade.SellFees,
			&trade.NetPnL,
			&trade.NetPnLPct,
			&trade.ExecutionTime,
			&trade.Status,
			&trade.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trade: %w", err)
		}
		trades = append(trades, trade)
	}

	return trades, nil
}

// GetPnLSummary calculates PnL summary for a time period
func (r *TradeRepository) GetPnLSummary(ctx context.Context, startDate, endDate time.Time) (*PnLSummary, error) {
	query := `
		SELECT 
			COUNT(*) as total_trades,
			COUNT(CASE WHEN net_pnl > 0 THEN 1 END) as successful_trades,
			COUNT(CASE WHEN net_pnl <= 0 THEN 1 END) as failed_trades,
			COALESCE(SUM(net_pnl), 0) as total_pnl,
			COALESCE(AVG(net_pnl), 0) as avg_pnl,
			COALESCE(AVG(net_pnl_pct), 0) as avg_pnl_pct,
			COALESCE(MAX(net_pnl), 0) as best_trade,
			COALESCE(MIN(net_pnl), 0) as worst_trade,
			COALESCE(SUM(buy_fees + sell_fees), 0) as total_fees
		FROM trades
		WHERE created_at >= $1 AND created_at <= $2`

	var summary PnLSummary
	err := r.db.Pool().QueryRow(ctx, query, startDate, endDate).Scan(
		&summary.TotalTrades,
		&summary.SuccessfulTrades,
		&summary.FailedTrades,
		&summary.TotalPnL,
		&summary.AvgPnL,
		&summary.AvgPnLPct,
		&summary.BestTrade,
		&summary.WorstTrade,
		&summary.TotalFees,
	)

	if err != nil {
		r.logger.Error("Failed to get PnL summary", zap.Error(err))
		return nil, fmt.Errorf("failed to get PnL summary: %w", err)
	}

	// Calculate win rate
	if summary.TotalTrades > 0 {
		summary.WinRate = float64(summary.SuccessfulTrades) / float64(summary.TotalTrades) * 100
	}

	return &summary, nil
}

// GetDailyPnL retrieves daily PnL aggregations
func (r *TradeRepository) GetDailyPnL(ctx context.Context, startDate, endDate time.Time) ([]DailyPnL, error) {
	query := `
		SELECT 
			DATE(created_at) as date,
			COUNT(*) as trade_count,
			COALESCE(SUM(net_pnl), 0) as total_pnl,
			COALESCE(AVG(net_pnl_pct), 0) as avg_pnl_pct,
			COALESCE(SUM(buy_fees + sell_fees), 0) as total_fees,
			COALESCE(MAX(net_pnl), 0) as best_trade,
			COALESCE(MIN(net_pnl), 0) as worst_trade
		FROM trades
		WHERE created_at >= $1 AND created_at <= $2
		GROUP BY DATE(created_at)
		ORDER BY date DESC`

	rows, err := r.db.Pool().Query(ctx, query, startDate, endDate)
	if err != nil {
		r.logger.Error("Failed to get daily PnL", zap.Error(err))
		return nil, fmt.Errorf("failed to get daily PnL: %w", err)
	}
	defer rows.Close()

	var dailyPnLs []DailyPnL
	for rows.Next() {
		var dailyPnL DailyPnL
		err := rows.Scan(
			&dailyPnL.Date,
			&dailyPnL.TradeCount,
			&dailyPnL.TotalPnL,
			&dailyPnL.AvgPnLPct,
			&dailyPnL.TotalFees,
			&dailyPnL.BestTrade,
			&dailyPnL.WorstTrade,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan daily PnL: %w", err)
		}
		dailyPnLs = append(dailyPnLs, dailyPnL)
	}

	return dailyPnLs, nil
}

// GetTradesBySymbol retrieves trades for a specific symbol
func (r *TradeRepository) GetTradesBySymbol(ctx context.Context, symbol string, limit int) ([]Trade, error) {
	query := `
		SELECT id, trade_id, buy_order_id, sell_order_id, symbol, direction,
			   quantity, avg_buy_price, avg_sell_price, buy_fees, sell_fees,
			   net_pnl, net_pnl_pct, execution_time_ms, status, created_at
		FROM trades
		WHERE symbol = $1
		ORDER BY created_at DESC
		LIMIT $2`

	rows, err := r.db.Pool().Query(ctx, query, symbol, limit)
	if err != nil {
		r.logger.Error("Failed to get trades by symbol",
			zap.String("symbol", symbol),
			zap.Error(err))
		return nil, fmt.Errorf("failed to get trades: %w", err)
	}
	defer rows.Close()

	var trades []Trade
	for rows.Next() {
		var trade Trade
		err := rows.Scan(
			&trade.ID,
			&trade.TradeID,
			&trade.BuyOrderID,
			&trade.SellOrderID,
			&trade.Symbol,
			&trade.Direction,
			&trade.Quantity,
			&trade.AvgBuyPrice,
			&trade.AvgSellPrice,
			&trade.BuyFees,
			&trade.SellFees,
			&trade.NetPnL,
			&trade.NetPnLPct,
			&trade.ExecutionTime,
			&trade.Status,
			&trade.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan trade: %w", err)
		}
		trades = append(trades, trade)
	}

	return trades, nil
}

