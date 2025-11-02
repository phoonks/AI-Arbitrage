package marketdata

import (
	"context"
	"testing"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

func TestMarketDataManager(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	// Create mock adapters
	mockAdapters := make(map[common.Exchange]adapters.ExchangeAdapter)

	config := &Config{
		BookDepthLevels:  20,
		MaxBookLatencyMs: 1000,
		ResyncInterval:   5 * time.Second,
		Symbols:          []string{"BTC/USDT"},
		Exchanges:        []common.Exchange{common.ExchangeBinance, common.ExchangeBybit},
	}

	manager := NewManager(mockAdapters, config, logger)

	// Test Start
	ctx := context.Background()
	err := manager.Start(ctx)
	if err != nil {
		t.Errorf("Failed to start manager: %v", err)
	}

	// Test Stop
	err = manager.Stop()
	if err != nil {
		t.Errorf("Failed to stop manager: %v", err)
	}
}

func TestOrderbookState(t *testing.T) {
	state := &OrderbookState{
		IsValid: false,
	}

	// Test initial state
	if state.IsValid {
		t.Error("Expected initial state to be invalid")
	}

	// Test setting valid state
	state.IsValid = true
	state.LastUpdateID = 12345
	state.LastUpdate = time.Now()

	if !state.IsValid {
		t.Error("Expected state to be valid after setting")
	}

	if state.LastUpdateID != 12345 {
		t.Errorf("Expected LastUpdateID to be 12345, got %d", state.LastUpdateID)
	}
}

func TestPriceLevelOperations(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	manager := &Manager{
		logger: logger,
	}

	// Test updatePriceLevel
	levels := []common.PriceLevel{}
	manager.updatePriceLevel(&levels, 50000.0, 1.0)

	if len(levels) != 1 {
		t.Errorf("Expected 1 level, got %d", len(levels))
	}

	if levels[0].Price != 50000.0 || levels[0].Quantity != 1.0 {
		t.Errorf("Expected price 50000.0 and quantity 1.0, got %f and %f", levels[0].Price, levels[0].Quantity)
	}

	// Test updating existing level
	manager.updatePriceLevel(&levels, 50000.0, 2.0)

	if len(levels) != 1 {
		t.Errorf("Expected 1 level after update, got %d", len(levels))
	}

	if levels[0].Quantity != 2.0 {
		t.Errorf("Expected quantity 2.0 after update, got %f", levels[0].Quantity)
	}

	// Test removePriceLevel
	manager.removePriceLevel(&levels, 50000.0)

	if len(levels) != 0 {
		t.Errorf("Expected 0 levels after removal, got %d", len(levels))
	}
}

func TestSortPriceLevels(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	manager := &Manager{
		logger: logger,
	}

	// Test sorting bids (descending)
	bids := []common.PriceLevel{
		{Price: 49000.0, Quantity: 1.0},
		{Price: 50000.0, Quantity: 2.0},
		{Price: 48000.0, Quantity: 1.5},
	}

	manager.sortPriceLevels(&bids)

	// Check if sorted in descending order
	for i := 0; i < len(bids)-1; i++ {
		if bids[i].Price < bids[i+1].Price {
			t.Errorf("Bids not sorted in descending order: %f < %f", bids[i].Price, bids[i+1].Price)
		}
	}

	// Test sorting asks (ascending)
	asks := []common.PriceLevel{
		{Price: 51000.0, Quantity: 1.0},
		{Price: 50000.0, Quantity: 2.0},
		{Price: 52000.0, Quantity: 1.5},
	}

	manager.sortPriceLevels(&asks)

	// Check if sorted in ascending order
	for i := 0; i < len(asks)-1; i++ {
		if asks[i].Price > asks[i+1].Price {
			t.Errorf("Asks not sorted in ascending order: %f > %f", asks[i].Price, asks[i+1].Price)
		}
	}
}

func TestOrderbookSnapshot(t *testing.T) {
	snapshot := common.OrderbookSnapshot{
		Exchange: common.ExchangeBinance,
		Symbol:   "BTC/USDT",
		Bids: []common.PriceLevel{
			{Price: 50000.0, Quantity: 1.0},
			{Price: 49999.0, Quantity: 2.0},
		},
		Asks: []common.PriceLevel{
			{Price: 50001.0, Quantity: 1.5},
			{Price: 50002.0, Quantity: 2.5},
		},
		LastUpdateID: 12345,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
	}

	// Test snapshot properties
	if snapshot.Exchange != common.ExchangeBinance {
		t.Errorf("Expected exchange Binance, got %s", snapshot.Exchange)
	}

	if snapshot.Symbol != "BTC/USDT" {
		t.Errorf("Expected symbol BTC/USDT, got %s", snapshot.Symbol)
	}

	if len(snapshot.Bids) != 2 {
		t.Errorf("Expected 2 bids, got %d", len(snapshot.Bids))
	}

	if len(snapshot.Asks) != 2 {
		t.Errorf("Expected 2 asks, got %d", len(snapshot.Asks))
	}

	if snapshot.LastUpdateID != 12345 {
		t.Errorf("Expected LastUpdateID 12345, got %d", snapshot.LastUpdateID)
	}
}

func TestOrderbookEvent(t *testing.T) {
	event := common.OrderbookEvent{
		Exchange: common.ExchangeBybit,
		Symbol:   "ETH/USDT",
		Bids: []common.PriceLevel{
			{Price: 3000.0, Quantity: 5.0},
		},
		Asks: []common.PriceLevel{
			{Price: 3001.0, Quantity: 3.0},
		},
		LastUpdateID: 67890,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
		IsSnapshot:   true,
	}

	// Test event properties
	if event.Exchange != common.ExchangeBybit {
		t.Errorf("Expected exchange Bybit, got %s", event.Exchange)
	}

	if event.Symbol != "ETH/USDT" {
		t.Errorf("Expected symbol ETH/USDT, got %s", event.Symbol)
	}

	if !event.IsSnapshot {
		t.Error("Expected IsSnapshot to be true")
	}

	if len(event.Bids) != 1 {
		t.Errorf("Expected 1 bid, got %d", len(event.Bids))
	}

	if len(event.Asks) != 1 {
		t.Errorf("Expected 1 ask, got %d", len(event.Asks))
	}
}

func TestConfig(t *testing.T) {
	config := &Config{
		BookDepthLevels:  20,
		MaxBookLatencyMs: 1000,
		ResyncInterval:   5 * time.Second,
		Symbols:          []string{"BTC/USDT", "ETH/USDT"},
		Exchanges:        []common.Exchange{common.ExchangeBinance, common.ExchangeBybit},
	}

	// Test config properties
	if config.BookDepthLevels != 20 {
		t.Errorf("Expected BookDepthLevels 20, got %d", config.BookDepthLevels)
	}

	if config.MaxBookLatencyMs != 1000 {
		t.Errorf("Expected MaxBookLatencyMs 1000, got %d", config.MaxBookLatencyMs)
	}

	if config.ResyncInterval != 5*time.Second {
		t.Errorf("Expected ResyncInterval 5s, got %v", config.ResyncInterval)
	}

	if len(config.Symbols) != 2 {
		t.Errorf("Expected 2 symbols, got %d", len(config.Symbols))
	}

	if len(config.Exchanges) != 2 {
		t.Errorf("Expected 2 exchanges, got %d", len(config.Exchanges))
	}
}

func TestManagerConcurrency(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	config := &Config{
		BookDepthLevels:  20,
		MaxBookLatencyMs: 1000,
		ResyncInterval:   5 * time.Second,
		Symbols:          []string{"BTC/USDT"},
		Exchanges:        []common.Exchange{common.ExchangeBinance},
	}

	manager := NewManager(make(map[common.Exchange]adapters.ExchangeAdapter), config, logger)

	// Test concurrent access to orderbooks
	go func() {
		manager.orderbookMux.Lock()
		manager.orderbooks["BTC/USDT"] = make(map[common.Exchange]*OrderbookState)
		manager.orderbookMux.Unlock()
	}()

	go func() {
		manager.orderbookMux.RLock()
		_ = manager.orderbooks["BTC/USDT"]
		manager.orderbookMux.RUnlock()
	}()

	// Give goroutines time to complete
	time.Sleep(100 * time.Millisecond)
}

func TestEventBroadcasting(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	manager := &Manager{
		logger: logger,
	}

	// Create event channels
	ch1 := make(chan common.OrderbookEvent, 10)
	ch2 := make(chan common.OrderbookEvent, 10)

	// Subscribe to events
	manager.SubscribeToEvents(ch1)
	manager.SubscribeToEvents(ch2)

	// Create test event
	event := common.OrderbookEvent{
		Exchange:     common.ExchangeBinance,
		Symbol:       "BTC/USDT",
		Bids:         []common.PriceLevel{{Price: 50000.0, Quantity: 1.0}},
		Asks:         []common.PriceLevel{{Price: 50001.0, Quantity: 1.0}},
		LastUpdateID: 12345,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
		IsSnapshot:   true,
	}

	// Broadcast event
	manager.broadcastEvent(event)

	// Check if both channels received the event
	select {
	case receivedEvent := <-ch1:
		if receivedEvent.Symbol != event.Symbol {
			t.Errorf("Expected symbol %s, got %s", event.Symbol, receivedEvent.Symbol)
		}
	case <-time.After(1 * time.Second):
		t.Error("Timeout waiting for event on ch1")
	}

	select {
	case receivedEvent := <-ch2:
		if receivedEvent.Symbol != event.Symbol {
			t.Errorf("Expected symbol %s, got %s", event.Symbol, receivedEvent.Symbol)
		}
	case <-time.After(1 * time.Second):
		t.Error("Timeout waiting for event on ch2")
	}

	// Test unsubscribe
	manager.UnsubscribeFromEvents(ch1)

	// Broadcast another event
	event2 := common.OrderbookEvent{
		Exchange:     common.ExchangeBybit,
		Symbol:       "ETH/USDT",
		Bids:         []common.PriceLevel{{Price: 3000.0, Quantity: 1.0}},
		Asks:         []common.PriceLevel{{Price: 3001.0, Quantity: 1.0}},
		LastUpdateID: 67890,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
		IsSnapshot:   true,
	}

	manager.broadcastEvent(event2)

	// ch1 should not receive the event (unsubscribed)
	select {
	case <-ch1:
		t.Error("ch1 should not receive event after unsubscribe")
	case <-time.After(100 * time.Millisecond):
		// Expected - no event received
	}

	// ch2 should still receive the event
	select {
	case receivedEvent := <-ch2:
		if receivedEvent.Symbol != event2.Symbol {
			t.Errorf("Expected symbol %s, got %s", event2.Symbol, receivedEvent.Symbol)
		}
	case <-time.After(1 * time.Second):
		t.Error("Timeout waiting for event on ch2")
	}
}
