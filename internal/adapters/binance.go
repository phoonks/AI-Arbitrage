package adapters

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

// BinanceAdapter implements the ExchangeAdapter interface for Binance
type BinanceAdapter struct {
	config     BinanceConfig
	httpClient *http.Client
	wsConn     *websocket.Conn
	wsMutex    sync.RWMutex
	logger     *zap.Logger
	connected  bool
	stopChan   chan struct{}
	wg         sync.WaitGroup
}

// BinanceOrderbookResponse represents Binance orderbook response
type BinanceOrderbookResponse struct {
	LastUpdateID int64      `json:"lastUpdateId"`
	Bids         [][]string `json:"bids"`
	Asks         [][]string `json:"asks"`
}

// BinanceOrderResponse represents Binance order response
type BinanceOrderResponse struct {
	Symbol        string `json:"symbol"`
	OrderID       int64  `json:"orderId"`
	ClientOrderID string `json:"clientOrderId"`
	Price         string `json:"price"`
	OrigQty       string `json:"origQty"`
	ExecutedQty   string `json:"executedQty"`
	Status        string `json:"status"`
	TimeInForce   string `json:"timeInForce"`
	Type          string `json:"type"`
	Side          string `json:"side"`
	Time          int64  `json:"time"`
}

// BinanceBalanceResponse represents Binance balance response
type BinanceBalanceResponse struct {
	Asset  string `json:"asset"`
	Free   string `json:"free"`
	Locked string `json:"locked"`
}

// BinanceAccountResponse represents Binance account response
type BinanceAccountResponse struct {
	Balances []BinanceBalanceResponse `json:"balances"`
}

// BinanceWSMessage represents WebSocket message from Binance
type BinanceWSMessage struct {
	Stream string          `json:"stream"`
	Data   json.RawMessage `json:"data"`
}

// BinanceOrderbookWSData represents orderbook WebSocket data
type BinanceOrderbookWSData struct {
	EventType   string     `json:"e"`
	EventTime   int64      `json:"E"`
	Symbol      string     `json:"s"`
	FirstUpdate int64      `json:"U"`
	LastUpdate  int64      `json:"u"`
	Bids        [][]string `json:"b"`
	Asks        [][]string `json:"a"`
}

// NewBinanceAdapter creates a new Binance adapter
func NewBinanceAdapter(config BinanceConfig, logger *zap.Logger) *BinanceAdapter {
	return &BinanceAdapter{
		config: config,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger:    logger,
		stopChan:  make(chan struct{}),
		connected: false,
	}
}

// GetName returns the exchange name
func (b *BinanceAdapter) GetName() common.Exchange {
	return common.ExchangeBinance
}

// SubscribeOrderbook subscribes to orderbook updates
func (b *BinanceAdapter) SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error {
	symbol = strings.ToLower(strings.ReplaceAll(symbol, "/", ""))
	streamName := fmt.Sprintf("%s@depth20@100ms", symbol)

	wsURL := fmt.Sprintf("%s/%s", b.config.WSBaseURL, streamName)

	b.logger.Info("Connecting to Binance WebSocket",
		zap.String("url", wsURL),
		zap.String("symbol", symbol))

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to Binance WebSocket: %w", err)
	}

	b.wsMutex.Lock()
	b.wsConn = conn
	b.connected = true
	b.wsMutex.Unlock()

	b.wg.Add(1)
	go b.handleOrderbookMessages(ctx, ch)

	return nil
}

