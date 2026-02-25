package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AssetPairRepository handles database operations for asset pairs
type AssetPairRepository struct {
	db *pgxpool.Pool
}

// NewAssetPairRepository creates a new asset pair repository
func NewAssetPairRepository(db *pgxpool.Pool) *AssetPairRepository {
	return &AssetPairRepository{db: db}
}

// Create inserts a new asset pair
func (r *AssetPairRepository) Create(ctx context.Context, pair *AssetPair) error {
	query := `
		INSERT INTO asset_pairs (
			id, symbol, base_asset, quote_asset, enabled, min_trade_value_usd,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`

	pair.ID = uuid.New()
	pair.CreatedAt = time.Now()
	pair.UpdatedAt = time.Now()

	_, err := r.db.Exec(ctx, query,
		pair.ID, pair.Symbol, pair.BaseAsset, pair.QuoteAsset, pair.Enabled,
		pair.MinTradeValueUSD, pair.CreatedAt, pair.UpdatedAt,
	)

	return err
}

// Update updates an existing asset pair
func (r *AssetPairRepository) Update(ctx context.Context, pair *AssetPair) error {
	query := `
		UPDATE asset_pairs SET
			enabled = $2,
			min_trade_value_usd = $3,
			updated_at = $4
		WHERE id = $1
	`

	pair.UpdatedAt = time.Now()

	_, err := r.db.Exec(ctx, query,
		pair.ID, pair.Enabled, pair.MinTradeValueUSD, pair.UpdatedAt,
	)

	return err
}

// Upsert inserts or updates an asset pair based on symbol
func (r *AssetPairRepository) Upsert(ctx context.Context, pair *AssetPair) error {
	query := `
		INSERT INTO asset_pairs (
			id, symbol, base_asset, quote_asset, enabled, min_trade_value_usd,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (symbol) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			min_trade_value_usd = EXCLUDED.min_trade_value_usd,
			updated_at = EXCLUDED.updated_at
	`

	if pair.ID == uuid.Nil {
		pair.ID = uuid.New()
	}
	pair.CreatedAt = time.Now()
	pair.UpdatedAt = time.Now()

	_, err := r.db.Exec(ctx, query,
		pair.ID, pair.Symbol, pair.BaseAsset, pair.QuoteAsset, pair.Enabled,
		pair.MinTradeValueUSD, pair.CreatedAt, pair.UpdatedAt,
	)

	return err
}

