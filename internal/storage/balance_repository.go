package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// BalanceRepository handles balance snapshot persistence
type BalanceRepository struct {
	db     *Database
	logger *zap.Logger
}

// NewBalanceRepository creates a new balance repository
func NewBalanceRepository(db *Database, logger *zap.Logger) *BalanceRepository {
	return &BalanceRepository{
		db:     db,
		logger: logger,
	}
}

// CreateSnapshot inserts a balance snapshot
func (r *BalanceRepository) CreateSnapshot(ctx context.Context, snapshot *BalanceSnapshot) error {
	query := `
		INSERT INTO balances_snapshot (
			id, exchange, asset, available, locked, total, timestamp
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7
		)`

	snapshot.ID = uuid.New()
	snapshot.Timestamp = time.Now()

	_, err := r.db.Pool().Exec(ctx, query,
		snapshot.ID,
		snapshot.Exchange,
		snapshot.Asset,
		snapshot.Available,
		snapshot.Locked,
		snapshot.Total,
		snapshot.Timestamp,
	)

	if err != nil {
		r.logger.Error("Failed to create balance snapshot",
			zap.String("exchange", snapshot.Exchange),
			zap.String("asset", snapshot.Asset),
			zap.Error(err))
		return fmt.Errorf("failed to create balance snapshot: %w", err)
	}

	r.logger.Debug("Balance snapshot created",
		zap.String("exchange", snapshot.Exchange),
		zap.String("asset", snapshot.Asset),
		zap.Float64("total", snapshot.Total))

	return nil
}

// CreateBatchSnapshots inserts multiple balance snapshots in a transaction
func (r *BalanceRepository) CreateBatchSnapshots(ctx context.Context, snapshots []BalanceSnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}

	tx, err := r.db.Pool().Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		INSERT INTO balances_snapshot (
			id, exchange, asset, available, locked, total, timestamp
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7
		)`

	timestamp := time.Now()
	for i := range snapshots {
		snapshots[i].ID = uuid.New()
		snapshots[i].Timestamp = timestamp

		_, err := tx.Exec(ctx, query,
			snapshots[i].ID,
			snapshots[i].Exchange,
			snapshots[i].Asset,
			snapshots[i].Available,
			snapshots[i].Locked,
			snapshots[i].Total,
			snapshots[i].Timestamp,
		)

		if err != nil {
			r.logger.Error("Failed to insert balance snapshot",
				zap.String("exchange", snapshots[i].Exchange),
				zap.String("asset", snapshots[i].Asset),
				zap.Error(err))
			return fmt.Errorf("failed to insert balance snapshot: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	r.logger.Info("Batch balance snapshots created",
		zap.Int("count", len(snapshots)))

	return nil
}

// GetLatestSnapshot retrieves the latest balance snapshot for an exchange and asset
func (r *BalanceRepository) GetLatestSnapshot(ctx context.Context, exchange, asset string) (*BalanceSnapshot, error) {
	query := `
		SELECT id, exchange, asset, available, locked, total, timestamp
		FROM balances_snapshot
		WHERE exchange = $1 AND asset = $2
		ORDER BY timestamp DESC
		LIMIT 1`

	var snapshot BalanceSnapshot
	err := r.db.Pool().QueryRow(ctx, query, exchange, asset).Scan(
		&snapshot.ID,
		&snapshot.Exchange,
		&snapshot.Asset,
		&snapshot.Available,
		&snapshot.Locked,
		&snapshot.Total,
		&snapshot.Timestamp,
	)

	if err != nil {
		r.logger.Error("Failed to get latest snapshot",
			zap.String("exchange", exchange),
			zap.String("asset", asset),
			zap.Error(err))
		return nil, fmt.Errorf("failed to get latest snapshot: %w", err)
	}

	return &snapshot, nil
}

// GetSnapshotsByTimeRange retrieves balance snapshots within a time range
func (r *BalanceRepository) GetSnapshotsByTimeRange(ctx context.Context, exchange, asset string, startTime, endTime time.Time) ([]BalanceSnapshot, error) {
	query := `
		SELECT id, exchange, asset, available, locked, total, timestamp
		FROM balances_snapshot
		WHERE exchange = $1 AND asset = $2 
		  AND timestamp >= $3 AND timestamp <= $4
		ORDER BY timestamp DESC`

	rows, err := r.db.Pool().Query(ctx, query, exchange, asset, startTime, endTime)
	if err != nil {
		r.logger.Error("Failed to get snapshots by time range",
			zap.String("exchange", exchange),
			zap.String("asset", asset),
			zap.Error(err))
		return nil, fmt.Errorf("failed to get snapshots: %w", err)
	}
	defer rows.Close()

	var snapshots []BalanceSnapshot
	for rows.Next() {
		var snapshot BalanceSnapshot
		err := rows.Scan(
			&snapshot.ID,
			&snapshot.Exchange,
			&snapshot.Asset,
			&snapshot.Available,
			&snapshot.Locked,
			&snapshot.Total,
			&snapshot.Timestamp,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan snapshot: %w", err)
		}
		snapshots = append(snapshots, snapshot)
	}

	return snapshots, nil
}

// GetAllLatestSnapshots retrieves the latest snapshots for all assets across all exchanges
func (r *BalanceRepository) GetAllLatestSnapshots(ctx context.Context) ([]BalanceSnapshot, error) {
	query := `
		WITH ranked_snapshots AS (
			SELECT 
				id, exchange, asset, available, locked, total, timestamp,
				ROW_NUMBER() OVER (PARTITION BY exchange, asset ORDER BY timestamp DESC) as rn
			FROM balances_snapshot
		)
		SELECT id, exchange, asset, available, locked, total, timestamp
		FROM ranked_snapshots
		WHERE rn = 1
		ORDER BY exchange, asset`

	rows, err := r.db.Pool().Query(ctx, query)
	if err != nil {
		r.logger.Error("Failed to get all latest snapshots", zap.Error(err))
		return nil, fmt.Errorf("failed to get snapshots: %w", err)
	}
	defer rows.Close()

	var snapshots []BalanceSnapshot
	for rows.Next() {
		var snapshot BalanceSnapshot
		err := rows.Scan(
			&snapshot.ID,
			&snapshot.Exchange,
			&snapshot.Asset,
			&snapshot.Available,
			&snapshot.Locked,
			&snapshot.Total,
			&snapshot.Timestamp,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan snapshot: %w", err)
		}
		snapshots = append(snapshots, snapshot)
	}

	return snapshots, nil
}

// DeleteOldSnapshots deletes snapshots older than the specified duration
func (r *BalanceRepository) DeleteOldSnapshots(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoffTime := time.Now().Add(-olderThan)

	query := `
		DELETE FROM balances_snapshot
		WHERE timestamp < $1`

	result, err := r.db.Pool().Exec(ctx, query, cutoffTime)
	if err != nil {
		r.logger.Error("Failed to delete old snapshots", zap.Error(err))
		return 0, fmt.Errorf("failed to delete old snapshots: %w", err)
	}

	rowsAffected := result.RowsAffected()
	r.logger.Info("Deleted old balance snapshots",
		zap.Int64("count", rowsAffected),
		zap.Duration("olderThan", olderThan))

	return rowsAffected, nil
}

