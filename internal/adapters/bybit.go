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

// BybitAdapter implements the ExchangeAdapter interface for Bybit
type BybitAdapter struct {
	config     BybitConfig
	httpClient *http.Client
	wsConn     *websocket.Conn
	wsMutex    sync.RWMutex
	logger     *zap.Logger
	connected  bool
	stopChan   chan struct{}
	wg         sync.WaitGroup
}

// BybitOrderbookResponse represents Bybit orderbook response
type BybitOrderbookResponse struct {
	RetCode int `json:"retCode"`
	Result  struct {
		S  string     `json:"s"`  // symbol
		B  [][]string `json:"b"`  // bids
		A  [][]string `json:"a"`  // asks
		TS int64      `json:"ts"` // timestamp
		U  int64      `json:"u"`  // update id
	} `json:"result"`
}

// BybitOrderResponse represents Bybit order response
type BybitOrderResponse struct {
	RetCode int `json:"retCode"`
	Result  struct {
		OrderID            string `json:"orderId"`
		OrderLinkID        string `json:"orderLinkId"`
		Symbol             string `json:"symbol"`
		OrderType          string `json:"orderType"`
		Side               string `json:"side"`
		Qty                string `json:"qty"`
		Price              string `json:"price"`
		AvgPrice           string `json:"avgPrice"`
		TimeInForce        string `json:"timeInForce"`
		OrderStatus        string `json:"orderStatus"`
		LastPriceOnCreated string `json:"lastPriceOnCreated"`
		ReduceOnly         bool   `json:"reduceOnly"`
		CloseOnTrigger     bool   `json:"closeOnTrigger"`
		CreatedTime        string `json:"createdTime"`
		UpdatedTime        string `json:"updatedTime"`
	} `json:"result"`
}

// BybitBalanceResponse represents Bybit balance response
type BybitBalanceResponse struct {
	RetCode int `json:"retCode"`
	Result  struct {
		List []struct {
			TotalBalance        string `json:"totalBalance"`
			Coin                string `json:"coin"`
			AvailableToWithdraw string `json:"availableToWithdraw"`
			TransferBalance     string `json:"transferBalance"`
		} `json:"list"`
	} `json:"result"`
}

// BybitWSMessage represents WebSocket message from Bybit
type BybitWSMessage struct {
	Topic string          `json:"topic"`
	Type  string          `json:"type"`
	Data  json.RawMessage `json:"data"`
	TS    int64           `json:"ts"`
}

// BybitOrderbookWSData represents orderbook WebSocket data
type BybitOrderbookWSData struct {
	S  string     `json:"s"`  // symbol
	B  [][]string `json:"b"`  // bids
	A  [][]string `json:"a"`  // asks
	TS int64      `json:"ts"` // timestamp
	U  int64      `json:"u"`  // update id
}

// NewBybitAdapter creates a new Bybit adapter
func NewBybitAdapter(config BybitConfig, logger *zap.Logger) *BybitAdapter {
	return &BybitAdapter{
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
func (b *BybitAdapter) GetName() common.Exchange {
	return common.ExchangeBybit
}

// SubscribeOrderbook subscribes to orderbook updates
func (b *BybitAdapter) SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", ""))
	topic := fmt.Sprintf("orderbook.20.%s", symbol)

	wsURL := b.config.WSBaseURL

	b.logger.Info("Connecting to Bybit WebSocket",
		zap.String("url", wsURL),
		zap.String("symbol", symbol),
		zap.String("topic", topic))

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to Bybit WebSocket: %w", err)
	}

	b.wsMutex.Lock()
	b.wsConn = conn
	b.connected = true
	b.wsMutex.Unlock()

	// Subscribe to orderbook topic
	subscribeMsg := map[string]interface{}{
		"op":   "subscribe",
		"args": []string{topic},
	}

	if err := conn.WriteJSON(subscribeMsg); err != nil {
		return fmt.Errorf("failed to subscribe to orderbook: %w", err)
	}

	b.wg.Add(1)
	go b.handleOrderbookMessages(ctx, ch)

	return nil
}

