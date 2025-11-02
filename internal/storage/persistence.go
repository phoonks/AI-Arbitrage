package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// PersistenceService handles persistence of execution data
type PersistenceService struct {
	orderRepo       *OrderRepository
	tradeRepo       *TradeRepository
	balanceRepo     *BalanceRepository
	opportunityRepo *OpportunityRepository
	logger          *zap.Logger
}

// NewPersistenceService creates a new persistence service
func NewPersistenceService(
	orderRepo *OrderRepository,
	tradeRepo *TradeRepository,
	balanceRepo *BalanceRepository,
	opportunityRepo *OpportunityRepository,
	logger *zap.Logger,
) *PersistenceService {
	return &PersistenceService{
		orderRepo:       orderRepo,
		tradeRepo:       tradeRepo,
		balanceRepo:     balanceRepo,
		opportunityRepo: opportunityRepo,
		logger:          logger,
	}
}

// PersistOrder saves an order to the database
func (s *PersistenceService) PersistOrder(ctx context.Context, orderResp common.OrderResponse) error {
	order := &Order{
		OrderID:        orderResp.OrderID,
		ClientOrderID:  orderResp.ClientOrderID,
		Exchange:       "", // Will be set by caller
		Symbol:         orderResp.Symbol,
		Side:           string(orderResp.Side),
		Type:           string(orderResp.Type),
		Quantity:       orderResp.Quantity,
		Price:          orderResp.Price,
		Status:         string(orderResp.Status),
		FilledQuantity: orderResp.ExecutedQuantity,
		AveragePrice:   orderResp.ExecutedPrice,
		Fees:           orderResp.Fee,
	}

	return s.orderRepo.Create(ctx, order)
}

// PersistOrderWithExchange saves an order with exchange information
func (s *PersistenceService) PersistOrderWithExchange(ctx context.Context, orderResp common.OrderResponse, exchange string) (*uuid.UUID, error) {
	order := &Order{
		OrderID:        orderResp.OrderID,
		ClientOrderID:  orderResp.ClientOrderID,
		Exchange:       exchange,
		Symbol:         orderResp.Symbol,
		Side:           string(orderResp.Side),
		Type:           string(orderResp.Type),
		Quantity:       orderResp.Quantity,
		Price:          orderResp.Price,
		Status:         string(orderResp.Status),
		FilledQuantity: orderResp.ExecutedQuantity,
		AveragePrice:   orderResp.ExecutedPrice,
		Fees:           orderResp.Fee,
	}

	if err := s.orderRepo.Create(ctx, order); err != nil {
		return nil, err
	}

	return &order.ID, nil
}

// UpdateOrder updates an existing order
func (s *PersistenceService) UpdateOrder(ctx context.Context, orderResp common.OrderResponse, exchange string) error {
	// Get existing order by client order ID
	existingOrder, err := s.orderRepo.GetByClientOrderID(ctx, orderResp.ClientOrderID)
	if err != nil {
		// If order doesn't exist, create it
		_, err := s.PersistOrderWithExchange(ctx, orderResp, exchange)
		return err
	}

	// Update order fields
	existingOrder.OrderID = orderResp.OrderID
	existingOrder.Status = string(orderResp.Status)
	existingOrder.FilledQuantity = orderResp.ExecutedQuantity
	existingOrder.AveragePrice = orderResp.ExecutedPrice
	existingOrder.Fees = orderResp.Fee

	return s.orderRepo.Update(ctx, existingOrder)
}

// PersistTrade saves a completed arbitrage trade
func (s *PersistenceService) PersistTrade(ctx context.Context, executionResult common.ExecutionResult) error {
	// Get order IDs from database
	buyOrder, err := s.orderRepo.GetByClientOrderID(ctx, executionResult.BuyResult.ClientOrderID)
	if err != nil {
		s.logger.Error("Failed to get buy order for trade persistence",
			zap.String("clientOrderID", executionResult.BuyResult.ClientOrderID),
			zap.Error(err))
		return fmt.Errorf("failed to get buy order: %w", err)
	}

	sellOrder, err := s.orderRepo.GetByClientOrderID(ctx, executionResult.SellResult.ClientOrderID)
	if err != nil {
		s.logger.Error("Failed to get sell order for trade persistence",
			zap.String("clientOrderID", executionResult.SellResult.ClientOrderID),
			zap.Error(err))
		return fmt.Errorf("failed to get sell order: %w", err)
	}

	// Create trade record
	trade := &Trade{
		TradeID:       executionResult.ExecutionID,
		BuyOrderID:    buyOrder.ID,
		SellOrderID:   sellOrder.ID,
		Symbol:        executionResult.OpportunityID, // Use opportunity symbol
		Direction:     executionResult.Status,        // Direction info
		Quantity:      executionResult.BuyResult.ExecutedQuantity,
		AvgBuyPrice:   executionResult.BuyResult.ExecutedPrice,
		AvgSellPrice:  executionResult.SellResult.ExecutedPrice,
		BuyFees:       executionResult.BuyResult.Fee,
		SellFees:      executionResult.SellResult.Fee,
		NetPnL:        executionResult.NetProfit,
		NetPnLPct:     executionResult.NetProfitPct,
		ExecutionTime: int(executionResult.ExecutionTime.Milliseconds()),
		Status:        executionResult.Status,
	}

	return s.tradeRepo.Create(ctx, trade)
}

