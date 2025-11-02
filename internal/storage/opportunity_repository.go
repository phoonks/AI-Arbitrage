package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// OpportunityRepository handles database operations for arbitrage opportunities
type OpportunityRepository struct {
	pool   *pgxpool.Pool
	logger *zap.Logger
}

// NewOpportunityRepository creates a new opportunity repository
func NewOpportunityRepository(pool *pgxpool.Pool, logger *zap.Logger) *OpportunityRepository {
	return &OpportunityRepository{
		pool:   pool,
		logger: logger,
	}
}

// Create inserts a new arbitrage opportunity
func (r *OpportunityRepository) Create(ctx context.Context, opp *ArbitrageOpportunity) error {
	query := `
		INSERT INTO arbitrage_opportunities (
			opportunity_id, symbol, direction,
			buy_exchange, buy_price,
			sell_exchange, sell_price,
			executable_volume, estimated_net_profit, estimated_net_profit_pct,
			confidence, executed, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, created_at
	`

	err := r.pool.QueryRow(
		ctx,
		query,
		opp.OpportunityID,
		opp.Symbol,
		opp.Direction,
		opp.BuyExchange,
		opp.BuyPrice,
		opp.SellExchange,
		opp.SellPrice,
		opp.ExecutableVolume,
		opp.EstimatedNetProfit,
		opp.EstimatedNetProfitPct,
		opp.Confidence,
		opp.Executed,
		opp.CreatedAt,
	).Scan(&opp.ID, &opp.CreatedAt)

	if err != nil {
		r.logger.Error("Failed to create opportunity",
			zap.String("opportunityID", opp.OpportunityID),
			zap.Error(err))
		return fmt.Errorf("failed to create opportunity: %w", err)
	}

	return nil
}

// GetByID retrieves an opportunity by its UUID
func (r *OpportunityRepository) GetByID(ctx context.Context, id string) (*ArbitrageOpportunity, error) {
	query := `
		SELECT id, opportunity_id, symbol, direction,
			buy_exchange, buy_price, sell_exchange, sell_price,
			executable_volume, estimated_net_profit, estimated_net_profit_pct,
			confidence, executed, created_at
		FROM arbitrage_opportunities
		WHERE id = $1
	`

	var opp ArbitrageOpportunity
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&opp.ID,
		&opp.OpportunityID,
		&opp.Symbol,
		&opp.Direction,
		&opp.BuyExchange,
		&opp.BuyPrice,
		&opp.SellExchange,
		&opp.SellPrice,
		&opp.ExecutableVolume,
		&opp.EstimatedNetProfit,
		&opp.EstimatedNetProfitPct,
		&opp.Confidence,
		&opp.Executed,
		&opp.CreatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get opportunity: %w", err)
	}

	return &opp, nil
}

// GetByOpportunityID retrieves an opportunity by its opportunity_id string
func (r *OpportunityRepository) GetByOpportunityID(ctx context.Context, opportunityID string) (*ArbitrageOpportunity, error) {
	query := `
		SELECT id, opportunity_id, symbol, direction,
			buy_exchange, buy_price, sell_exchange, sell_price,
			executable_volume, estimated_net_profit, estimated_net_profit_pct,
			confidence, executed, created_at
		FROM arbitrage_opportunities
		WHERE opportunity_id = $1
	`

	var opp ArbitrageOpportunity
	err := r.pool.QueryRow(ctx, query, opportunityID).Scan(
		&opp.ID,
		&opp.OpportunityID,
		&opp.Symbol,
		&opp.Direction,
		&opp.BuyExchange,
		&opp.BuyPrice,
		&opp.SellExchange,
		&opp.SellPrice,
		&opp.ExecutableVolume,
		&opp.EstimatedNetProfit,
		&opp.EstimatedNetProfitPct,
		&opp.Confidence,
		&opp.Executed,
		&opp.CreatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get opportunity: %w", err)
	}

	return &opp, nil
}

