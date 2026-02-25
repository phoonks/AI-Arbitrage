package marketdata

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

// Manager implements the MarketDataManager interface
type Manager struct {
	adapters      map[common.Exchange]adapters.ExchangeAdapter
	orderbooks    map[string]map[common.Exchange]*OrderbookState // symbol -> exchange -> orderbook
	orderbookMux  sync.RWMutex
	logger        *zap.Logger
	stopChan      chan struct{}
	wg            sync.WaitGroup
	config        *Config
	eventChannels []chan<- common.OrderbookEvent
	eventMux      sync.RWMutex
}

// OrderbookState represents the current state of an orderbook
type OrderbookState struct {
	Snapshot     common.OrderbookSnapshot
	LastUpdateID int64
	LastUpdate   time.Time
	IsValid      bool
	Mutex        sync.RWMutex
}

// Config holds market data manager configuration
type Config struct {
	BookDepthLevels  int               `json:"bookDepthLevels"`
	MaxBookLatencyMs int               `json:"maxBookLatencyMs"`
	ResyncInterval   time.Duration     `json:"resyncInterval"`
	Symbols          []string          `json:"symbols"`
	Exchanges        []common.Exchange `json:"exchanges"`
}

// NewManager creates a new market data manager
func NewManager(adapters map[common.Exchange]adapters.ExchangeAdapter, config *Config, logger *zap.Logger) *Manager {
	return &Manager{
		adapters:   adapters,
		orderbooks: make(map[string]map[common.Exchange]*OrderbookState),
		logger:     logger,
		stopChan:   make(chan struct{}),
		config:     config,
	}
}

// Start starts the market data manager
func (m *Manager) Start(ctx context.Context) error {
	m.logger.Info("Starting Market Data Manager")

	// Initialize orderbook states for all symbols and exchanges
	for _, symbol := range m.config.Symbols {
		m.orderbooks[symbol] = make(map[common.Exchange]*OrderbookState)
		for _, exchange := range m.config.Exchanges {
			if adapter, exists := m.adapters[exchange]; exists {
				m.orderbooks[symbol][exchange] = &OrderbookState{
					IsValid: false,
				}

				// Start orderbook subscription for this symbol/exchange
				m.wg.Add(1)
				go m.subscribeOrderbook(ctx, adapter, symbol)
			}
		}
	}

	// Start periodic resync
	m.wg.Add(1)
	go m.periodicResync(ctx)

	m.logger.Info("Market Data Manager started successfully")
	return nil
}

// Stop stops the market data manager
func (m *Manager) Stop() error {
	m.logger.Info("Stopping Market Data Manager")

	close(m.stopChan)
	m.wg.Wait()

	m.logger.Info("Market Data Manager stopped")
	return nil
}

// Subscribe subscribes to market data for a symbol on an exchange
func (m *Manager) Subscribe(ctx context.Context, exchange common.Exchange, symbol string) error {
	m.logger.Info("Subscribing to market data",
		zap.String("exchange", string(exchange)),
		zap.String("symbol", symbol))

	adapter, exists := m.adapters[exchange]
	if !exists {
		return fmt.Errorf("adapter not found for exchange: %s", exchange)
	}

	// Initialize orderbook state if not exists
	m.orderbookMux.Lock()
	if m.orderbooks[symbol] == nil {
		m.orderbooks[symbol] = make(map[common.Exchange]*OrderbookState)
	}
	if m.orderbooks[symbol][exchange] == nil {
		m.orderbooks[symbol][exchange] = &OrderbookState{
			IsValid: false,
		}
	}
	m.orderbookMux.Unlock()

	// Start orderbook subscription
	m.wg.Add(1)
	go m.subscribeOrderbook(ctx, adapter, symbol)

	return nil
}

