package adapters

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

// BitgetAdapter implements the ExchangeAdapter interface for Bitget
type BitgetAdapter struct {
	config     BitgetConfig
	httpClient *http.Client
	wsConn     *websocket.Conn
	wsMutex    sync.RWMutex
	logger     *zap.Logger
	connected  bool
	stopChan   chan struct{}
	wg         sync.WaitGroup
}

// BitgetConfig holds Bitget-specific configuration
type BitgetConfig struct {
	APIKey     string `json:"apiKey"`
	SecretKey  string `json:"secretKey"`
	Passphrase string `json:"passphrase"`
	BaseURL    string `json:"baseUrl"`
	WSBaseURL  string `json:"wsBaseUrl"`
	Testnet    bool   `json:"testnet"`
}

// BitgetOrderbookResponse represents Bitget orderbook response
type BitgetOrderbookResponse struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Asks [][]string `json:"asks"`
		Bids [][]string `json:"bids"`
		Ts   string     `json:"ts"`
	} `json:"data"`
}

// NewBitgetAdapter creates a new Bitget adapter
func NewBitgetAdapter(config BitgetConfig, logger *zap.Logger) *BitgetAdapter {
	return &BitgetAdapter{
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
func (b *BitgetAdapter) GetName() common.Exchange {
	return common.ExchangeBitget
}

// SubscribeOrderbook subscribes to orderbook updates
func (b *BitgetAdapter) SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", ""))

	wsURL := b.config.WSBaseURL
	if wsURL == "" {
		wsURL = "wss://ws.bitget.com/v2/ws/public"
	}

	b.logger.Info("Connecting to Bitget WebSocket",
		zap.String("url", wsURL),
		zap.String("symbol", symbol))

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to Bitget WebSocket: %w", err)
	}

	b.wsMutex.Lock()
	b.wsConn = conn
	b.connected = true
	b.wsMutex.Unlock()

	// Subscribe to orderbook
	subscribeMsg := map[string]interface{}{
		"op": "subscribe",
		"args": []map[string]string{
			{
				"instType": "SPOT",
				"channel":  "books",
				"instId":   symbol + "USDT",
			},
		},
	}

	if err := conn.WriteJSON(subscribeMsg); err != nil {
		return fmt.Errorf("failed to subscribe to orderbook: %w", err)
	}

	b.wg.Add(1)
	go b.handleOrderbookMessages(ctx, ch)

	return nil
}

// handleOrderbookMessages handles incoming orderbook messages
func (b *BitgetAdapter) handleOrderbookMessages(ctx context.Context, ch chan<- common.OrderbookEvent) {
	defer b.wg.Done()
	defer func() {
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
				b.logger.Warn("WebSocket read error", zap.Error(err))
				return
			}

			var wsMsg struct {
				Action string `json:"action"`
				Arg    struct {
					InstType string `json:"instType"`
					Channel  string `json:"channel"`
					InstID   string `json:"instId"`
				} `json:"arg"`
				Data []struct {
					Asks [][]string `json:"asks"`
					Bids [][]string `json:"bids"`
					Ts   string     `json:"ts"`
				} `json:"data"`
			}

			if err := json.Unmarshal(message, &wsMsg); err != nil {
				continue
			}

			if wsMsg.Arg.Channel == "books" && len(wsMsg.Data) > 0 {
				event := b.convertOrderbookData(wsMsg.Data[0].Bids, wsMsg.Data[0].Asks, wsMsg.Arg.InstID, wsMsg.Action == "snapshot")
				select {
				case ch <- event:
				default:
					b.logger.Warn("Orderbook channel full")
				}
			}
		}
	}
}