// GetRecent retrieves the most recent opportunities
func (r *OpportunityRepository) GetRecent(ctx context.Context, limit int) ([]ArbitrageOpportunity, error) {
	query := `
		SELECT id, opportunity_id, symbol, direction,
			buy_exchange, buy_price, sell_exchange, sell_price,
			executable_volume, estimated_net_profit, estimated_net_profit_pct,
			confidence, executed, created_at
		FROM arbitrage_opportunities
		ORDER BY created_at DESC
		LIMIT $1
	`

	rows, err := r.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get recent opportunities: %w", err)
	}
	defer rows.Close()

	var opportunities []ArbitrageOpportunity
	for rows.Next() {
		var opp ArbitrageOpportunity
		err := rows.Scan(
			&opp.ID,
			&opp.OpportunityID,
			&opp.Symbol,
			&opp.Direction,
			&opp.BuyExchange,
			&opp.BuyPrice,
			&opp.SellExchange,
			&opp.SellPrice,
			&opp.ExecutableVolume,
			&opp.EstimatedNetProfit,
			&opp.EstimatedNetProfitPct,
			&opp.Confidence,
			&opp.Executed,
			&opp.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan opportunity: %w", err)
		}
		opportunities = append(opportunities, opp)
	}

	return opportunities, nil
}

// GetByDateRange retrieves opportunities within a date range
func (r *OpportunityRepository) GetByDateRange(ctx context.Context, startTime, endTime time.Time) ([]ArbitrageOpportunity, error) {
	query := `
		SELECT id, opportunity_id, symbol, direction,
			buy_exchange, buy_price, sell_exchange, sell_price,
			executable_volume, estimated_net_profit, estimated_net_profit_pct,
			confidence, executed, created_at
		FROM arbitrage_opportunities
		WHERE created_at BETWEEN $1 AND $2
		ORDER BY created_at DESC
	`

	rows, err := r.pool.Query(ctx, query, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get opportunities by date range: %w", err)
	}
	defer rows.Close()

	var opportunities []ArbitrageOpportunity
	for rows.Next() {
		var opp ArbitrageOpportunity
		err := rows.Scan(
			&opp.ID,
			&opp.OpportunityID,
			&opp.Symbol,
			&opp.Direction,
			&opp.BuyExchange,
			&opp.BuyPrice,
			&opp.SellExchange,
			&opp.SellPrice,
			&opp.ExecutableVolume,
			&opp.EstimatedNetProfit,
			&opp.EstimatedNetProfitPct,
			&opp.Confidence,
			&opp.Executed,
			&opp.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan opportunity: %w", err)
		}
		opportunities = append(opportunities, opp)
	}

	return opportunities, nil
}

// GetBySymbol retrieves opportunities for a specific symbol
func (r *OpportunityRepository) GetBySymbol(ctx context.Context, symbol string, limit int) ([]ArbitrageOpportunity, error) {
	query := `
		SELECT id, opportunity_id, symbol, direction,
			buy_exchange, buy_price, sell_exchange, sell_price,
			executable_volume, estimated_net_profit, estimated_net_profit_pct,
			confidence, executed, created_at
		FROM arbitrage_opportunities
		WHERE symbol = $1
		ORDER BY created_at DESC
		LIMIT $2
	`

	rows, err := r.pool.Query(ctx, query, symbol, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get opportunities by symbol: %w", err)
	}
	defer rows.Close()

	var opportunities []ArbitrageOpportunity
	for rows.Next() {
		var opp ArbitrageOpportunity
		err := rows.Scan(
			&opp.ID,
			&opp.OpportunityID,
			&opp.Symbol,
			&opp.Direction,
			&opp.BuyExchange,
			&opp.BuyPrice,
			&opp.SellExchange,
			&opp.SellPrice,
			&opp.ExecutableVolume,
			&opp.EstimatedNetProfit,
			&opp.EstimatedNetProfitPct,
			&opp.Confidence,
			&opp.Executed,
			&opp.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan opportunity: %w", err)
		}
		opportunities = append(opportunities, opp)
	}

	return opportunities, nil
}

