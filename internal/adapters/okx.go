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

// OKXAdapter implements the ExchangeAdapter interface for OKX
type OKXAdapter struct {
	config     OKXConfig
	httpClient *http.Client
	wsConn     *websocket.Conn
	wsMutex    sync.RWMutex
	logger     *zap.Logger
	connected  bool
	stopChan   chan struct{}
	wg         sync.WaitGroup
}

// OKXConfig holds OKX-specific configuration
type OKXConfig struct {
	APIKey     string `json:"apiKey"`
	SecretKey  string `json:"secretKey"`
	Passphrase string `json:"passphrase"`
	BaseURL    string `json:"baseUrl"`
	WSBaseURL  string `json:"wsBaseUrl"`
	Testnet    bool   `json:"testnet"`
}

// OKXOrderbookResponse represents OKX orderbook response
type OKXOrderbookResponse struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
	Data []struct {
		Asks [][]string `json:"asks"`
		Bids [][]string `json:"bids"`
		Ts   string     `json:"ts"`
	} `json:"data"`
}

// NewOKXAdapter creates a new OKX adapter
func NewOKXAdapter(config OKXConfig, logger *zap.Logger) *OKXAdapter {
	return &OKXAdapter{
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
func (o *OKXAdapter) GetName() common.Exchange {
	return common.ExchangeOKX
}

// SubscribeOrderbook subscribes to orderbook updates
func (o *OKXAdapter) SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", "-"))

	wsURL := o.config.WSBaseURL
	if wsURL == "" {
		wsURL = "wss://ws.okx.com:8443/ws/v5/public"
	}

	o.logger.Info("Connecting to OKX WebSocket",
		zap.String("url", wsURL),
		zap.String("symbol", symbol))

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to OKX WebSocket: %w", err)
	}

	o.wsMutex.Lock()
	o.wsConn = conn
	o.connected = true
	o.wsMutex.Unlock()

	// Subscribe to orderbook
	subscribeMsg := map[string]interface{}{
		"op": "subscribe",
		"args": []map[string]string{
			{
				"channel": "books",
				"instId":  symbol,
			},
		},
	}

	if err := conn.WriteJSON(subscribeMsg); err != nil {
		return fmt.Errorf("failed to subscribe to orderbook: %w", err)
	}

	o.wg.Add(1)
	go o.handleOrderbookMessages(ctx, ch)

	return nil
}

// handleOrderbookMessages handles incoming orderbook messages
func (o *OKXAdapter) handleOrderbookMessages(ctx context.Context, ch chan<- common.OrderbookEvent) {
	defer o.wg.Done()
	defer func() {
		o.wsMutex.Lock()
		if o.wsConn != nil {
			o.wsConn.Close()
			o.wsConn = nil
		}
		o.connected = false
		o.wsMutex.Unlock()
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-o.stopChan:
			return
		default:
			o.wsMutex.RLock()
			conn := o.wsConn
			o.wsMutex.RUnlock()

			if conn == nil {
				return
			}

			_, message, err := conn.ReadMessage()
			if err != nil {
				o.logger.Warn("WebSocket read error", zap.Error(err))
				return
			}

			var wsMsg struct {
				Arg struct {
					Channel string `json:"channel"`
					InstID  string `json:"instId"`
				} `json:"arg"`
				Action string `json:"action"`
				Data   []struct {
					Asks [][]string `json:"asks"`
					Bids [][]string `json:"bids"`
					Ts   string     `json:"ts"`
				} `json:"data"`
			}

			if err := json.Unmarshal(message, &wsMsg); err != nil {
				continue
			}

			if wsMsg.Arg.Channel == "books" && len(wsMsg.Data) > 0 {
				event := o.convertOrderbookData(wsMsg.Data[0].Bids, wsMsg.Data[0].Asks, wsMsg.Arg.InstID, wsMsg.Action == "snapshot")
				select {
				case ch <- event:
				default:
					o.logger.Warn("Orderbook channel full")
				}
			}
		}
	}
}

