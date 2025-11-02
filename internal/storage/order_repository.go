package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// OrderRepository handles order data persistence
type OrderRepository struct {
	db     *Database
	logger *zap.Logger
}

// NewOrderRepository creates a new order repository
func NewOrderRepository(db *Database, logger *zap.Logger) *OrderRepository {
	return &OrderRepository{
		db:     db,
		logger: logger,
	}
}

// Create inserts a new order into the database
func (r *OrderRepository) Create(ctx context.Context, order *Order) error {
	query := `
		INSERT INTO orders (
			id, order_id, client_order_id, exchange, symbol, side, type,
			quantity, price, status, filled_quantity, average_price, fees,
			created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
		)`

	order.ID = uuid.New()
	order.CreatedAt = time.Now()
	order.UpdatedAt = time.Now()

	_, err := r.db.Pool().Exec(ctx, query,
		order.ID,
		order.OrderID,
		order.ClientOrderID,
		order.Exchange,
		order.Symbol,
		order.Side,
		order.Type,
		order.Quantity,
		order.Price,
		order.Status,
		order.FilledQuantity,
		order.AveragePrice,
		order.Fees,
		order.CreatedAt,
		order.UpdatedAt,
	)

	if err != nil {
		r.logger.Error("Failed to create order",
			zap.String("clientOrderID", order.ClientOrderID),
			zap.Error(err))
		return fmt.Errorf("failed to create order: %w", err)
	}

	r.logger.Debug("Order created",
		zap.String("id", order.ID.String()),
		zap.String("clientOrderID", order.ClientOrderID),
		zap.String("exchange", order.Exchange),
		zap.String("symbol", order.Symbol))

	return nil
}