// MarkAsExecuted marks an opportunity as executed
func (r *OpportunityRepository) MarkAsExecuted(ctx context.Context, opportunityID string) error {
	query := `
		UPDATE arbitrage_opportunities
		SET executed = true
		WHERE opportunity_id = $1
	`

	result, err := r.pool.Exec(ctx, query, opportunityID)
	if err != nil {
		return fmt.Errorf("failed to mark opportunity as executed: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("opportunity not found: %s", opportunityID)
	}

	return nil
}

// GetExecutionStats returns statistics about opportunity execution
func (r *OpportunityRepository) GetExecutionStats(ctx context.Context, hours int) (*OpportunityStats, error) {
	query := `
		SELECT
			COUNT(*) as total_opportunities,
			COUNT(CASE WHEN executed = true THEN 1 END) as executed_count,
			COUNT(CASE WHEN executed = false THEN 1 END) as missed_count,
			AVG(estimated_net_profit_pct) as avg_profit_pct,
			MAX(estimated_net_profit_pct) as max_profit_pct,
			MIN(estimated_net_profit_pct) as min_profit_pct,
			SUM(estimated_net_profit) as total_estimated_profit,
			AVG(confidence) as avg_confidence
		FROM arbitrage_opportunities
		WHERE created_at > NOW() - INTERVAL '$1 hours'
	`

	var stats OpportunityStats
	err := r.pool.QueryRow(ctx, query, hours).Scan(
		&stats.TotalOpportunities,
		&stats.ExecutedCount,
		&stats.MissedCount,
		&stats.AvgProfitPct,
		&stats.MaxProfitPct,
		&stats.MinProfitPct,
		&stats.TotalEstimatedProfit,
		&stats.AvgConfidence,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get execution stats: %w", err)
	}

	// Calculate execution rate
	if stats.TotalOpportunities > 0 {
		stats.ExecutionRate = float64(stats.ExecutedCount) / float64(stats.TotalOpportunities) * 100
	}

	return &stats, nil
}

// GetTopOpportunities returns the top N opportunities by profit percentage
func (r *OpportunityRepository) GetTopOpportunities(ctx context.Context, limit int, hours int) ([]ArbitrageOpportunity, error) {
	query := `
		SELECT id, opportunity_id, symbol, direction,
			buy_exchange, buy_price, sell_exchange, sell_price,
			executable_volume, estimated_net_profit, estimated_net_profit_pct,
			confidence, executed, created_at
		FROM arbitrage_opportunities
		WHERE created_at > NOW() - INTERVAL '$1 hours'
		ORDER BY estimated_net_profit_pct DESC
		LIMIT $2
	`

	rows, err := r.pool.Query(ctx, query, hours, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get top opportunities: %w", err)
	}
	defer rows.Close()

	var opportunities []ArbitrageOpportunity
	for rows.Next() {
		var opp ArbitrageOpportunity
		err := rows.Scan(
			&opp.ID,
			&opp.OpportunityID,
			&opp.Symbol,
			&opp.Direction,
			&opp.BuyExchange,
			&opp.BuyPrice,
			&opp.SellExchange,
			&opp.SellPrice,
			&opp.ExecutableVolume,
			&opp.EstimatedNetProfit,
			&opp.EstimatedNetProfitPct,
			&opp.Confidence,
			&opp.Executed,
			&opp.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan opportunity: %w", err)
		}
		opportunities = append(opportunities, opp)
	}

	return opportunities, nil
}

// DeleteOldOpportunities removes opportunities older than the retention period
func (r *OpportunityRepository) DeleteOldOpportunities(ctx context.Context, retentionDays int) (int64, error) {
	query := `
		DELETE FROM arbitrage_opportunities
		WHERE created_at < NOW() - INTERVAL '$1 days'
	`

	result, err := r.pool.Exec(ctx, query, retentionDays)
	if err != nil {
		return 0, fmt.Errorf("failed to delete old opportunities: %w", err)
	}

	return result.RowsAffected(), nil
}

// OpportunityStats represents statistics about opportunities
type OpportunityStats struct {
	TotalOpportunities   int     `json:"totalOpportunities"`
	ExecutedCount        int     `json:"executedCount"`
	MissedCount          int     `json:"missedCount"`
	ExecutionRate        float64 `json:"executionRate"`
	AvgProfitPct         float64 `json:"avgProfitPct"`
	MaxProfitPct         float64 `json:"maxProfitPct"`
	MinProfitPct         float64 `json:"minProfitPct"`
	TotalEstimatedProfit float64 `json:"totalEstimatedProfit"`
	AvgConfidence        float64 `json:"avgConfidence"`
}