// subscribeOrderbook handles orderbook subscription for a specific adapter and symbol
func (m *Manager) subscribeOrderbook(ctx context.Context, adapter adapters.ExchangeAdapter, symbol string) {
	defer m.wg.Done()

	orderbookChan := make(chan common.OrderbookEvent, 100)

	// Subscribe to orderbook updates
	err := adapter.SubscribeOrderbook(ctx, symbol, orderbookChan)
	if err != nil {
		m.logger.Error("Failed to subscribe to orderbook",
			zap.String("exchange", string(adapter.GetName())),
			zap.String("symbol", symbol),
			zap.Error(err))
		return
	}

	m.logger.Info("Successfully subscribed to orderbook",
		zap.String("exchange", string(adapter.GetName())),
		zap.String("symbol", symbol))

	// Process orderbook events
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopChan:
			return
		case event := <-orderbookChan:
			m.processOrderbookEvent(event)
		}
	}
}

// processOrderbookEvent processes incoming orderbook events
func (m *Manager) processOrderbookEvent(event common.OrderbookEvent) {
	m.orderbookMux.Lock()
	defer m.orderbookMux.Unlock()

	symbol := event.Symbol
	exchange := event.Exchange

	// Get or create orderbook state
	if m.orderbooks[symbol] == nil {
		m.orderbooks[symbol] = make(map[common.Exchange]*OrderbookState)
	}
	if m.orderbooks[symbol][exchange] == nil {
		m.orderbooks[symbol][exchange] = &OrderbookState{
			IsValid: false,
		}
	}

	state := m.orderbooks[symbol][exchange]
	state.Mutex.Lock()
	defer state.Mutex.Unlock()

	// Check if this is a snapshot or delta
	if event.IsSnapshot {
		// Full snapshot - replace the entire orderbook
		state.Snapshot = common.OrderbookSnapshot{
			Exchange:     event.Exchange,
			Symbol:       event.Symbol,
			Bids:         event.Bids,
			Asks:         event.Asks,
			LastUpdateID: event.LastUpdateID,
			Timestamp:    event.Timestamp,
			SourceTime:   event.SourceTime,
		}
		state.LastUpdateID = event.LastUpdateID
		state.IsValid = true

		m.logger.Debug("Updated orderbook snapshot",
			zap.String("exchange", string(exchange)),
			zap.String("symbol", symbol),
			zap.Int64("update_id", event.LastUpdateID),
			zap.Int("bids_count", len(event.Bids)),
			zap.Int("asks_count", len(event.Asks)))
	} else {
		// Delta update - apply incremental changes
		if !state.IsValid {
			// If we don't have a valid base, request a snapshot
			m.logger.Warn("Received delta without valid base, requesting snapshot",
				zap.String("exchange", string(exchange)),
				zap.String("symbol", symbol))
			go m.requestSnapshot(exchange, symbol)
			return
		}

		// Apply delta to existing orderbook
		if err := m.applyDelta(state, event); err != nil {
			m.logger.Error("Failed to apply delta, requesting snapshot",
				zap.String("exchange", string(exchange)),
				zap.String("symbol", symbol),
				zap.Error(err))
			go m.requestSnapshot(exchange, symbol)
			return
		}
	}

	state.LastUpdate = time.Now()

	// Broadcast the event to all subscribers
	m.broadcastEvent(event)
}

// applyDelta applies incremental changes to the orderbook
func (m *Manager) applyDelta(state *OrderbookState, event common.OrderbookEvent) error {
	// Check sequence number
	if event.LastUpdateID <= state.LastUpdateID {
		return fmt.Errorf("stale update: received %d, expected > %d",
			event.LastUpdateID, state.LastUpdateID)
	}

	// Apply bid updates
	for _, bid := range event.Bids {
		if bid.Quantity == 0 {
			// Remove price level
			m.removePriceLevel(&state.Snapshot.Bids, bid.Price)
		} else {
			// Update or add price level
			m.updatePriceLevel(&state.Snapshot.Bids, bid.Price, bid.Quantity)
		}
	}

	// Apply ask updates
	for _, ask := range event.Asks {
		if ask.Quantity == 0 {
			// Remove price level
			m.removePriceLevel(&state.Snapshot.Asks, ask.Price)
		} else {
			// Update or add price level
			m.updatePriceLevel(&state.Snapshot.Asks, ask.Price, ask.Quantity)
		}
	}

	// Update sequence number
	state.LastUpdateID = event.LastUpdateID
	state.Snapshot.LastUpdateID = event.LastUpdateID
	state.Snapshot.Timestamp = event.Timestamp
	state.Snapshot.SourceTime = event.SourceTime

	return nil
}

