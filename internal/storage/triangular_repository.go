package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// TriangularRepository handles database operations for triangular arbitrage
type TriangularRepository struct {
	pool   *pgxpool.Pool
	logger *zap.Logger
}

// NewTriangularRepository creates a new repository
func NewTriangularRepository(pool *pgxpool.Pool, logger *zap.Logger) *TriangularRepository {
	return &TriangularRepository{
		pool:   pool,
		logger: logger,
	}
}

// Create inserts a new triangular opportunity
func (r *TriangularRepository) Create(ctx context.Context, opp *TriangularOpportunity) error {
	query := `
		INSERT INTO triangular_opportunities (
			opportunity_id, exchange, path_name,
			step1_market, step1_side, step1_price,
			step2_market, step2_side, step2_price,
			step3_market, step3_side, step3_price,
			start_amount, end_amount,
			estimated_profit, estimated_profit_pct,
			confidence, executed, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		RETURNING id, created_at
	`

	err := r.pool.QueryRow(
		ctx, query,
		opp.OpportunityID, opp.Exchange, opp.PathName,
		opp.Step1Market, opp.Step1Side, opp.Step1Price,
		opp.Step2Market, opp.Step2Side, opp.Step2Price,
		opp.Step3Market, opp.Step3Side, opp.Step3Price,
		opp.StartAmount, opp.EndAmount,
		opp.EstimatedProfit, opp.EstimatedProfitPct,
		opp.Confidence, opp.Executed, opp.CreatedAt,
	).Scan(&opp.ID, &opp.CreatedAt)

	if err != nil {
		r.logger.Error("Failed to create triangular opportunity",
			zap.String("opportunityID", opp.OpportunityID),
			zap.Error(err))
		return fmt.Errorf("failed to create triangular opportunity: %w", err)
	}

	return nil
}

// GetRecent retrieves recent triangular opportunities
func (r *TriangularRepository) GetRecent(ctx context.Context, limit int) ([]TriangularOpportunity, error) {
	query := `
		SELECT id, opportunity_id, exchange, path_name,
			step1_market, step1_side, step1_price,
			step2_market, step2_side, step2_price,
			step3_market, step3_side, step3_price,
			start_amount, end_amount,
			estimated_profit, estimated_profit_pct,
			confidence, executed, execution_id,
			created_at, executed_at
		FROM triangular_opportunities
		ORDER BY created_at DESC
		LIMIT $1
	`

	rows, err := r.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get recent opportunities: %w", err)
	}
	defer rows.Close()

	var opportunities []TriangularOpportunity
	for rows.Next() {
		var opp TriangularOpportunity
		err := rows.Scan(
			&opp.ID, &opp.OpportunityID, &opp.Exchange, &opp.PathName,
			&opp.Step1Market, &opp.Step1Side, &opp.Step1Price,
			&opp.Step2Market, &opp.Step2Side, &opp.Step2Price,
			&opp.Step3Market, &opp.Step3Side, &opp.Step3Price,
			&opp.StartAmount, &opp.EndAmount,
			&opp.EstimatedProfit, &opp.EstimatedProfitPct,
			&opp.Confidence, &opp.Executed, &opp.ExecutionID,
			&opp.CreatedAt, &opp.ExecutedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan opportunity: %w", err)
		}
		opportunities = append(opportunities, opp)
	}

	return opportunities, nil
}

// GetByExchange retrieves opportunities for a specific exchange
func (r *TriangularRepository) GetByExchange(ctx context.Context, exchange string, limit int) ([]TriangularOpportunity, error) {
	query := `
		SELECT id, opportunity_id, exchange, path_name,
			step1_market, step1_side, step1_price,
			step2_market, step2_side, step2_price,
			step3_market, step3_side, step3_price,
			start_amount, end_amount,
			estimated_profit, estimated_profit_pct,
			confidence, executed, execution_id,
			created_at, executed_at
		FROM triangular_opportunities
		WHERE exchange = $1
		ORDER BY created_at DESC
		LIMIT $2
	`

	rows, err := r.pool.Query(ctx, query, exchange, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get opportunities by exchange: %w", err)
	}
	defer rows.Close()

	var opportunities []TriangularOpportunity
	for rows.Next() {
		var opp TriangularOpportunity
		err := rows.Scan(
			&opp.ID, &opp.OpportunityID, &opp.Exchange, &opp.PathName,
			&opp.Step1Market, &opp.Step1Side, &opp.Step1Price,
			&opp.Step2Market, &opp.Step2Side, &opp.Step2Price,
			&opp.Step3Market, &opp.Step3Side, &opp.Step3Price,
			&opp.StartAmount, &opp.EndAmount,
			&opp.EstimatedProfit, &opp.EstimatedProfitPct,
			&opp.Confidence, &opp.Executed, &opp.ExecutionID,
			&opp.CreatedAt, &opp.ExecutedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan opportunity: %w", err)
		}
		opportunities = append(opportunities, opp)
	}

	return opportunities, nil
}

// MarkAsExecuted marks an opportunity as executed
func (r *TriangularRepository) MarkAsExecuted(ctx context.Context, opportunityID, executionID string) error {
	query := `
		UPDATE triangular_opportunities
		SET executed = true, execution_id = $1, executed_at = $2
		WHERE opportunity_id = $3
	`

	result, err := r.pool.Exec(ctx, query, executionID, time.Now(), opportunityID)
	if err != nil {
		return fmt.Errorf("failed to mark opportunity as executed: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("opportunity not found: %s", opportunityID)
	}

	return nil
}

// GetStats returns statistics about triangular opportunities
func (r *TriangularRepository) GetStats(ctx context.Context, hours int) (*TriangularStats, error) {
	query := `
		SELECT
			COUNT(*) as total_opportunities,
			COUNT(CASE WHEN executed = true THEN 1 END) as executed_count,
			AVG(estimated_profit_pct) as avg_profit_pct,
			MAX(estimated_profit_pct) as max_profit_pct,
			SUM(estimated_profit) as total_estimated_profit
		FROM triangular_opportunities
		WHERE created_at > NOW() - INTERVAL '1 hour' * $1
	`

	var stats TriangularStats
	err := r.pool.QueryRow(ctx, query, hours).Scan(
		&stats.TotalOpportunities,
		&stats.ExecutedCount,
		&stats.AvgProfitPct,
		&stats.MaxProfitPct,
		&stats.TotalEstimatedProfit,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get stats: %w", err)
	}

	if stats.TotalOpportunities > 0 {
		stats.ExecutionRate = float64(stats.ExecutedCount) / float64(stats.TotalOpportunities) * 100
	}

	return &stats, nil
}

// TriangularStats represents statistics about triangular opportunities
type TriangularStats struct {
	TotalOpportunities   int     `json:"totalOpportunities"`
	ExecutedCount        int     `json:"executedCount"`
	ExecutionRate        float64 `json:"executionRate"`
	AvgProfitPct         float64 `json:"avgProfitPct"`
	MaxProfitPct         float64 `json:"maxProfitPct"`
	TotalEstimatedProfit float64 `json:"totalEstimatedProfit"`
}