// handleOrderbookMessages handles incoming orderbook messages
func (b *BybitAdapter) handleOrderbookMessages(ctx context.Context, ch chan<- common.OrderbookEvent) {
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

			_, message, err := conn.ReadMessage()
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

			var wsMsg BybitWSMessage
			if err := json.Unmarshal(message, &wsMsg); err != nil {
				b.logger.Error("Failed to unmarshal WebSocket message", zap.Error(err))
				continue
			}

			// Only process orderbook data
			if wsMsg.Type == "snapshot" || wsMsg.Type == "delta" {
				var orderbookData BybitOrderbookWSData
				if err := json.Unmarshal(wsMsg.Data, &orderbookData); err != nil {
					b.logger.Error("Failed to unmarshal orderbook data", zap.Error(err))
					continue
				}

				// Convert to internal format
				event := b.convertOrderbookData(orderbookData, wsMsg.Type == "snapshot")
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
}

// convertOrderbookData converts Bybit orderbook data to internal format
func (b *BybitAdapter) convertOrderbookData(data BybitOrderbookWSData, isSnapshot bool) common.OrderbookEvent {
	symbol := strings.ToUpper(data.S[:3]) + "/" + strings.ToUpper(data.S[3:])

	bids := make([]common.PriceLevel, 0, len(data.B))
	for _, bid := range data.B {
		if len(bid) >= 2 {
			price, _ := strconv.ParseFloat(bid[0], 64)
			qty, _ := strconv.ParseFloat(bid[1], 64)
			bids = append(bids, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	asks := make([]common.PriceLevel, 0, len(data.A))
	for _, ask := range data.A {
		if len(ask) >= 2 {
			price, _ := strconv.ParseFloat(ask[0], 64)
			qty, _ := strconv.ParseFloat(ask[1], 64)
			asks = append(asks, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	return common.OrderbookEvent{
		Exchange:     common.ExchangeBybit,
		Symbol:       symbol,
		Bids:         bids,
		Asks:         asks,
		LastUpdateID: data.U,
		Timestamp:    time.Now(),
		SourceTime:   time.Unix(data.TS/1000, (data.TS%1000)*1000000),
		IsSnapshot:   isSnapshot,
	}
}

// GetSnapshot gets a fresh orderbook snapshot
func (b *BybitAdapter) GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error) {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", ""))
	endpoint := fmt.Sprintf("%s/v5/market/orderbook", b.config.BaseURL)

	params := url.Values{}
	params.Set("category", "spot")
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

	var bybitResp BybitOrderbookResponse
	if err := json.NewDecoder(resp.Body).Decode(&bybitResp); err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to decode response: %w", err)
	}

	if bybitResp.RetCode != 0 {
		return common.OrderbookSnapshot{}, fmt.Errorf("Bybit API error: %d", bybitResp.RetCode)
	}

	// Convert to internal format
	symbolFormatted := strings.ToUpper(bybitResp.Result.S[:3]) + "/" + strings.ToUpper(bybitResp.Result.S[3:])

	bids := make([]common.PriceLevel, 0, len(bybitResp.Result.B))
	for _, bid := range bybitResp.Result.B {
		if len(bid) >= 2 {
			price, _ := strconv.ParseFloat(bid[0], 64)
			qty, _ := strconv.ParseFloat(bid[1], 64)
			bids = append(bids, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	asks := make([]common.PriceLevel, 0, len(bybitResp.Result.A))
	for _, ask := range bybitResp.Result.A {
		if len(ask) >= 2 {
			price, _ := strconv.ParseFloat(ask[0], 64)
			qty, _ := strconv.ParseFloat(ask[1], 64)
			asks = append(asks, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	return common.OrderbookSnapshot{
		Exchange:     common.ExchangeBybit,
		Symbol:       symbolFormatted,
		Bids:         bids,
		Asks:         asks,
		LastUpdateID: bybitResp.Result.U,
		Timestamp:    time.Now(),
		SourceTime:   time.Unix(bybitResp.Result.TS/1000, (bybitResp.Result.TS%1000)*1000000),
	}, nil
}

// PlaceOrder places an order on Bybit
func (b *BybitAdapter) PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error) {
	endpoint := fmt.Sprintf("%s/v5/order/create", b.config.BaseURL)

	params := map[string]interface{}{
		"category":    "spot",
		"symbol":      strings.ToUpper(strings.ReplaceAll(order.Symbol, "/", "")),
		"side":        string(order.Side),
		"orderType":   string(order.Type),
		"qty":         fmt.Sprintf("%.8f", order.Quantity),
		"orderLinkId": order.ClientOrderID,
	}

	if order.Type == common.OrderTypeLimit || order.Type == common.OrderTypeLimitIOC {
		params["price"] = fmt.Sprintf("%.8f", order.Price)
		params["timeInForce"] = "IOC"
	}

	// Add signature
	timestamp := time.Now().UnixMilli()
	params["timestamp"] = timestamp

	reqBody, err := json.Marshal(params)
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to marshal request: %w", err)
	}

	signature := b.generateSignature(string(reqBody), timestamp)

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(string(reqBody)))
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-BAPI-API-KEY", b.config.APIKey)
	req.Header.Set("X-BAPI-SIGN", signature)
	req.Header.Set("X-BAPI-SIGN-TYPE", "2")
	req.Header.Set("X-BAPI-TIMESTAMP", fmt.Sprintf("%d", timestamp))

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to place order: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return common.OrderResponse{}, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var bybitResp BybitOrderResponse
	if err := json.NewDecoder(resp.Body).Decode(&bybitResp); err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to decode response: %w", err)
	}

	if bybitResp.RetCode != 0 {
		return common.OrderResponse{}, fmt.Errorf("Bybit API error: %d", bybitResp.RetCode)
	}

	return b.convertOrderResponse(bybitResp), nil
}

// CancelOrder cancels an order
func (b *BybitAdapter) CancelOrder(ctx context.Context, orderID string) error {
	endpoint := fmt.Sprintf("%s/v5/order/cancel", b.config.BaseURL)

	params := map[string]interface{}{
		"category": "spot",
		"orderId":  orderID,
	}

	// Add signature
	timestamp := time.Now().UnixMilli()
	params["timestamp"] = timestamp

	reqBody, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	signature := b.generateSignature(string(reqBody), timestamp)

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(string(reqBody)))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-BAPI-API-KEY", b.config.APIKey)
	req.Header.Set("X-BAPI-SIGN", signature)
	req.Header.Set("X-BAPI-SIGN-TYPE", "2")
	req.Header.Set("X-BAPI-TIMESTAMP", fmt.Sprintf("%d", timestamp))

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
func (b *BybitAdapter) GetBalance(ctx context.Context) (map[string]common.Balance, error) {
	endpoint := fmt.Sprintf("%s/v5/account/wallet-balance", b.config.BaseURL)

	timestamp := time.Now().UnixMilli()

	// Build query parameters
	params := url.Values{}
	params.Set("accountType", "UNIFIED")

	// Generate signature for GET request (timestamp + apiKey + recv_window + queryString)
	recvWindow := "5000"
	paramStr := fmt.Sprintf("%d%s%s%s", timestamp, b.config.APIKey, recvWindow, params.Encode())
	h := hmac.New(sha256.New, []byte(b.config.SecretKey))
	h.Write([]byte(paramStr))
	signature := hex.EncodeToString(h.Sum(nil))

	reqURL := fmt.Sprintf("%s?%s", endpoint, params.Encode())

	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("X-BAPI-API-KEY", b.config.APIKey)
	req.Header.Set("X-BAPI-SIGN", signature)
	req.Header.Set("X-BAPI-SIGN-TYPE", "2")
	req.Header.Set("X-BAPI-TIMESTAMP", fmt.Sprintf("%d", timestamp))
	req.Header.Set("X-BAPI-RECV-WINDOW", recvWindow)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get balance: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var balanceResp BybitBalanceResponse
	if err := json.NewDecoder(resp.Body).Decode(&balanceResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if balanceResp.RetCode != 0 {
		return nil, fmt.Errorf("Bybit API error: %d", balanceResp.RetCode)
	}

	balances := make(map[string]common.Balance)
	for _, balance := range balanceResp.Result.List {
		total, _ := strconv.ParseFloat(balance.TotalBalance, 64)
		available, _ := strconv.ParseFloat(balance.AvailableToWithdraw, 64)
		locked := total - available

		balances[balance.Coin] = common.Balance{
			Asset:     balance.Coin,
			Available: available,
			Locked:    locked,
			Total:     total,
		}
	}

	return balances, nil
}

// SubscribeUserStream subscribes to user stream events
func (b *BybitAdapter) SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error {
	// Bybit uses private channel for user stream
	wsURL := "wss://stream.bybit.com/v5/private"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to user stream: %w", err)
	}

	// Authenticate with API key
	timestamp := time.Now().UnixMilli()
	authMsg := map[string]interface{}{
		"op":   "auth",
		"args": []string{b.config.APIKey, b.generateSignature("", timestamp), fmt.Sprintf("%d", timestamp)},
	}

	if err := conn.WriteJSON(authMsg); err != nil {
		return fmt.Errorf("failed to authenticate: %w", err)
	}

	// Subscribe to order updates
	subscribeMsg := map[string]interface{}{
		"op":   "subscribe",
		"args": []string{"order"},
	}

	if err := conn.WriteJSON(subscribeMsg); err != nil {
		return fmt.Errorf("failed to subscribe to order updates: %w", err)
	}

	b.wg.Add(1)
	go b.handleUserStreamMessages(ctx, ch)

	return nil
}

// handleUserStreamMessages handles user stream messages
func (b *BybitAdapter) handleUserStreamMessages(ctx context.Context, ch chan<- common.UserEvent) {
	defer b.wg.Done()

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

			_, message, err := conn.ReadMessage()
			if err != nil {
				b.logger.Error("Failed to read user stream message", zap.Error(err))
				return
			}

			var wsMsg BybitWSMessage
			if err := json.Unmarshal(message, &wsMsg); err != nil {
				b.logger.Error("Failed to unmarshal user stream message", zap.Error(err))
				continue
			}

			// Process order updates
			if wsMsg.Topic == "order" {
				// Convert to internal format and send to channel
				// Implementation depends on Bybit's order update format
			}
		}
	}
}

// GetOrderStatus gets the status of a specific order
func (b *BybitAdapter) GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error) {
	endpoint := fmt.Sprintf("%s/v5/order/realtime", b.config.BaseURL)

	params := map[string]interface{}{
		"category": "spot",
		"orderId":  orderID,
	}

	// Add signature
	timestamp := time.Now().UnixMilli()
	params["timestamp"] = timestamp

	reqBody, err := json.Marshal(params)
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to marshal request: %w", err)
	}

	signature := b.generateSignature(string(reqBody), timestamp)

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, strings.NewReader(string(reqBody)))
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-BAPI-API-KEY", b.config.APIKey)
	req.Header.Set("X-BAPI-SIGN", signature)
	req.Header.Set("X-BAPI-SIGN-TYPE", "2")
	req.Header.Set("X-BAPI-TIMESTAMP", fmt.Sprintf("%d", timestamp))

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to get order status: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return common.OrderResponse{}, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var bybitResp BybitOrderResponse
	if err := json.NewDecoder(resp.Body).Decode(&bybitResp); err != nil {
		return common.OrderResponse{}, fmt.Errorf("failed to decode response: %w", err)
	}

	if bybitResp.RetCode != 0 {
		return common.OrderResponse{}, fmt.Errorf("Bybit API error: %d", bybitResp.RetCode)
	}

	return b.convertOrderResponse(bybitResp), nil
}

// GetOpenOrders gets all open orders for a symbol
func (b *BybitAdapter) GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error) {
	endpoint := fmt.Sprintf("%s/v5/order/realtime", b.config.BaseURL)

	params := map[string]interface{}{
		"category": "spot",
	}

	if symbol != "" {
		params["symbol"] = strings.ToUpper(strings.ReplaceAll(symbol, "/", ""))
	}

	// Add signature
	timestamp := time.Now().UnixMilli()
	params["timestamp"] = timestamp

	reqBody, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	signature := b.generateSignature(string(reqBody), timestamp)

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, strings.NewReader(string(reqBody)))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-BAPI-API-KEY", b.config.APIKey)
	req.Header.Set("X-BAPI-SIGN", signature)
	req.Header.Set("X-BAPI-SIGN-TYPE", "2")
	req.Header.Set("X-BAPI-TIMESTAMP", fmt.Sprintf("%d", timestamp))

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get open orders: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var response struct {
		RetCode int `json:"retCode"`
		Result  struct {
			List []BybitOrderResponse `json:"list"`
		} `json:"result"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if response.RetCode != 0 {
		return nil, fmt.Errorf("Bybit API error: %d", response.RetCode)
	}

	orders := make([]common.OrderResponse, 0, len(response.Result.List))
	for _, order := range response.Result.List {
		orders = append(orders, b.convertOrderResponse(order))
	}

	return orders, nil
}

// IsConnected checks if the adapter is connected
func (b *BybitAdapter) IsConnected() bool {
	b.wsMutex.RLock()
	defer b.wsMutex.RUnlock()
	return b.connected && b.wsConn != nil
}

// Close closes the adapter
func (b *BybitAdapter) Close() error {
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

// generateSignature generates HMAC signature for Bybit API
func (b *BybitAdapter) generateSignature(body string, timestamp int64) string {
	message := fmt.Sprintf("%d%s%s", timestamp, b.config.APIKey, body)
	h := hmac.New(sha256.New, []byte(b.config.SecretKey))
	h.Write([]byte(message))
	return hex.EncodeToString(h.Sum(nil))
}

// convertOrderResponse converts Bybit order response to internal format
func (b *BybitAdapter) convertOrderResponse(resp BybitOrderResponse) common.OrderResponse {
	price, _ := strconv.ParseFloat(resp.Result.Price, 64)
	qty, _ := strconv.ParseFloat(resp.Result.Qty, 64)

	symbol := strings.ToUpper(resp.Result.Symbol[:3]) + "/" + strings.ToUpper(resp.Result.Symbol[3:])

	return common.OrderResponse{
		OrderID:       resp.Result.OrderID,
		ClientOrderID: resp.Result.OrderLinkID,
		Symbol:        symbol,
		Side:          common.OrderSide(resp.Result.Side),
		Type:          common.OrderType(resp.Result.OrderType),
		Quantity:      qty,
		Price:         price,
		Status:        b.convertOrderStatus(resp.Result.OrderStatus),
		Timestamp:     time.Unix(0, 0), // Bybit doesn't provide timestamp in this response
	}
}

// convertOrderStatus converts Bybit order status to internal format
func (b *BybitAdapter) convertOrderStatus(status string) common.OrderStatus {
	switch status {
	case "New":
		return common.OrderStatusNew
	case "PartiallyFilled":
		return common.OrderStatusPartiallyFilled
	case "Filled":
		return common.OrderStatusFilled
	case "Cancelled":
		return common.OrderStatusCanceled
	case "Rejected":
		return common.OrderStatusRejected
	case "Expired":
		return common.OrderStatusExpired
	default:
		return common.OrderStatusNew
	}
}
