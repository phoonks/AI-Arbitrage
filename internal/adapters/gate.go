package adapters

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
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

// GateAdapter implements the ExchangeAdapter interface for Gate.io
type GateAdapter struct {
	config     GateConfig
	httpClient *http.Client
	wsConn     *websocket.Conn
	wsMutex    sync.RWMutex
	logger     *zap.Logger
	connected  bool
	stopChan   chan struct{}
	wg         sync.WaitGroup
}

// GateConfig holds Gate.io-specific configuration
type GateConfig struct {
	APIKey    string `json:"apiKey"`
	SecretKey string `json:"secretKey"`
	BaseURL   string `json:"baseUrl"`
	WSBaseURL string `json:"wsBaseUrl"`
	Testnet   bool   `json:"testnet"`
}

// GateOrderbookResponse represents Gate.io orderbook response
type GateOrderbookResponse struct {
	ID      int64      `json:"id"`
	Current int64      `json:"current"`
	Update  int64      `json:"update"`
	Asks    [][]string `json:"asks"`
	Bids    [][]string `json:"bids"`
}

// NewGateAdapter creates a new Gate.io adapter
func NewGateAdapter(config GateConfig, logger *zap.Logger) *GateAdapter {
	return &GateAdapter{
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
func (g *GateAdapter) GetName() common.Exchange {
	return common.ExchangeGate
}

// SubscribeOrderbook subscribes to orderbook updates
func (g *GateAdapter) SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", "_"))

	wsURL := g.config.WSBaseURL
	if wsURL == "" {
		wsURL = "wss://api.gateio.ws/ws/v4/"
	}

	g.logger.Info("Connecting to Gate.io WebSocket",
		zap.String("url", wsURL),
		zap.String("symbol", symbol))

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to Gate.io WebSocket: %w", err)
	}

	g.wsMutex.Lock()
	g.wsConn = conn
	g.connected = true
	g.wsMutex.Unlock()

	// Subscribe to orderbook
	subscribeMsg := map[string]interface{}{
		"time":    time.Now().Unix(),
		"channel": "spot.order_book",
		"event":   "subscribe",
		"payload": []string{symbol, "20", "100ms"},
	}

	if err := conn.WriteJSON(subscribeMsg); err != nil {
		return fmt.Errorf("failed to subscribe to orderbook: %w", err)
	}

	g.wg.Add(1)
	go g.handleOrderbookMessages(ctx, ch)

	return nil
}

// handleOrderbookMessages handles incoming orderbook messages
func (g *GateAdapter) handleOrderbookMessages(ctx context.Context, ch chan<- common.OrderbookEvent) {
	defer g.wg.Done()
	defer func() {
		g.wsMutex.Lock()
		if g.wsConn != nil {
			g.wsConn.Close()
			g.wsConn = nil
		}
		g.connected = false
		g.wsMutex.Unlock()
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-g.stopChan:
			return
		default:
			g.wsMutex.RLock()
			conn := g.wsConn
			g.wsMutex.RUnlock()

			if conn == nil {
				return
			}

			_, message, err := conn.ReadMessage()
			if err != nil {
				g.logger.Warn("WebSocket read error", zap.Error(err))
				return
			}

			var wsMsg struct {
				Time    int64  `json:"time"`
				Channel string `json:"channel"`
				Event   string `json:"event"`
				Result  struct {
					T string     `json:"t"` // timestamp
					S string     `json:"s"` // symbol
					U int64      `json:"u"` // update id
					B [][]string `json:"b"` // bids
					A [][]string `json:"a"` // asks
				} `json:"result"`
			}

			if err := json.Unmarshal(message, &wsMsg); err != nil {
				continue
			}

			if wsMsg.Channel == "spot.order_book" && wsMsg.Event == "update" {
				event := g.convertOrderbookData(wsMsg.Result.B, wsMsg.Result.A, wsMsg.Result.S, false)
				select {
				case ch <- event:
				default:
					g.logger.Warn("Orderbook channel full")
				}
			}
		}
	}
}