// GetSnapshot gets a fresh orderbook snapshot
func (b *BitgetAdapter) GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error) {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", ""))

	baseURL := b.config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.bitget.com"
	}

	endpoint := fmt.Sprintf("%s/api/v2/spot/market/orderbook?symbol=%sUSDT&type=step0&limit=20", baseURL, symbol)

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to get orderbook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return common.OrderbookSnapshot{}, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var bitgetResp BitgetOrderbookResponse
	if err := json.NewDecoder(resp.Body).Decode(&bitgetResp); err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to decode response: %w", err)
	}

	if bitgetResp.Code != "00000" {
		return common.OrderbookSnapshot{}, fmt.Errorf("Bitget API error: %s - %s", bitgetResp.Code, bitgetResp.Msg)
	}

	// Convert symbol back to standard format
	symbolFormatted := symbol[:len(symbol)-4] + "/" + symbol[len(symbol)-4:]
	if strings.HasSuffix(symbol, "USDT") {
		symbolFormatted = symbol[:len(symbol)-4] + "/USDT"
	}

	bids := make([]common.PriceLevel, 0, len(bitgetResp.Data.Bids))
	for _, bid := range bitgetResp.Data.Bids {
		if len(bid) >= 2 {
			price, _ := strconv.ParseFloat(bid[0], 64)
			qty, _ := strconv.ParseFloat(bid[1], 64)
			bids = append(bids, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	asks := make([]common.PriceLevel, 0, len(bitgetResp.Data.Asks))
	for _, ask := range bitgetResp.Data.Asks {
		if len(ask) >= 2 {
			price, _ := strconv.ParseFloat(ask[0], 64)
			qty, _ := strconv.ParseFloat(ask[1], 64)
			asks = append(asks, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	return common.OrderbookSnapshot{
		Exchange:   common.ExchangeBitget,
		Symbol:     symbolFormatted,
		Bids:       bids,
		Asks:       asks,
		Timestamp:  time.Now(),
		SourceTime: time.Now(),
	}, nil
}

// convertOrderbookData converts Bitget orderbook data to internal format
func (b *BitgetAdapter) convertOrderbookData(bidsData, asksData [][]string, instID string, isSnapshot bool) common.OrderbookEvent {
	// Convert instID (e.g., "BTCUSDT") to standard format (e.g., "BTC/USDT")
	symbol := instID
	if strings.HasSuffix(instID, "USDT") {
		symbol = instID[:len(instID)-4] + "/USDT"
	}

	bids := make([]common.PriceLevel, 0, len(bidsData))
	for _, bid := range bidsData {
		if len(bid) >= 2 {
			price, _ := strconv.ParseFloat(bid[0], 64)
			qty, _ := strconv.ParseFloat(bid[1], 64)
			bids = append(bids, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	asks := make([]common.PriceLevel, 0, len(asksData))
	for _, ask := range asksData {
		if len(ask) >= 2 {
			price, _ := strconv.ParseFloat(ask[0], 64)
			qty, _ := strconv.ParseFloat(ask[1], 64)
			asks = append(asks, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	return common.OrderbookEvent{
		Exchange:   common.ExchangeBitget,
		Symbol:     symbol,
		Bids:       bids,
		Asks:       asks,
		Timestamp:  time.Now(),
		SourceTime: time.Now(),
		IsSnapshot: isSnapshot,
	}
}

// PlaceOrder places an order on Bitget
func (b *BitgetAdapter) PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error) {
	return common.OrderResponse{}, fmt.Errorf("Bitget order placement not implemented yet")
}

// CancelOrder cancels an order
func (b *BitgetAdapter) CancelOrder(ctx context.Context, orderID string) error {
	return fmt.Errorf("Bitget order cancellation not implemented yet")
}

// GetBalance gets account balances
func (b *BitgetAdapter) GetBalance(ctx context.Context) (map[string]common.Balance, error) {
	return nil, fmt.Errorf("Bitget balance retrieval not implemented yet")
}

// SubscribeUserStream subscribes to user stream events
func (b *BitgetAdapter) SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error {
	return fmt.Errorf("Bitget user stream not implemented yet")
}

// GetOrderStatus gets the status of a specific order
func (b *BitgetAdapter) GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error) {
	return common.OrderResponse{}, fmt.Errorf("Bitget order status not implemented yet")
}

// GetOpenOrders gets all open orders for a symbol
func (b *BitgetAdapter) GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error) {
	return nil, fmt.Errorf("Bitget open orders not implemented yet")
}

// IsConnected checks if the adapter is connected
func (b *BitgetAdapter) IsConnected() bool {
	b.wsMutex.RLock()
	defer b.wsMutex.RUnlock()
	return b.connected && b.wsConn != nil
}

// Close closes the adapter
func (b *BitgetAdapter) Close() error {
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

// generateSignature generates signature for Bitget API
func (b *BitgetAdapter) generateSignature(timestamp, method, requestPath, body string) string {
	message := timestamp + method + requestPath + body
	h := hmac.New(sha256.New, []byte(b.config.SecretKey))
	h.Write([]byte(message))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}
