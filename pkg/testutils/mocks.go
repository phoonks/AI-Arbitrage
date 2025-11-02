package testutils

import (
	"context"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
)

// MockExchangeAdapter is a mock implementation of ExchangeAdapter for testing
type MockExchangeAdapter struct {
	Name       common.Exchange
	Connected  bool
	Orderbooks map[string]common.OrderbookSnapshot
	Balances   map[string]common.Balance
	Orders     map[string]common.OrderResponse
}

// NewMockExchangeAdapter creates a new mock exchange adapter
func NewMockExchangeAdapter(name common.Exchange) *MockExchangeAdapter {
	return &MockExchangeAdapter{
		Name:       name,
		Connected:  true,
		Orderbooks: make(map[string]common.OrderbookSnapshot),
		Balances:   make(map[string]common.Balance),
		Orders:     make(map[string]common.OrderResponse),
	}
}

// GetName returns the exchange name
func (m *MockExchangeAdapter) GetName() common.Exchange {
	return m.Name
}

// SubscribeOrderbook subscribes to orderbook updates (mock implementation)
func (m *MockExchangeAdapter) SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error {
	// Mock implementation - would normally set up WebSocket subscription
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if book, exists := m.Orderbooks[symbol]; exists {
					event := common.OrderbookEvent{
						Exchange:     m.Name,
						Symbol:       symbol,
						Bids:         book.Bids,
						Asks:         book.Asks,
						LastUpdateID: book.LastUpdateID,
						Timestamp:    time.Now(),
						SourceTime:   time.Now(),
						IsSnapshot:   false,
					}

					select {
					case ch <- event:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()
	return nil
}

// GetSnapshot gets a fresh orderbook snapshot (mock implementation)
func (m *MockExchangeAdapter) GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error) {
	if book, exists := m.Orderbooks[symbol]; exists {
		return book, nil
	}

	// Return empty snapshot if not found
	return common.OrderbookSnapshot{
		Exchange:     m.Name,
		Symbol:       symbol,
		Bids:         []common.PriceLevel{},
		Asks:         []common.PriceLevel{},
		LastUpdateID: 0,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
	}, nil
}

// PlaceOrder places an order (mock implementation)
func (m *MockExchangeAdapter) PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error) {
	// Mock order placement
	response := common.OrderResponse{
		OrderID:       "mock_order_" + order.ClientOrderID,
		ClientOrderID: order.ClientOrderID,
		Symbol:        order.Symbol,
		Side:          order.Side,
		Type:          order.Type,
		Quantity:      order.Quantity,
		Price:         order.Price,
		Status:        common.OrderStatusNew,
		Timestamp:     time.Now(),
	}

	// Store the order
	m.Orders[response.OrderID] = response

	return response, nil
}

// CancelOrder cancels an order (mock implementation)
func (m *MockExchangeAdapter) CancelOrder(ctx context.Context, orderID string) error {
	if order, exists := m.Orders[orderID]; exists {
		order.Status = common.OrderStatusCanceled
		m.Orders[orderID] = order
	}
	return nil
}

// GetBalance gets account balances (mock implementation)
func (m *MockExchangeAdapter) GetBalance(ctx context.Context) (map[string]common.Balance, error) {
	return m.Balances, nil
}

// SubscribeUserStream subscribes to user stream events (mock implementation)
func (m *MockExchangeAdapter) SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error {
	// Mock implementation - would normally set up user stream subscription
	return nil
}

// GetOrderStatus gets the status of a specific order (mock implementation)
func (m *MockExchangeAdapter) GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error) {
	if order, exists := m.Orders[orderID]; exists {
		return order, nil
	}

	return common.OrderResponse{}, nil
}

// GetOpenOrders gets all open orders for a symbol (mock implementation)
func (m *MockExchangeAdapter) GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error) {
	var openOrders []common.OrderResponse
	for _, order := range m.Orders {
		if order.Symbol == symbol && order.Status == common.OrderStatusNew {
			openOrders = append(openOrders, order)
		}
	}
	return openOrders, nil
}

// IsConnected checks if the adapter is connected (mock implementation)
func (m *MockExchangeAdapter) IsConnected() bool {
	return m.Connected
}

// Close closes the adapter (mock implementation)
func (m *MockExchangeAdapter) Close() error {
	m.Connected = false
	return nil
}

// SetMockOrderbook sets a mock orderbook for testing
func (m *MockExchangeAdapter) SetMockOrderbook(symbol string, book common.OrderbookSnapshot) {
	m.Orderbooks[symbol] = book
}

// SetMockBalance sets a mock balance for testing
func (m *MockExchangeAdapter) SetMockBalance(asset string, balance common.Balance) {
	m.Balances[asset] = balance
}

// MockAdapterFactory creates mock adapters for testing
type MockAdapterFactory struct{}

// CreateBinanceAdapter creates a mock Binance adapter
func (f *MockAdapterFactory) CreateBinanceAdapter(config adapters.BinanceConfig) (adapters.ExchangeAdapter, error) {
	return NewMockExchangeAdapter(common.ExchangeBinance), nil
}

// CreateBybitAdapter creates a mock Bybit adapter
func (f *MockAdapterFactory) CreateBybitAdapter(config adapters.BybitConfig) (adapters.ExchangeAdapter, error) {
	return NewMockExchangeAdapter(common.ExchangeBybit), nil
}