// GetSnapshot gets a fresh orderbook snapshot
func (g *GateAdapter) GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error) {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", "_"))

	baseURL := g.config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.gateio.ws"
	}

	endpoint := fmt.Sprintf("%s/api/v4/spot/order_book?currency_pair=%s&limit=20", baseURL, symbol)

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to get orderbook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return common.OrderbookSnapshot{}, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var gateResp GateOrderbookResponse
	if err := json.NewDecoder(resp.Body).Decode(&gateResp); err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to decode response: %w", err)
	}

	symbolFormatted := strings.ReplaceAll(symbol, "_", "/")

	bids := make([]common.PriceLevel, 0, len(gateResp.Bids))
	for _, bid := range gateResp.Bids {
		if len(bid) >= 2 {
			price, _ := strconv.ParseFloat(bid[0], 64)
			qty, _ := strconv.ParseFloat(bid[1], 64)
			bids = append(bids, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	asks := make([]common.PriceLevel, 0, len(gateResp.Asks))
	for _, ask := range gateResp.Asks {
		if len(ask) >= 2 {
			price, _ := strconv.ParseFloat(ask[0], 64)
			qty, _ := strconv.ParseFloat(ask[1], 64)
			asks = append(asks, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	return common.OrderbookSnapshot{
		Exchange:   common.ExchangeGate,
		Symbol:     symbolFormatted,
		Bids:       bids,
		Asks:       asks,
		Timestamp:  time.Now(),
		SourceTime: time.Now(),
	}, nil
}

// convertOrderbookData converts Gate.io orderbook data to internal format
func (g *GateAdapter) convertOrderbookData(bidsData, asksData [][]string, symbol string, isSnapshot bool) common.OrderbookEvent {
	symbolFormatted := strings.ReplaceAll(symbol, "_", "/")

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
		Exchange:   common.ExchangeGate,
		Symbol:     symbolFormatted,
		Bids:       bids,
		Asks:       asks,
		Timestamp:  time.Now(),
		SourceTime: time.Now(),
		IsSnapshot: isSnapshot,
	}
}

// PlaceOrder places an order on Gate.io
func (g *GateAdapter) PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error) {
	return common.OrderResponse{}, fmt.Errorf("Gate.io order placement not implemented yet")
}

// CancelOrder cancels an order
func (g *GateAdapter) CancelOrder(ctx context.Context, orderID string) error {
	return fmt.Errorf("Gate.io order cancellation not implemented yet")
}

// GetBalance gets account balances
func (g *GateAdapter) GetBalance(ctx context.Context) (map[string]common.Balance, error) {
	return nil, fmt.Errorf("Gate.io balance retrieval not implemented yet")
}

// SubscribeUserStream subscribes to user stream events
func (g *GateAdapter) SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error {
	return fmt.Errorf("Gate.io user stream not implemented yet")
}

// GetOrderStatus gets the status of a specific order
func (g *GateAdapter) GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error) {
	return common.OrderResponse{}, fmt.Errorf("Gate.io order status not implemented yet")
}

// GetOpenOrders gets all open orders for a symbol
func (g *GateAdapter) GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error) {
	return nil, fmt.Errorf("Gate.io open orders not implemented yet")
}

// IsConnected checks if the adapter is connected
func (g *GateAdapter) IsConnected() bool {
	g.wsMutex.RLock()
	defer g.wsMutex.RUnlock()
	return g.connected && g.wsConn != nil
}

// Close closes the adapter
func (g *GateAdapter) Close() error {
	close(g.stopChan)

	g.wsMutex.Lock()
	if g.wsConn != nil {
		g.wsConn.Close()
		g.wsConn = nil
	}
	g.connected = false
	g.wsMutex.Unlock()

	g.wg.Wait()
	return nil
}

// generateSignature generates signature for Gate.io API
func (g *GateAdapter) generateSignature(method, url, queryString, body string, timestamp int64) string {
	hashedPayload := sha512.Sum512([]byte(body))
	payloadHash := hex.EncodeToString(hashedPayload[:])

	signString := fmt.Sprintf("%s\n%s\n%s\n%s\n%d", method, url, queryString, payloadHash, timestamp)

	h := hmac.New(sha512.New, []byte(g.config.SecretKey))
	h.Write([]byte(signString))
	return hex.EncodeToString(h.Sum(nil))
}
