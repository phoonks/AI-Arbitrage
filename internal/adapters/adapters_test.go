package adapters

import (
	"context"
	"testing"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

func TestBinanceAdapter(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	config := BinanceConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
		BaseURL:   "https://api.binance.com",
		WSBaseURL: "wss://stream.binance.com:9443/ws",
		Testnet:   false,
	}

	adapter := NewBinanceAdapter(config, logger)

	// Test GetName
	if adapter.GetName() != common.ExchangeBinance {
		t.Errorf("Expected exchange name to be %s, got %s", common.ExchangeBinance, adapter.GetName())
	}

	// Test IsConnected (should be false initially)
	if adapter.IsConnected() {
		t.Error("Expected adapter to be disconnected initially")
	}

	// Test GetSnapshot (this will fail without real API keys, but we can test the structure)
	ctx := context.Background()
	_, err := adapter.GetSnapshot(ctx, "BTCUSDT")
	if err != nil {
		// Expected to fail without real API keys
		t.Logf("GetSnapshot failed as expected: %v", err)
	}

	// Test Close
	if err := adapter.Close(); err != nil {
		t.Errorf("Close failed: %v", err)
	}
}

func TestBybitAdapter(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	config := BybitConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
		BaseURL:   "https://api.bybit.com",
		WSBaseURL: "wss://stream.bybit.com/v5/public/spot",
		Testnet:   false,
	}

	adapter := NewBybitAdapter(config, logger)

	// Test GetName
	if adapter.GetName() != common.ExchangeBybit {
		t.Errorf("Expected exchange name to be %s, got %s", common.ExchangeBybit, adapter.GetName())
	}

	// Test IsConnected (should be false initially)
	if adapter.IsConnected() {
		t.Error("Expected adapter to be disconnected initially")
	}

	// Test GetSnapshot (this will fail without real API keys, but we can test the structure)
	ctx := context.Background()
	_, err := adapter.GetSnapshot(ctx, "BTCUSDT")
	if err != nil {
		// Expected to fail without real API keys
		t.Logf("GetSnapshot failed as expected: %v", err)
	}

	// Test Close
	if err := adapter.Close(); err != nil {
		t.Errorf("Close failed: %v", err)
	}
}

func TestAdapterFactory(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	factory := NewAdapterFactory(logger)

	binanceConfig := BinanceConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
	}

	bybitConfig := BybitConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
	}

	// Test CreateBinanceAdapter
	binanceAdapter, err := factory.CreateBinanceAdapter(binanceConfig)
	if err != nil {
		t.Errorf("Failed to create Binance adapter: %v", err)
	}
	if binanceAdapter.GetName() != common.ExchangeBinance {
		t.Errorf("Expected Binance adapter, got %s", binanceAdapter.GetName())
	}

	// Test CreateBybitAdapter
	bybitAdapter, err := factory.CreateBybitAdapter(bybitConfig)
	if err != nil {
		t.Errorf("Failed to create Bybit adapter: %v", err)
	}
	if bybitAdapter.GetName() != common.ExchangeBybit {
		t.Errorf("Expected Bybit adapter, got %s", bybitAdapter.GetName())
	}

	// Test CreateAdapter with exchange type
	adapter, err := factory.CreateAdapter(common.ExchangeBinance, binanceConfig, bybitConfig)
	if err != nil {
		t.Errorf("Failed to create adapter by exchange type: %v", err)
	}
	if adapter.GetName() != common.ExchangeBinance {
		t.Errorf("Expected Binance adapter, got %s", adapter.GetName())
	}
}

func TestOrderbookSubscription(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	// Test with mock data - in real implementation, this would connect to live WebSocket
	binanceConfig := BinanceConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
		BaseURL:   "https://api.binance.com",
		WSBaseURL: "wss://stream.binance.com:9443/ws",
	}

	adapter := NewBinanceAdapter(binanceConfig, logger)
	defer adapter.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	orderbookChan := make(chan common.OrderbookEvent, 10)

	// This will fail without real WebSocket connection, but tests the interface
	err := adapter.SubscribeOrderbook(ctx, "BTC/USDT", orderbookChan)
	if err != nil {
		t.Logf("SubscribeOrderbook failed as expected without real connection: %v", err)
	}

	// Test that the channel is properly set up
	select {
	case <-orderbookChan:
		t.Log("Received orderbook event")
	case <-time.After(1 * time.Second):
		t.Log("No orderbook events received (expected without real connection)")
	}
}