// Update updates an existing order
func (r *OrderRepository) Update(ctx context.Context, order *Order) error {
	query := `
		UPDATE orders SET
			order_id = $2,
			status = $3,
			filled_quantity = $4,
			average_price = $5,
			fees = $6,
			updated_at = $7
		WHERE id = $1`

	order.UpdatedAt = time.Now()

	result, err := r.db.Pool().Exec(ctx, query,
		order.ID,
		order.OrderID,
		order.Status,
		order.FilledQuantity,
		order.AveragePrice,
		order.Fees,
		order.UpdatedAt,
	)

	if err != nil {
		r.logger.Error("Failed to update order",
			zap.String("id", order.ID.String()),
			zap.Error(err))
		return fmt.Errorf("failed to update order: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("order not found: %s", order.ID)
	}

	r.logger.Debug("Order updated",
		zap.String("id", order.ID.String()),
		zap.String("status", order.Status))

	return nil
}

// GetByID retrieves an order by its ID
func (r *OrderRepository) GetByID(ctx context.Context, id uuid.UUID) (*Order, error) {
	query := `
		SELECT id, order_id, client_order_id, exchange, symbol, side, type,
			   quantity, price, status, filled_quantity, average_price, fees,
			   created_at, updated_at
		FROM orders
		WHERE id = $1`

	var order Order
	err := r.db.Pool().QueryRow(ctx, query, id).Scan(
		&order.ID,
		&order.OrderID,
		&order.ClientOrderID,
		&order.Exchange,
		&order.Symbol,
		&order.Side,
		&order.Type,
		&order.Quantity,
		&order.Price,
		&order.Status,
		&order.FilledQuantity,
		&order.AveragePrice,
		&order.Fees,
		&order.CreatedAt,
		&order.UpdatedAt,
	)

	if err == pgx.ErrNoRows {
		return nil, fmt.Errorf("order not found: %s", id)
	}

	if err != nil {
		r.logger.Error("Failed to get order",
			zap.String("id", id.String()),
			zap.Error(err))
		return nil, fmt.Errorf("failed to get order: %w", err)
	}

	return &order, nil
}

// GetByClientOrderID retrieves an order by its client order ID
func (r *OrderRepository) GetByClientOrderID(ctx context.Context, clientOrderID string) (*Order, error) {
	query := `
		SELECT id, order_id, client_order_id, exchange, symbol, side, type,
			   quantity, price, status, filled_quantity, average_price, fees,
			   created_at, updated_at
		FROM orders
		WHERE client_order_id = $1`

	var order Order
	err := r.db.Pool().QueryRow(ctx, query, clientOrderID).Scan(
		&order.ID,
		&order.OrderID,
		&order.ClientOrderID,
		&order.Exchange,
		&order.Symbol,
		&order.Side,
		&order.Type,
		&order.Quantity,
		&order.Price,
		&order.Status,
		&order.FilledQuantity,
		&order.AveragePrice,
		&order.Fees,
		&order.CreatedAt,
		&order.UpdatedAt,
	)

	if err == pgx.ErrNoRows {
		return nil, fmt.Errorf("order not found with client_order_id: %s", clientOrderID)
	}

	if err != nil {
		r.logger.Error("Failed to get order by client order ID",
			zap.String("clientOrderID", clientOrderID),
			zap.Error(err))
		return nil, fmt.Errorf("failed to get order: %w", err)
	}

	return &order, nil
}

// GetOpenOrders retrieves all open orders
func (r *OrderRepository) GetOpenOrders(ctx context.Context) ([]Order, error) {
	query := `
		SELECT id, order_id, client_order_id, exchange, symbol, side, type,
			   quantity, price, status, filled_quantity, average_price, fees,
			   created_at, updated_at
		FROM orders
		WHERE status IN ('NEW', 'PARTIALLY_FILLED')
		ORDER BY created_at DESC`

	rows, err := r.db.Pool().Query(ctx, query)
	if err != nil {
		r.logger.Error("Failed to get open orders", zap.Error(err))
		return nil, fmt.Errorf("failed to get open orders: %w", err)
	}
	defer rows.Close()

	var orders []Order
	for rows.Next() {
		var order Order
		err := rows.Scan(
			&order.ID,
			&order.OrderID,
			&order.ClientOrderID,
			&order.Exchange,
			&order.Symbol,
			&order.Side,
			&order.Type,
			&order.Quantity,
			&order.Price,
			&order.Status,
			&order.FilledQuantity,
			&order.AveragePrice,
			&order.Fees,
			&order.CreatedAt,
			&order.UpdatedAt,
		)
		if err != nil {
			r.logger.Error("Failed to scan order row", zap.Error(err))
			return nil, fmt.Errorf("failed to scan order: %w", err)
		}
		orders = append(orders, order)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating orders: %w", err)
	}

	return orders, nil
}

// GetRecentOrders retrieves recent orders with limit
func (r *OrderRepository) GetRecentOrders(ctx context.Context, limit int) ([]Order, error) {
	query := `
		SELECT id, order_id, client_order_id, exchange, symbol, side, type,
			   quantity, price, status, filled_quantity, average_price, fees,
			   created_at, updated_at
		FROM orders
		ORDER BY created_at DESC
		LIMIT $1`

	rows, err := r.db.Pool().Query(ctx, query, limit)
	if err != nil {
		r.logger.Error("Failed to get recent orders", zap.Error(err))
		return nil, fmt.Errorf("failed to get recent orders: %w", err)
	}
	defer rows.Close()

	var orders []Order
	for rows.Next() {
		var order Order
		err := rows.Scan(
			&order.ID,
			&order.OrderID,
			&order.ClientOrderID,
			&order.Exchange,
			&order.Symbol,
			&order.Side,
			&order.Type,
			&order.Quantity,
			&order.Price,
			&order.Status,
			&order.FilledQuantity,
			&order.AveragePrice,
			&order.Fees,
			&order.CreatedAt,
			&order.UpdatedAt,
		)
		if err != nil {
			r.logger.Error("Failed to scan order row", zap.Error(err))
			return nil, fmt.Errorf("failed to scan order: %w", err)
		}
		orders = append(orders, order)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating orders: %w", err)
	}

	return orders, nil
}

// GetOrdersByExchange retrieves orders for a specific exchange
func (r *OrderRepository) GetOrdersByExchange(ctx context.Context, exchange string, limit int) ([]Order, error) {
	query := `
		SELECT id, order_id, client_order_id, exchange, symbol, side, type,
			   quantity, price, status, filled_quantity, average_price, fees,
			   created_at, updated_at
		FROM orders
		WHERE exchange = $1
		ORDER BY created_at DESC
		LIMIT $2`

	rows, err := r.db.Pool().Query(ctx, query, exchange, limit)
	if err != nil {
		r.logger.Error("Failed to get orders by exchange",
			zap.String("exchange", exchange),
			zap.Error(err))
		return nil, fmt.Errorf("failed to get orders: %w", err)
	}
	defer rows.Close()

	var orders []Order
	for rows.Next() {
		var order Order
		err := rows.Scan(
			&order.ID,
			&order.OrderID,
			&order.ClientOrderID,
			&order.Exchange,
			&order.Symbol,
			&order.Side,
			&order.Type,
			&order.Quantity,
			&order.Price,
			&order.Status,
			&order.FilledQuantity,
			&order.AveragePrice,
			&order.Fees,
			&order.CreatedAt,
			&order.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan order: %w", err)
		}
		orders = append(orders, order)
	}

	return orders, nil
}