// PersistBalanceSnapshots saves multiple balance snapshots
func (s *PersistenceService) PersistBalanceSnapshots(ctx context.Context, balances map[common.Exchange]map[string]common.Balance) error {
	var snapshots []BalanceSnapshot

	for exchange, assets := range balances {
		for asset, balance := range assets {
			snapshot := BalanceSnapshot{
				Exchange:  string(exchange),
				Asset:     asset,
				Available: balance.Available,
				Locked:    balance.Locked,
				Total:     balance.Total,
			}
			snapshots = append(snapshots, snapshot)
		}
	}

	if len(snapshots) == 0 {
		return nil
	}

	return s.balanceRepo.CreateBatchSnapshots(ctx, snapshots)
}

// GetTradingStats retrieves trading statistics for a time period
func (s *PersistenceService) GetTradingStats(ctx context.Context, hours int) (*PnLSummary, error) {
	endTime := time.Now()
	startTime := endTime.Add(-time.Duration(hours) * time.Hour)

	return s.tradeRepo.GetPnLSummary(ctx, startTime, endTime)
}

// GetRecentTrades retrieves recent trades
func (s *PersistenceService) GetRecentTrades(ctx context.Context, limit int) ([]Trade, error) {
	return s.tradeRepo.GetRecentTrades(ctx, limit)
}

// GetDailyPnL retrieves daily PnL for the last N days
func (s *PersistenceService) GetDailyPnL(ctx context.Context, days int) ([]DailyPnL, error) {
	endTime := time.Now()
	startTime := endTime.AddDate(0, 0, -days)

	return s.tradeRepo.GetDailyPnL(ctx, startTime, endTime)
}

// CleanupOldData removes old balance snapshots
func (s *PersistenceService) CleanupOldData(ctx context.Context, retentionDays int) error {
	retentionDuration := time.Duration(retentionDays) * 24 * time.Hour

	deleted, err := s.balanceRepo.DeleteOldSnapshots(ctx, retentionDuration)
	if err != nil {
		return err
	}

	s.logger.Info("Cleaned up old balance snapshots",
		zap.Int64("deleted", deleted),
		zap.Int("retentionDays", retentionDays))

	return nil
}

// PersistOpportunity saves an arbitrage opportunity to the database
func (s *PersistenceService) PersistOpportunity(ctx context.Context, opportunity common.ArbitrageOpportunity) error {
	opp := &ArbitrageOpportunity{
		OpportunityID:         opportunity.ID,
		Symbol:                opportunity.Symbol,
		Direction:             string(opportunity.Direction),
		BuyExchange:           string(opportunity.Buy.Exchange),
		BuyPrice:              opportunity.Buy.Price,
		SellExchange:          string(opportunity.Sell.Exchange),
		SellPrice:             opportunity.Sell.Price,
		ExecutableVolume:      opportunity.ExecutableVolume,
		EstimatedNetProfit:    opportunity.EstimatedNetProfit,
		EstimatedNetProfitPct: opportunity.EstimatedNetProfitPct,
		Confidence:            opportunity.Confidence,
		Executed:              false,
		CreatedAt:             opportunity.CreatedAt,
	}

	return s.opportunityRepo.Create(ctx, opp)
}

// MarkOpportunityAsExecuted marks an opportunity as executed
func (s *PersistenceService) MarkOpportunityAsExecuted(ctx context.Context, opportunityID string) error {
	return s.opportunityRepo.MarkAsExecuted(ctx, opportunityID)
}

// GetOpportunityStats retrieves opportunity statistics
func (s *PersistenceService) GetOpportunityStats(ctx context.Context, hours int) (*OpportunityStats, error) {
	return s.opportunityRepo.GetExecutionStats(ctx, hours)
}

// GetRecentOpportunities retrieves recent opportunities
func (s *PersistenceService) GetRecentOpportunities(ctx context.Context, limit int) ([]ArbitrageOpportunity, error) {
	return s.opportunityRepo.GetRecent(ctx, limit)
}

// GetTopOpportunities retrieves top opportunities by profit percentage
func (s *PersistenceService) GetTopOpportunities(ctx context.Context, limit int, hours int) ([]ArbitrageOpportunity, error) {
	return s.opportunityRepo.GetTopOpportunities(ctx, limit, hours)
}