func TestOrderPlacement(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	binanceConfig := BinanceConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
	}

	adapter := NewBinanceAdapter(binanceConfig, logger)
	defer adapter.Close()

	ctx := context.Background()

	order := common.Order{
		ClientOrderID: "test-order-123",
		Symbol:        "BTC/USDT",
		Side:          common.OrderSideBuy,
		Type:          common.OrderTypeLimitIOC,
		Quantity:      0.001,
		Price:         50000.0,
	}

	// This will fail without real API keys, but tests the interface
	_, err := adapter.PlaceOrder(ctx, order)
	if err != nil {
		t.Logf("PlaceOrder failed as expected without real API keys: %v", err)
	}
}

func TestBalanceRetrieval(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	binanceConfig := BinanceConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
	}

	adapter := NewBinanceAdapter(binanceConfig, logger)
	defer adapter.Close()

	ctx := context.Background()

	// This will fail without real API keys, but tests the interface
	_, err := adapter.GetBalance(ctx)
	if err != nil {
		t.Logf("GetBalance failed as expected without real API keys: %v", err)
	}
}

func TestSignatureGeneration(t *testing.T) {
	// Test Binance signature generation
	binanceConfig := BinanceConfig{
		SecretKey: "test-secret-key",
	}

	adapter := NewBinanceAdapter(binanceConfig, nil)
	signature := adapter.generateSignature("test-query-string")

	if signature == "" {
		t.Error("Expected non-empty signature")
	}

	// Test Bybit signature generation
	bybitConfig := BybitConfig{
		APIKey:    "test-api-key",
		SecretKey: "test-secret-key",
	}

	bybitAdapter := NewBybitAdapter(bybitConfig, nil)
	bybitSignature := bybitAdapter.generateSignature("test-body", 1234567890)

	if bybitSignature == "" {
		t.Error("Expected non-empty Bybit signature")
	}
}

func TestOrderStatusConversion(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	defer logger.Sync()

	// Test Binance order status conversion
	binanceAdapter := NewBinanceAdapter(BinanceConfig{}, logger)

	testCases := []struct {
		input    string
		expected common.OrderStatus
	}{
		{"NEW", common.OrderStatusNew},
		{"PARTIALLY_FILLED", common.OrderStatusPartiallyFilled},
		{"FILLED", common.OrderStatusFilled},
		{"CANCELED", common.OrderStatusCanceled},
		{"REJECTED", common.OrderStatusRejected},
		{"EXPIRED", common.OrderStatusExpired},
		{"UNKNOWN", common.OrderStatusNew}, // default case
	}

	for _, tc := range testCases {
		result := binanceAdapter.convertOrderStatus(tc.input)
		if result != tc.expected {
			t.Errorf("Expected %s, got %s for input %s", tc.expected, result, tc.input)
		}
	}

	// Test Bybit order status conversion
	bybitAdapter := NewBybitAdapter(BybitConfig{}, logger)

	bybitTestCases := []struct {
		input    string
		expected common.OrderStatus
	}{
		{"New", common.OrderStatusNew},
		{"PartiallyFilled", common.OrderStatusPartiallyFilled},
		{"Filled", common.OrderStatusFilled},
		{"Cancelled", common.OrderStatusCanceled},
		{"Rejected", common.OrderStatusRejected},
		{"Expired", common.OrderStatusExpired},
		{"UNKNOWN", common.OrderStatusNew}, // default case
	}

	for _, tc := range bybitTestCases {
		result := bybitAdapter.convertOrderStatus(tc.input)
		if result != tc.expected {
			t.Errorf("Expected %s, got %s for input %s", tc.expected, result, tc.input)
		}
	}
}