// GetSnapshot gets a fresh orderbook snapshot
func (o *OKXAdapter) GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error) {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", "-"))

	baseURL := o.config.BaseURL
	if baseURL == "" {
		baseURL = "https://www.okx.com"
	}

	endpoint := fmt.Sprintf("%s/api/v5/market/books?instId=%s&sz=20", baseURL, symbol)

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := o.httpClient.Do(req)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to get orderbook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return common.OrderbookSnapshot{}, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var okxResp OKXOrderbookResponse
	if err := json.NewDecoder(resp.Body).Decode(&okxResp); err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to decode response: %w", err)
	}

	if okxResp.Code != "0" {
		return common.OrderbookSnapshot{}, fmt.Errorf("OKX API error: %s - %s", okxResp.Code, okxResp.Msg)
	}

	if len(okxResp.Data) == 0 {
		return common.OrderbookSnapshot{}, fmt.Errorf("no orderbook data")
	}

	symbolFormatted := strings.ReplaceAll(symbol, "-", "/")

	bids := make([]common.PriceLevel, 0, len(okxResp.Data[0].Bids))
	for _, bid := range okxResp.Data[0].Bids {
		if len(bid) >= 2 {
			price, _ := strconv.ParseFloat(bid[0], 64)
			qty, _ := strconv.ParseFloat(bid[1], 64)
			bids = append(bids, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	asks := make([]common.PriceLevel, 0, len(okxResp.Data[0].Asks))
	for _, ask := range okxResp.Data[0].Asks {
		if len(ask) >= 2 {
			price, _ := strconv.ParseFloat(ask[0], 64)
			qty, _ := strconv.ParseFloat(ask[1], 64)
			asks = append(asks, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	return common.OrderbookSnapshot{
		Exchange:   common.ExchangeOKX,
		Symbol:     symbolFormatted,
		Bids:       bids,
		Asks:       asks,
		Timestamp:  time.Now(),
		SourceTime: time.Now(),
	}, nil
}

// convertOrderbookData converts OKX orderbook data to internal format
func (o *OKXAdapter) convertOrderbookData(bidsData, asksData [][]string, instID string, isSnapshot bool) common.OrderbookEvent {
	symbol := strings.ReplaceAll(instID, "-", "/")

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
		Exchange:   common.ExchangeOKX,
		Symbol:     symbol,
		Bids:       bids,
		Asks:       asks,
		Timestamp:  time.Now(),
		SourceTime: time.Now(),
		IsSnapshot: isSnapshot,
	}
}

// PlaceOrder places an order on OKX
func (o *OKXAdapter) PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error) {
	return common.OrderResponse{}, fmt.Errorf("OKX order placement not implemented yet")
}

// CancelOrder cancels an order
func (o *OKXAdapter) CancelOrder(ctx context.Context, orderID string) error {
	return fmt.Errorf("OKX order cancellation not implemented yet")
}

// GetBalance gets account balances
func (o *OKXAdapter) GetBalance(ctx context.Context) (map[string]common.Balance, error) {
	return nil, fmt.Errorf("OKX balance retrieval not implemented yet")
}

// SubscribeUserStream subscribes to user stream events
func (o *OKXAdapter) SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error {
	return fmt.Errorf("OKX user stream not implemented yet")
}

// GetOrderStatus gets the status of a specific order
func (o *OKXAdapter) GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error) {
	return common.OrderResponse{}, fmt.Errorf("OKX order status not implemented yet")
}

// GetOpenOrders gets all open orders for a symbol
func (o *OKXAdapter) GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error) {
	return nil, fmt.Errorf("OKX open orders not implemented yet")
}

// IsConnected checks if the adapter is connected
func (o *OKXAdapter) IsConnected() bool {
	o.wsMutex.RLock()
	defer o.wsMutex.RUnlock()
	return o.connected && o.wsConn != nil
}

// Close closes the adapter
func (o *OKXAdapter) Close() error {
	close(o.stopChan)

	o.wsMutex.Lock()
	if o.wsConn != nil {
		o.wsConn.Close()
		o.wsConn = nil
	}
	o.connected = false
	o.wsMutex.Unlock()

	o.wg.Wait()
	return nil
}

// generateSignature generates signature for OKX API
func (o *OKXAdapter) generateSignature(timestamp, method, requestPath, body string) string {
	message := timestamp + method + requestPath + body
	h := hmac.New(sha256.New, []byte(o.config.SecretKey))
	h.Write([]byte(message))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}