// updatePriceLevel updates or adds a price level
func (m *Manager) updatePriceLevel(levels *[]common.PriceLevel, price, quantity float64) {
	// Find existing level
	for i, level := range *levels {
		if level.Price == price {
			(*levels)[i].Quantity = quantity
			return
		}
	}

	// Add new level
	*levels = append(*levels, common.PriceLevel{
		Price:    price,
		Quantity: quantity,
	})

	// Sort levels (bids descending, asks ascending)
	m.sortPriceLevels(levels)
}

// removePriceLevel removes a price level
func (m *Manager) removePriceLevel(levels *[]common.PriceLevel, price float64) {
	for i, level := range *levels {
		if level.Price == price {
			*levels = append((*levels)[:i], (*levels)[i+1:]...)
			return
		}
	}
}

// sortPriceLevels sorts price levels appropriately
func (m *Manager) sortPriceLevels(levels *[]common.PriceLevel) {
	// This is a simple implementation - in production, you might want to use
	// a more efficient data structure like a sorted map or tree
	if len(*levels) == 0 {
		return
	}

	// Check if this is bids (descending) or asks (ascending)
	// We can determine this by checking if the first level is higher than the last
	if (*levels)[0].Price > (*levels)[len(*levels)-1].Price {
		// Bids - sort descending
		for i := 0; i < len(*levels)-1; i++ {
			for j := i + 1; j < len(*levels); j++ {
				if (*levels)[i].Price < (*levels)[j].Price {
					(*levels)[i], (*levels)[j] = (*levels)[j], (*levels)[i]
				}
			}
		}
	} else {
		// Asks - sort ascending
		for i := 0; i < len(*levels)-1; i++ {
			for j := i + 1; j < len(*levels); j++ {
				if (*levels)[i].Price > (*levels)[j].Price {
					(*levels)[i], (*levels)[j] = (*levels)[j], (*levels)[i]
				}
			}
		}
	}
}

// requestSnapshot is deprecated - we use WebSocket-only to avoid API bans
// Keeping this function for backward compatibility but it does nothing
func (m *Manager) requestSnapshot(exchange common.Exchange, symbol string) {
	// DISABLED: This function was causing API rate limit bans
	// We now rely purely on WebSocket streams for orderbook updates
	// The initial snapshot will come from the first WebSocket message
	m.logger.Debug("requestSnapshot called but disabled (WebSocket-only mode)",
		zap.String("exchange", string(exchange)),
		zap.String("symbol", symbol))
}

// periodicResync performs periodic resync of orderbooks
func (m *Manager) periodicResync(ctx context.Context) {
	defer m.wg.Done()

	ticker := time.NewTicker(m.config.ResyncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopChan:
			return
		case <-ticker.C:
			m.checkOrderbookHealth()
		}
	}
}

// checkOrderbookHealth checks orderbook health without making API calls
func (m *Manager) checkOrderbookHealth() {
	m.orderbookMux.RLock()
	defer m.orderbookMux.RUnlock()

	staleCount := 0
	totalCount := 0

	for symbol, exchanges := range m.orderbooks {
		for exchange, state := range exchanges {
			totalCount++

			state.Mutex.RLock()
			isValid := state.IsValid
			lastUpdate := state.LastUpdate
			age := time.Since(lastUpdate)
			state.Mutex.RUnlock()

			// Just log stale orderbooks, don't request snapshots
			if !isValid || age > time.Duration(m.config.MaxBookLatencyMs)*time.Millisecond {
				staleCount++
				m.logger.Debug("Stale orderbook detected",
					zap.String("exchange", string(exchange)),
					zap.String("symbol", symbol),
					zap.Bool("is_valid", isValid),
					zap.Float64("age_seconds", age.Seconds()))
			}
		}
	}

	if staleCount > 0 {
		m.logger.Info("Orderbook health check",
			zap.Int("total", totalCount),
			zap.Int("stale", staleCount),
			zap.Int("healthy", totalCount-staleCount))
	}
}

