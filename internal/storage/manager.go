package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

// Manager handles all storage operations
type Manager struct {
	db                    *Database
	orderRepo             *OrderRepository
	tradeRepo             *TradeRepository
	balanceRepo           *BalanceRepository
	opportunityRepo       *OpportunityRepository
	persistence           *PersistenceService
	reconciliation        *ReconciliationService
	logger                *zap.Logger
	balanceSnapshotTicker *time.Ticker
	dataCleanupTicker     *time.Ticker
	stopChan              chan struct{}
	adapters              map[common.Exchange]adapters.ExchangeAdapter
}

// ManagerConfig holds storage manager configuration
type ManagerConfig struct {
	Database                DatabaseConfig
	ReconciliationInterval  time.Duration
	BalanceSnapshotInterval time.Duration
	DataCleanupInterval     time.Duration
	BalanceRetentionDays    int
	MonitorOnly             bool // If true, skip balance monitoring
}

// NewManager creates a new storage manager
func NewManager(config ManagerConfig, adapters map[common.Exchange]adapters.ExchangeAdapter, logger *zap.Logger) (*Manager, error) {
	// Convert config
	dbConfig := DatabaseConfig{
		Host:            config.Database.Host,
		Port:            config.Database.Port,
		User:            config.Database.User,
		Password:        config.Database.Password,
		Database:        config.Database.Database,
		SSLMode:         config.Database.SSLMode,
		MaxConns:        config.Database.MaxConns,
		MinConns:        config.Database.MinConns,
		MaxConnLifetime: config.Database.MaxConnLifetime,
		MaxConnIdleTime: config.Database.MaxConnIdleTime,
	}

	// Create database connection
	db, err := NewDatabase(dbConfig, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// Create repositories
	orderRepo := NewOrderRepository(db, logger)
	tradeRepo := NewTradeRepository(db, logger)
	balanceRepo := NewBalanceRepository(db, logger)
	opportunityRepo := NewOpportunityRepository(db.pool, logger)

	// Create services
	persistence := NewPersistenceService(orderRepo, tradeRepo, balanceRepo, opportunityRepo, logger)
	reconciliation := NewReconciliationService(orderRepo, adapters, config.ReconciliationInterval, logger)

	return &Manager{
		db:              db,
		orderRepo:       orderRepo,
		tradeRepo:       tradeRepo,
		balanceRepo:     balanceRepo,
		opportunityRepo: opportunityRepo,
		persistence:     persistence,
		reconciliation:  reconciliation,
		logger:          logger,
		stopChan:        make(chan struct{}),
		adapters:        adapters,
	}, nil
}

// Start starts the storage manager and background tasks
func (m *Manager) Start(ctx context.Context, config ManagerConfig) error {
	m.logger.Info("Starting storage manager")

	// Start reconciliation service only if not in monitor-only mode
	if !config.MonitorOnly {
		if err := m.reconciliation.Start(ctx); err != nil {
			return fmt.Errorf("failed to start reconciliation service: %w", err)
		}

		// Start balance snapshot routine only if not in monitor-only mode
		m.balanceSnapshotTicker = time.NewTicker(config.BalanceSnapshotInterval)
		go m.balanceSnapshotRoutine(ctx)

		m.logger.Info("Balance monitoring and reconciliation enabled")
	} else {
		m.logger.Info("Monitor-only mode: Balance monitoring and reconciliation disabled")
	}

	// Start data cleanup routine
	m.dataCleanupTicker = time.NewTicker(config.DataCleanupInterval)
	go m.dataCleanupRoutine(ctx, config.BalanceRetentionDays)

	m.logger.Info("Storage manager started successfully")
	return nil
}

// Stop stops the storage manager
func (m *Manager) Stop() error {
	m.logger.Info("Stopping storage manager")

	close(m.stopChan)

	// Stop reconciliation
	if err := m.reconciliation.Stop(); err != nil {
		m.logger.Error("Error stopping reconciliation", zap.Error(err))
	}

	// Stop tickers
	if m.balanceSnapshotTicker != nil {
		m.balanceSnapshotTicker.Stop()
	}
	if m.dataCleanupTicker != nil {
		m.dataCleanupTicker.Stop()
	}

	// Close database
	m.db.Close()

	m.logger.Info("Storage manager stopped")
	return nil
}

// GetPersistence returns the persistence service
func (m *Manager) GetPersistence() *PersistenceService {
	return m.persistence
}

// GetOrderRepository returns the order repository
func (m *Manager) GetOrderRepository() *OrderRepository {
	return m.orderRepo
}

// GetTradeRepository returns the trade repository
func (m *Manager) GetTradeRepository() *TradeRepository {
	return m.tradeRepo
}

// GetBalanceRepository returns the balance repository
func (m *Manager) GetBalanceRepository() *BalanceRepository {
	return m.balanceRepo
}

// GetOpportunityRepository returns the opportunity repository
func (m *Manager) GetOpportunityRepository() *OpportunityRepository {
	return m.opportunityRepo
}

// GetDatabase returns the database instance
func (m *Manager) GetDatabase() *Database {
	return m.db
}

// balanceSnapshotRoutine periodically saves balance snapshots
func (m *Manager) balanceSnapshotRoutine(ctx context.Context) {
	m.logger.Info("Balance snapshot routine started")

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopChan:
			return
		case <-m.balanceSnapshotTicker.C:
			m.snapshotBalances(ctx)
		}
	}
}

// snapshotBalances captures balance snapshots from all exchanges
func (m *Manager) snapshotBalances(ctx context.Context) {
	// Skip if no adapters configured (monitor-only mode with placeholder keys)
	if len(m.adapters) == 0 {
		return
	}

	balances := make(map[common.Exchange]map[string]common.Balance)

	for exchange, adapter := range m.adapters {
		exchangeBalances, err := adapter.GetBalance(ctx)
		if err != nil {
			// Only log at debug level to reduce noise in monitor-only mode
			m.logger.Debug("Failed to get balance for snapshot",
				zap.String("exchange", string(exchange)),
				zap.Error(err))
			continue
		}
		balances[exchange] = exchangeBalances
	}

	if len(balances) > 0 {
		if err := m.persistence.PersistBalanceSnapshots(ctx, balances); err != nil {
			m.logger.Error("Failed to persist balance snapshots", zap.Error(err))
		} else {
			m.logger.Debug("Balance snapshots persisted successfully")
		}
	}
}

// dataCleanupRoutine periodically cleans up old data
func (m *Manager) dataCleanupRoutine(ctx context.Context, retentionDays int) {
	m.logger.Info("Data cleanup routine started",
		zap.Int("retentionDays", retentionDays))

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopChan:
			return
		case <-m.dataCleanupTicker.C:
			if err := m.persistence.CleanupOldData(ctx, retentionDays); err != nil {
				m.logger.Error("Failed to cleanup old data", zap.Error(err))
			}
		}
	}
}

// Health checks the health of the storage system
func (m *Manager) Health(ctx context.Context) error {
	return m.db.Health(ctx)
}