// handleOrderbookMessages handles incoming orderbook messages
func (b *BinanceAdapter) handleOrderbookMessages(ctx context.Context, ch chan<- common.OrderbookEvent) {
	defer b.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			b.logger.Error("Recovered from panic in handleOrderbookMessages", zap.Any("panic", r))
		}
		b.wsMutex.Lock()
		if b.wsConn != nil {
			b.wsConn.Close()
			b.wsConn = nil
		}
		b.connected = false
		b.wsMutex.Unlock()
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-b.stopChan:
			return
		default:
			b.wsMutex.RLock()
			conn := b.wsConn
			b.wsMutex.RUnlock()

			if conn == nil {
				return
			}

			messageType, message, err := conn.ReadMessage()
			if err != nil {
				// Check if it's a normal close or context cancellation
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					b.logger.Debug("WebSocket closed normally", zap.Error(err))
					return
				}
				// For other errors, log and return to allow reconnection
				b.logger.Warn("WebSocket read error, connection will reconnect", zap.Error(err))
				return
			}

			// Skip non-text frames (e.g., ping/pong/binary)
			if messageType != websocket.TextMessage {
				continue
			}

			// Skip empty frames
			if len(message) == 0 {
				b.logger.Debug("Received empty WebSocket frame; skipping")
				continue
			}

			// Try combined-stream format first: {"stream":"...","data":{...}}
			var orderbookData BinanceOrderbookWSData
			var wsMsg BinanceWSMessage
			if err := json.Unmarshal(message, &wsMsg); err == nil && len(wsMsg.Data) > 0 {
				if err := json.Unmarshal(wsMsg.Data, &orderbookData); err != nil {
					b.logger.Error("Failed to unmarshal orderbook data", zap.Error(err))
					continue
				}
			} else {
				// Fallback to single-stream format: orderbook payload directly
				if err := json.Unmarshal(message, &orderbookData); err != nil {
					b.logger.Error("Failed to unmarshal orderbook data (single-stream)",
						zap.Error(err),
						zap.Int("payloadLen", len(message)))
					continue
				}
			}

			// Validate symbol to avoid slice panic in conversion
			if len(orderbookData.Symbol) < 6 {
				b.logger.Debug("Ignoring WS payload with missing/short symbol", zap.String("symbol", orderbookData.Symbol))
				continue
			}

			// Convert to internal format
			event := b.convertOrderbookData(orderbookData)
			select {
			case ch <- event:
			case <-ctx.Done():
				return
			default:
				b.logger.Warn("Orderbook channel full, dropping event")
			}
		}
	}
}