// resyncOrderbooks is deprecated - we use WebSocket-only to avoid API bans
// Keeping this function for backward compatibility but it does nothing
func (m *Manager) resyncOrderbooks() {
	// DISABLED: This function was causing API rate limit bans
	// We now rely purely on WebSocket streams for orderbook updates
	// If a WebSocket disconnects, it will automatically reconnect
	m.logger.Debug("resyncOrderbooks called but disabled (WebSocket-only mode)")
}

// broadcastEvent broadcasts an event to all subscribers
func (m *Manager) broadcastEvent(event common.OrderbookEvent) {
	m.eventMux.RLock()
	defer m.eventMux.RUnlock()

	for _, ch := range m.eventChannels {
		select {
		case ch <- event:
		default:
			// Channel is full, skip this event
			m.logger.Warn("Event channel full, dropping event",
				zap.String("exchange", string(event.Exchange)),
				zap.String("symbol", event.Symbol))
		}
	}
}

// GetOrderbook gets the current orderbook for a symbol on an exchange
func (m *Manager) GetOrderbook(exchange common.Exchange, symbol string) (*common.OrderbookSnapshot, error) {
	m.orderbookMux.RLock()
	defer m.orderbookMux.RUnlock()

	exchangeOrderbooks, exists := m.orderbooks[symbol]
	if !exists {
		return nil, fmt.Errorf("no orderbook data for symbol: %s", symbol)
	}

	state, exists := exchangeOrderbooks[exchange]
	if !exists {
		return nil, fmt.Errorf("no orderbook data for exchange: %s", exchange)
	}

	state.Mutex.RLock()
	defer state.Mutex.RUnlock()

	if !state.IsValid {
		return nil, fmt.Errorf("orderbook not valid for %s on %s", symbol, exchange)
	}

	// Return a copy of the snapshot
	snapshot := state.Snapshot
	return &snapshot, nil
}

// GetTopOfBook gets the top of book prices for a symbol on an exchange
func (m *Manager) GetTopOfBook(exchange common.Exchange, symbol string) (bestBid, bestAsk float64, err error) {
	orderbook, err := m.GetOrderbook(exchange, symbol)
	if err != nil {
		return 0, 0, err
	}

	if len(orderbook.Bids) == 0 || len(orderbook.Asks) == 0 {
		return 0, 0, fmt.Errorf("insufficient orderbook data")
	}

	bestBid = orderbook.Bids[0].Price
	bestAsk = orderbook.Asks[0].Price

	return bestBid, bestAsk, nil
}

// IsConnected checks if market data is flowing for an exchange
func (m *Manager) IsConnected(exchange common.Exchange) bool {
	adapter, exists := m.adapters[exchange]
	if !exists {
		return false
	}

	return adapter.IsConnected()
}

// Close closes the market data manager
func (m *Manager) Close() error {
	return m.Stop()
}

// SubscribeToEvents subscribes to orderbook events
func (m *Manager) SubscribeToEvents(ch chan<- common.OrderbookEvent) {
	m.eventMux.Lock()
	defer m.eventMux.Unlock()

	m.eventChannels = append(m.eventChannels, ch)
}

// UnsubscribeFromEvents unsubscribes from orderbook events
func (m *Manager) UnsubscribeFromEvents(ch chan<- common.OrderbookEvent) {
	m.eventMux.Lock()
	defer m.eventMux.Unlock()

	for i, eventCh := range m.eventChannels {
		if eventCh == ch {
			m.eventChannels = append(m.eventChannels[:i], m.eventChannels[i+1:]...)
			break
		}
	}
}