// GetByID retrieves an asset pair by ID
func (r *AssetPairRepository) GetByID(ctx context.Context, id uuid.UUID) (*AssetPair, error) {
	query := `
		SELECT id, symbol, base_asset, quote_asset, enabled, min_trade_value_usd,
		       created_at, updated_at
		FROM asset_pairs
		WHERE id = $1
	`

	var pair AssetPair
	err := r.db.QueryRow(ctx, query, id).Scan(
		&pair.ID, &pair.Symbol, &pair.BaseAsset, &pair.QuoteAsset, &pair.Enabled,
		&pair.MinTradeValueUSD, &pair.CreatedAt, &pair.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &pair, nil
}

// GetBySymbol retrieves an asset pair by symbol
func (r *AssetPairRepository) GetBySymbol(ctx context.Context, symbol string) (*AssetPair, error) {
	query := `
		SELECT id, symbol, base_asset, quote_asset, enabled, min_trade_value_usd,
		       created_at, updated_at
		FROM asset_pairs
		WHERE symbol = $1
	`

	var pair AssetPair
	err := r.db.QueryRow(ctx, query, symbol).Scan(
		&pair.ID, &pair.Symbol, &pair.BaseAsset, &pair.QuoteAsset, &pair.Enabled,
		&pair.MinTradeValueUSD, &pair.CreatedAt, &pair.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &pair, nil
}

// GetAll retrieves all asset pairs
func (r *AssetPairRepository) GetAll(ctx context.Context) ([]*AssetPair, error) {
	query := `
		SELECT id, symbol, base_asset, quote_asset, enabled, min_trade_value_usd,
		       created_at, updated_at
		FROM asset_pairs
		ORDER BY symbol ASC
	`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pairs []*AssetPair
	for rows.Next() {
		var pair AssetPair
		err := rows.Scan(
			&pair.ID, &pair.Symbol, &pair.BaseAsset, &pair.QuoteAsset, &pair.Enabled,
			&pair.MinTradeValueUSD, &pair.CreatedAt, &pair.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, &pair)
	}

	return pairs, rows.Err()
}

// GetEnabled retrieves all enabled asset pairs
func (r *AssetPairRepository) GetEnabled(ctx context.Context) ([]*AssetPair, error) {
	query := `
		SELECT id, symbol, base_asset, quote_asset, enabled, min_trade_value_usd,
		       created_at, updated_at
		FROM asset_pairs
		WHERE enabled = true
		ORDER BY symbol ASC
	`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pairs []*AssetPair
	for rows.Next() {
		var pair AssetPair
		err := rows.Scan(
			&pair.ID, &pair.Symbol, &pair.BaseAsset, &pair.QuoteAsset, &pair.Enabled,
			&pair.MinTradeValueUSD, &pair.CreatedAt, &pair.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, &pair)
	}

	return pairs, rows.Err()
}

// Delete deletes an asset pair by ID
func (r *AssetPairRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM asset_pairs WHERE id = $1`
	_, err := r.db.Exec(ctx, query, id)
	return err
}

// DeleteBySymbol deletes an asset pair by symbol
func (r *AssetPairRepository) DeleteBySymbol(ctx context.Context, symbol string) error {
	query := `DELETE FROM asset_pairs WHERE symbol = $1`
	_, err := r.db.Exec(ctx, query, symbol)
	return err
}

// SetEnabled enables or disables an asset pair
func (r *AssetPairRepository) SetEnabled(ctx context.Context, symbol string, enabled bool) error {
	query := `
		UPDATE asset_pairs 
		SET enabled = $2, updated_at = $3
		WHERE symbol = $1
	`
	_, err := r.db.Exec(ctx, query, symbol, enabled, time.Now())
	return err
}

// Count returns the total number of asset pairs
func (r *AssetPairRepository) Count(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM asset_pairs").Scan(&count)
	return count, err
}

// CountEnabled returns the number of enabled asset pairs
func (r *AssetPairRepository) CountEnabled(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM asset_pairs WHERE enabled = true").Scan(&count)
	return count, err
}

// GetSymbols returns a list of all symbols
func (r *AssetPairRepository) GetSymbols(ctx context.Context, enabledOnly bool) ([]string, error) {
	query := "SELECT symbol FROM asset_pairs"
	if enabledOnly {
		query += " WHERE enabled = true"
	}
	query += " ORDER BY symbol ASC"

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var symbols []string
	for rows.Next() {
		var symbol string
		if err := rows.Scan(&symbol); err != nil {
			return nil, err
		}
		symbols = append(symbols, symbol)
	}

	return symbols, rows.Err()
}

// BulkUpsert inserts or updates multiple asset pairs
func (r *AssetPairRepository) BulkUpsert(ctx context.Context, pairs []*AssetPair) error {
	if len(pairs) == 0 {
		return nil
	}

	// Use a transaction for bulk operations
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		INSERT INTO asset_pairs (
			id, symbol, base_asset, quote_asset, enabled, min_trade_value_usd,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (symbol) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			min_trade_value_usd = EXCLUDED.min_trade_value_usd,
			updated_at = EXCLUDED.updated_at
	`

	for _, pair := range pairs {
		if pair.ID == uuid.Nil {
			pair.ID = uuid.New()
		}
		pair.CreatedAt = time.Now()
		pair.UpdatedAt = time.Now()

		_, err := tx.Exec(ctx, query,
			pair.ID, pair.Symbol, pair.BaseAsset, pair.QuoteAsset, pair.Enabled,
			pair.MinTradeValueUSD, pair.CreatedAt, pair.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("failed to upsert pair %s: %w", pair.Symbol, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}