// convertOrderbookData converts Binance orderbook data to internal format
func (b *BinanceAdapter) convertOrderbookData(data BinanceOrderbookWSData) common.OrderbookEvent {
	// Safely format symbol
	var symbol string
	if len(data.Symbol) >= 6 {
		symbol = strings.ToUpper(data.Symbol[:3]) + "/" + strings.ToUpper(data.Symbol[3:])
	} else if data.Symbol != "" {
		symbol = strings.ToUpper(data.Symbol)
	} else {
		symbol = "" // should be filtered by caller
	}

	bids := make([]common.PriceLevel, 0, len(data.Bids))
	for _, bid := range data.Bids {
		if len(bid) >= 2 {
			price, _ := strconv.ParseFloat(bid[0], 64)
			qty, _ := strconv.ParseFloat(bid[1], 64)
			bids = append(bids, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	asks := make([]common.PriceLevel, 0, len(data.Asks))
	for _, ask := range data.Asks {
		if len(ask) >= 2 {
			price, _ := strconv.ParseFloat(ask[0], 64)
			qty, _ := strconv.ParseFloat(ask[1], 64)
			asks = append(asks, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	return common.OrderbookEvent{
		Exchange:     common.ExchangeBinance,
		Symbol:       symbol,
		Bids:         bids,
		Asks:         asks,
		LastUpdateID: data.LastUpdate,
		Timestamp:    time.Now(),
		SourceTime:   time.Unix(data.EventTime/1000, (data.EventTime%1000)*1000000),
		IsSnapshot:   false,
	}
}

// GetSnapshot gets a fresh orderbook snapshot
func (b *BinanceAdapter) GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error) {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", ""))
	endpoint := fmt.Sprintf("%s/api/v3/depth", b.config.BaseURL)

	params := url.Values{}
	params.Set("symbol", symbol)
	params.Set("limit", "20")

	reqURL := fmt.Sprintf("%s?%s", endpoint, params.Encode())

	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to get orderbook snapshot: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return common.OrderbookSnapshot{}, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var binanceResp BinanceOrderbookResponse
	if err := json.NewDecoder(resp.Body).Decode(&binanceResp); err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to decode response: %w", err)
	}

	// Convert to internal format
	symbolFormatted := strings.ToUpper(symbol[:3]) + "/" + strings.ToUpper(symbol[3:])

	bids := make([]common.PriceLevel, 0, len(binanceResp.Bids))
	for _, bid := range binanceResp.Bids {
		if len(bid) >= 2 {
			price, _ := strconv.ParseFloat(bid[0], 64)
			qty, _ := strconv.ParseFloat(bid[1], 64)
			bids = append(bids, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	asks := make([]common.PriceLevel, 0, len(binanceResp.Asks))
	for _, ask := range binanceResp.Asks {
		if len(ask) >= 2 {
			price, _ := strconv.ParseFloat(ask[0], 64)
			qty, _ := strconv.ParseFloat(ask[1], 64)
			asks = append(asks, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	return common.OrderbookSnapshot{
		Exchange:     common.ExchangeBinance,
		Symbol:       symbolFormatted,
		Bids:         bids,
		Asks:         asks,
		LastUpdateID: binanceResp.LastUpdateID,
		Timestamp:    time.Now(),
		SourceTime:   time.Now(),
	}, nil
}

// PlaceOrder places an order on Binance
func (b *BinanceAdapter) PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error) {
	endpoint := fmt.Sprintf("%s/api/v3/order", b.config.BaseURL)

	params := url.Values{}
	params.Set("symbol", strings.ToUpper(strings.ReplaceAll(order.Symbol, "/", "")))
	params.Set("side", string(order.Side))
	params.Set("type", string(order.Type))
	params.Set("quantity", fmt.Sprintf("%.8f", order.Quantity))
	params.Set("newClientOrderId", order.ClientOrderID)

	if order.Type == common.OrderTypeLimit || order.Type == common.OrderTypeLimitIOC {
		params.Set("price", fmt.Sprintf("%.8f", order.Price))
		params.Set("timeInForce", "IOC")
	}

	// Add signature
	signature := b.generateSignature(params.Encode())
	params.Set("signature", signature)

	reqURL := fmt.Sprintf("%s?%s", endpoint, params.Encode())

	req, err := http.NewRequestWithContext(ctx, "POST", reqURL, nil)
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("X-MBX-APIKEY", b.config.APIKey)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to place order: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return common.OrderResponse{}, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var binanceResp BinanceOrderResponse
	if err := json.NewDecoder(resp.Body).Decode(&binanceResp); err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to decode response: %w", err)
	}

	return b.convertOrderResponse(binanceResp), nil
}

// CancelOrder cancels an order
func (b *BinanceAdapter) CancelOrder(ctx context.Context, orderID string) error {
	endpoint := fmt.Sprintf("%s/api/v3/order", b.config.BaseURL)

	params := url.Values{}
	params.Set("orderId", orderID)

	signature := b.generateSignature(params.Encode())
	params.Set("signature", signature)

	reqURL := fmt.Sprintf("%s?%s", endpoint, params.Encode())

	req, err := http.NewRequestWithContext(ctx, "DELETE", reqURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("X-MBX-APIKEY", b.config.APIKey)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to cancel order: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	return nil
}

// GetBalance gets account balances
func (b *BinanceAdapter) GetBalance(ctx context.Context) (map[string]common.Balance, error) {
	endpoint := fmt.Sprintf("%s/api/v3/account", b.config.BaseURL)

	params := url.Values{}
	params.Set("timestamp", fmt.Sprintf("%d", time.Now().UnixMilli()))
	signature := b.generateSignature(params.Encode())
	params.Set("signature", signature)

	reqURL := fmt.Sprintf("%s?%s", endpoint, params.Encode())

	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("X-MBX-APIKEY", b.config.APIKey)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get balance: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var accountResp BinanceAccountResponse
	if err := json.NewDecoder(resp.Body).Decode(&accountResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	balances := make(map[string]common.Balance)
	for _, balance := range accountResp.Balances {
		free, _ := strconv.ParseFloat(balance.Free, 64)
		locked, _ := strconv.ParseFloat(balance.Locked, 64)

		balances[balance.Asset] = common.Balance{
			Asset:     balance.Asset,
			Available: free,
			Locked:    locked,
			Total:     free + locked,
		}
	}

	return balances, nil
}

// SubscribeUserStream subscribes to user stream events
func (b *BinanceAdapter) SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error {
	// Get listen key first
	listenKey, err := b.getListenKey(ctx)
	if err != nil {
		return fmt.Errorf("failed to get listen key: %w", err)
	}

	wsURL := fmt.Sprintf("wss://stream.binance.com:9443/ws/%s", listenKey)

	_, _, err = websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to user stream: %w", err)
	}

	b.wg.Add(1)
	go b.handleUserStreamMessages(ctx, ch, listenKey)

	return nil
}

// getListenKey gets a listen key for user stream
func (b *BinanceAdapter) getListenKey(ctx context.Context) (string, error) {
	endpoint := fmt.Sprintf("%s/api/v3/userDataStream", b.config.BaseURL)

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("X-MBX-APIKEY", b.config.APIKey)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to get listen key: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var response struct {
		ListenKey string `json:"listenKey"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	return response.ListenKey, nil
}

// handleUserStreamMessages handles user stream messages
func (b *BinanceAdapter) handleUserStreamMessages(ctx context.Context, ch chan<- common.UserEvent, listenKey string) {
	defer b.wg.Done()

	// Keep alive timer
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-b.stopChan:
			return
		case <-ticker.C:
			// Keep listen key alive
			b.keepListenKeyAlive(ctx, listenKey)
		}
	}
}

// keepListenKeyAlive keeps the listen key alive
func (b *BinanceAdapter) keepListenKeyAlive(ctx context.Context, listenKey string) error {
	endpoint := fmt.Sprintf("%s/api/v3/userDataStream", b.config.BaseURL)

	params := url.Values{}
	params.Set("listenKey", listenKey)

	reqURL := fmt.Sprintf("%s?%s", endpoint, params.Encode())

	req, err := http.NewRequestWithContext(ctx, "PUT", reqURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("X-MBX-APIKEY", b.config.APIKey)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to keep listen key alive: %w", err)
	}
	defer resp.Body.Close()

	return nil
}

// GetOrderStatus gets the status of a specific order
func (b *BinanceAdapter) GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error) {
	endpoint := fmt.Sprintf("%s/api/v3/order", b.config.BaseURL)

	params := url.Values{}
	params.Set("orderId", orderID)

	signature := b.generateSignature(params.Encode())
	params.Set("signature", signature)

	reqURL := fmt.Sprintf("%s?%s", endpoint, params.Encode())

	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("X-MBX-APIKEY", b.config.APIKey)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to get order status: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return common.OrderResponse{}, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var binanceResp BinanceOrderResponse
	if err := json.NewDecoder(resp.Body).Decode(&binanceResp); err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to decode response: %w", err)
	}

	return b.convertOrderResponse(binanceResp), nil
}

// GetOpenOrders gets all open orders for a symbol
func (b *BinanceAdapter) GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error) {
	endpoint := fmt.Sprintf("%s/api/v3/openOrders", b.config.BaseURL)

	params := url.Values{}
	if symbol != "" {
		params.Set("symbol", strings.ToUpper(strings.ReplaceAll(symbol, "/", "")))
	}

	signature := b.generateSignature(params.Encode())
	params.Set("signature", signature)

	reqURL := fmt.Sprintf("%s?%s", endpoint, params.Encode())

	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("X-MBX-APIKEY", b.config.APIKey)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get open orders: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var binanceResp []BinanceOrderResponse
	if err := json.NewDecoder(resp.Body).Decode(&binanceResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	orders := make([]common.OrderResponse, 0, len(binanceResp))
	for _, order := range binanceResp {
		orders = append(orders, b.convertOrderResponse(order))
	}

	return orders, nil
}

// IsConnected checks if the adapter is connected
func (b *BinanceAdapter) IsConnected() bool {
	b.wsMutex.RLock()
	defer b.wsMutex.RUnlock()
	return b.connected && b.wsConn != nil
}

// Close closes the adapter
func (b *BinanceAdapter) Close() error {
	close(b.stopChan)

	b.wsMutex.Lock()
	if b.wsConn != nil {
		b.wsConn.Close()
		b.wsConn = nil
	}
	b.connected = false
	b.wsMutex.Unlock()

	b.wg.Wait()
	return nil
}

// generateSignature generates HMAC signature for Binance API
func (b *BinanceAdapter) generateSignature(queryString string) string {
	h := hmac.New(sha256.New, []byte(b.config.SecretKey))
	h.Write([]byte(queryString))
	return hex.EncodeToString(h.Sum(nil))
}

// convertOrderResponse converts Binance order response to internal format
func (b *BinanceAdapter) convertOrderResponse(resp BinanceOrderResponse) common.OrderResponse {
	price, _ := strconv.ParseFloat(resp.Price, 64)
	qty, _ := strconv.ParseFloat(resp.OrigQty, 64)
	_, _ = strconv.ParseFloat(resp.ExecutedQty, 64) // executedQty not used in current implementation

	symbol := strings.ToUpper(resp.Symbol[:3]) + "/" + strings.ToUpper(resp.Symbol[3:])

	return common.OrderResponse{
		OrderID:       fmt.Sprintf("%d", resp.OrderID),
		ClientOrderID: resp.ClientOrderID,
		Symbol:        symbol,
		Side:          common.OrderSide(resp.Side),
		Type:          common.OrderType(resp.Type),
		Quantity:      qty,
		Price:         price,
		Status:        b.convertOrderStatus(resp.Status),
		Timestamp:     time.Unix(resp.Time/1000, (resp.Time%1000)*1000000),
	}
}

// convertOrderStatus converts Binance order status to internal format
func (b *BinanceAdapter) convertOrderStatus(status string) common.OrderStatus {
	switch status {
	case "NEW":
		return common.OrderStatusNew
	case "PARTIALLY_FILLED":
		return common.OrderStatusPartiallyFilled
	case "FILLED":
		return common.OrderStatusFilled
	case "CANCELED":
		return common.OrderStatusCanceled
	case "REJECTED":
		return common.OrderStatusRejected
	case "EXPIRED":
		return common.OrderStatusExpired
	default:
		return common.OrderStatusNew
	}
}
