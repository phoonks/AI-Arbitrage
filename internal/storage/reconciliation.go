package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

// ReconciliationService handles periodic order status reconciliation
type ReconciliationService struct {
	orderRepo *OrderRepository
	adapters  map[common.Exchange]adapters.ExchangeAdapter
	logger    *zap.Logger
	interval  time.Duration
	stopChan  chan struct{}
}

// NewReconciliationService creates a new reconciliation service
func NewReconciliationService(
	orderRepo *OrderRepository,
	adapters map[common.Exchange]adapters.ExchangeAdapter,
	interval time.Duration,
	logger *zap.Logger,
) *ReconciliationService {
	return &ReconciliationService{
		orderRepo: orderRepo,
		adapters:  adapters,
		logger:    logger,
		interval:  interval,
		stopChan:  make(chan struct{}),
	}
}

// Start begins the reconciliation service
func (s *ReconciliationService) Start(ctx context.Context) error {
	s.logger.Info("Starting reconciliation service",
		zap.Duration("interval", s.interval))

	go s.reconcileLoop(ctx)
	return nil
}

// Stop stops the reconciliation service
func (s *ReconciliationService) Stop() error {
	s.logger.Info("Stopping reconciliation service")
	close(s.stopChan)
	return nil
}

// reconcileLoop runs the reconciliation process periodically
func (s *ReconciliationService) reconcileLoop(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	// Run initial reconciliation immediately
	s.reconcile(ctx)

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("Reconciliation service stopped (context canceled)")
			return
		case <-s.stopChan:
			s.logger.Info("Reconciliation service stopped")
			return
		case <-ticker.C:
			s.reconcile(ctx)
		}
	}
}

// reconcile performs the reconciliation of open orders
func (s *ReconciliationService) reconcile(ctx context.Context) {
	s.logger.Debug("Starting order reconciliation")

	// Get all open orders from database
	openOrders, err := s.orderRepo.GetOpenOrders(ctx)
	if err != nil {
		s.logger.Error("Failed to get open orders for reconciliation",
			zap.Error(err))
		return
	}

	if len(openOrders) == 0 {
		s.logger.Debug("No open orders to reconcile")
		return
	}

	s.logger.Info("Reconciling open orders",
		zap.Int("count", len(openOrders)))

	reconciledCount := 0
	mismatchCount := 0

	for _, order := range openOrders {
		exchange := common.Exchange(order.Exchange)
		adapter, exists := s.adapters[exchange]
		if !exists {
			s.logger.Warn("Adapter not found for exchange",
				zap.String("exchange", string(exchange)),
				zap.String("orderID", order.OrderID))
			continue
		}

		// Query exchange for order status
		exchangeOrder, err := adapter.GetOrderStatus(ctx, order.OrderID)
		if err != nil {
			s.logger.Warn("Failed to get order status from exchange",
				zap.String("exchange", string(exchange)),
				zap.String("orderID", order.OrderID),
				zap.Error(err))
			continue
		}

		// Check for mismatches
		if s.hasStatusMismatch(order, exchangeOrder) {
			mismatchCount++
			s.logger.Warn("Order status mismatch detected",
				zap.String("orderID", order.OrderID),
				zap.String("dbStatus", order.Status),
				zap.String("exchangeStatus", string(exchangeOrder.Status)),
				zap.Float64("dbFilledQty", order.FilledQuantity),
				zap.Float64("exchangeFilledQty", exchangeOrder.ExecutedQuantity))

			// Update database with exchange status
			order.Status = string(exchangeOrder.Status)
			order.FilledQuantity = exchangeOrder.ExecutedQuantity
			order.AveragePrice = exchangeOrder.ExecutedPrice
			order.Fees = exchangeOrder.Fee

			if err := s.orderRepo.Update(ctx, &order); err != nil {
				s.logger.Error("Failed to update order during reconciliation",
					zap.String("orderID", order.OrderID),
					zap.Error(err))
				continue
			}

			reconciledCount++
		}
	}

	s.logger.Info("Reconciliation completed",
		zap.Int("totalChecked", len(openOrders)),
		zap.Int("mismatches", mismatchCount),
		zap.Int("updated", reconciledCount))
}

// hasStatusMismatch checks if there's a mismatch between database and exchange
func (s *ReconciliationService) hasStatusMismatch(dbOrder Order, exchangeOrder common.OrderResponse) bool {
	// Status mismatch
	if dbOrder.Status != string(exchangeOrder.Status) {
		return true
	}

	// Filled quantity mismatch (with small tolerance for floating point)
	filledQtyDiff := dbOrder.FilledQuantity - exchangeOrder.ExecutedQuantity
	if filledQtyDiff > 0.00000001 || filledQtyDiff < -0.00000001 {
		return true
	}

	return false
}

// ReconcileSingleOrder reconciles a single order immediately
func (s *ReconciliationService) ReconcileSingleOrder(ctx context.Context, orderID string, exchange common.Exchange) error {
	adapter, exists := s.adapters[exchange]
	if !exists {
		return fmt.Errorf("adapter not found for exchange: %s", exchange)
	}

	// Get order from database
	dbOrder, err := s.orderRepo.GetByClientOrderID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("failed to get order from database: %w", err)
	}

	// Get order status from exchange
	exchangeOrder, err := adapter.GetOrderStatus(ctx, dbOrder.OrderID)
	if err != nil {
		return fmt.Errorf("failed to get order status from exchange: %w", err)
	}

	// Update if mismatch
	if s.hasStatusMismatch(*dbOrder, exchangeOrder) {
		s.logger.Info("Updating order from reconciliation",
			zap.String("orderID", orderID),
			zap.String("oldStatus", dbOrder.Status),
			zap.String("newStatus", string(exchangeOrder.Status)))

		dbOrder.Status = string(exchangeOrder.Status)
		dbOrder.FilledQuantity = exchangeOrder.ExecutedQuantity
		dbOrder.AveragePrice = exchangeOrder.ExecutedPrice
		dbOrder.Fees = exchangeOrder.Fee

		if err := s.orderRepo.Update(ctx, dbOrder); err != nil {
			return fmt.Errorf("failed to update order: %w", err)
		}
	}

	return nil
}

