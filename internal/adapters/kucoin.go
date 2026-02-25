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

// KuCoinAdapter implements the ExchangeAdapter interface for KuCoin
type KuCoinAdapter struct {
	config     KuCoinConfig
	httpClient *http.Client
	wsConn     *websocket.Conn
	wsMutex    sync.RWMutex
	logger     *zap.Logger
	connected  bool
	stopChan   chan struct{}
	wg         sync.WaitGroup
}

// KuCoinConfig holds KuCoin-specific configuration
type KuCoinConfig struct {
	APIKey     string `json:"apiKey"`
	SecretKey  string `json:"secretKey"`
	Passphrase string `json:"passphrase"`
	BaseURL    string `json:"baseUrl"`
	WSBaseURL  string `json:"wsBaseUrl"`
	Testnet    bool   `json:"testnet"`
}

// KuCoinOrderbookResponse represents KuCoin orderbook response
type KuCoinOrderbookResponse struct {
	Code string `json:"code"`
	Data struct {
		Time int64      `json:"time"`
		Bids [][]string `json:"bids"`
		Asks [][]string `json:"asks"`
	} `json:"data"`
}

// NewKuCoinAdapter creates a new KuCoin adapter
func NewKuCoinAdapter(config KuCoinConfig, logger *zap.Logger) *KuCoinAdapter {
	return &KuCoinAdapter{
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
func (k *KuCoinAdapter) GetName() common.Exchange {
	return common.ExchangeKuCoin
}

// SubscribeOrderbook subscribes to orderbook updates
func (k *KuCoinAdapter) SubscribeOrderbook(ctx context.Context, symbol string, ch chan<- common.OrderbookEvent) error {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", "-"))

	// Get WebSocket token first
	wsToken, wsURL, err := k.getWebSocketToken(ctx)
	if err != nil {
		return fmt.Errorf("failed to get WebSocket token: %w", err)
	}

	connectURL := fmt.Sprintf("%s?token=%s", wsURL, wsToken)

	k.logger.Info("Connecting to KuCoin WebSocket",
		zap.String("url", connectURL),
		zap.String("symbol", symbol))

	conn, _, err := websocket.DefaultDialer.Dial(connectURL, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to KuCoin WebSocket: %w", err)
	}

	k.wsMutex.Lock()
	k.wsConn = conn
	k.connected = true
	k.wsMutex.Unlock()

	// Subscribe to orderbook
	subscribeMsg := map[string]interface{}{
		"type":     "subscribe",
		"topic":    fmt.Sprintf("/market/level2:%s", symbol),
		"response": true,
	}

	if err := conn.WriteJSON(subscribeMsg); err != nil {
		return fmt.Errorf("failed to subscribe to orderbook: %w", err)
	}

	k.wg.Add(1)
	go k.handleOrderbookMessages(ctx, ch)

	return nil
}

// getWebSocketToken gets a WebSocket token from KuCoin
func (k *KuCoinAdapter) getWebSocketToken(ctx context.Context) (string, string, error) {
	baseURL := k.config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.kucoin.com"
	}

	endpoint := fmt.Sprintf("%s/api/v1/bullet-public", baseURL)

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, nil)
	if err != nil {
		return "", "", fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := k.httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("failed to get token: %w", err)
	}
	defer resp.Body.Close()

	var tokenResp struct {
		Code string `json:"code"`
		Data struct {
			Token           string `json:"token"`
			InstanceServers []struct {
				Endpoint string `json:"endpoint"`
			} `json:"instanceServers"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", "", fmt.Errorf("failed to decode response: %w", err)
	}

	if tokenResp.Code != "200000" {
		return "", "", fmt.Errorf("KuCoin API error: %s", tokenResp.Code)
	}

	if len(tokenResp.Data.InstanceServers) == 0 {
		return "", "", fmt.Errorf("no WebSocket servers available")
	}

	return tokenResp.Data.Token, tokenResp.Data.InstanceServers[0].Endpoint, nil
}

// handleOrderbookMessages handles incoming orderbook messages
func (k *KuCoinAdapter) handleOrderbookMessages(ctx context.Context, ch chan<- common.OrderbookEvent) {
	defer k.wg.Done()
	defer func() {
		k.wsMutex.Lock()
		if k.wsConn != nil {
			k.wsConn.Close()
			k.wsConn = nil
		}
		k.connected = false
		k.wsMutex.Unlock()
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-k.stopChan:
			return
		default:
			k.wsMutex.RLock()
			conn := k.wsConn
			k.wsMutex.RUnlock()

			if conn == nil {
				return
			}

			_, message, err := conn.ReadMessage()
			if err != nil {
				k.logger.Warn("WebSocket read error", zap.Error(err))
				return
			}

			var wsMsg struct {
				Type    string `json:"type"`
				Topic   string `json:"topic"`
				Subject string `json:"subject"`
				Data    struct {
					Changes struct {
						Asks [][]string `json:"asks"`
						Bids [][]string `json:"bids"`
					} `json:"changes"`
				} `json:"data"`
			}

			if err := json.Unmarshal(message, &wsMsg); err != nil {
				continue
			}

			if wsMsg.Type == "message" && strings.Contains(wsMsg.Topic, "/market/level2:") {
				symbol := strings.Split(wsMsg.Topic, ":")[1]
				event := k.convertOrderbookData(wsMsg.Data.Changes.Bids, wsMsg.Data.Changes.Asks, symbol)
				select {
				case ch <- event:
				default:
					k.logger.Warn("Orderbook channel full")
				}
			}
		}
	}
}

// GetSnapshot gets a fresh orderbook snapshot
func (k *KuCoinAdapter) GetSnapshot(ctx context.Context, symbol string) (common.OrderbookSnapshot, error) {
	symbol = strings.ToUpper(strings.ReplaceAll(symbol, "/", "-"))

	baseURL := k.config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.kucoin.com"
	}

	endpoint := fmt.Sprintf("%s/api/v1/market/orderbook/level2_20?symbol=%s", baseURL, symbol)

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := k.httpClient.Do(req)
	if err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to get orderbook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return common.OrderbookSnapshot{}, fmt.Errorf("API error: %d %s", resp.StatusCode, string(body))
	}

	var kucoinResp KuCoinOrderbookResponse
	if err := json.NewDecoder(resp.Body).Decode(&kucoinResp); err != nil {
		return common.OrderbookSnapshot{}, fmt.Errorf("failed to decode response: %w", err)
	}

	if kucoinResp.Code != "200000" {
		return common.OrderbookSnapshot{}, fmt.Errorf("KuCoin API error: %s", kucoinResp.Code)
	}

	symbolFormatted := strings.ReplaceAll(symbol, "-", "/")

	bids := make([]common.PriceLevel, 0, len(kucoinResp.Data.Bids))
	for _, bid := range kucoinResp.Data.Bids {
		if len(bid) >= 2 {
			price, _ := strconv.ParseFloat(bid[0], 64)
			qty, _ := strconv.ParseFloat(bid[1], 64)
			bids = append(bids, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	asks := make([]common.PriceLevel, 0, len(kucoinResp.Data.Asks))
	for _, ask := range kucoinResp.Data.Asks {
		if len(ask) >= 2 {
			price, _ := strconv.ParseFloat(ask[0], 64)
			qty, _ := strconv.ParseFloat(ask[1], 64)
			asks = append(asks, common.PriceLevel{Price: price, Quantity: qty})
		}
	}

	return common.OrderbookSnapshot{
		Exchange:   common.ExchangeKuCoin,
		Symbol:     symbolFormatted,
		Bids:       bids,
		Asks:       asks,
		Timestamp:  time.Now(),
		SourceTime: time.Now(),
	}, nil
}

// convertOrderbookData converts KuCoin orderbook data to internal format
func (k *KuCoinAdapter) convertOrderbookData(bidsData, asksData [][]string, symbol string) common.OrderbookEvent {
	symbolFormatted := strings.ReplaceAll(symbol, "-", "/")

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
		Exchange:   common.ExchangeKuCoin,
		Symbol:     symbolFormatted,
		Bids:       bids,
		Asks:       asks,
		Timestamp:  time.Now(),
		SourceTime: time.Now(),
		IsSnapshot: false,
	}
}

// PlaceOrder places an order on KuCoin
func (k *KuCoinAdapter) PlaceOrder(ctx context.Context, order common.Order) (common.OrderResponse, error) {
	return common.OrderResponse{}, fmt.Errorf("KuCoin order placement not implemented yet")
}

// CancelOrder cancels an order
func (k *KuCoinAdapter) CancelOrder(ctx context.Context, orderID string) error {
	return fmt.Errorf("KuCoin order cancellation not implemented yet")
}

// GetBalance gets account balances
func (k *KuCoinAdapter) GetBalance(ctx context.Context) (map[string]common.Balance, error) {
	return nil, fmt.Errorf("KuCoin balance retrieval not implemented yet")
}

// SubscribeUserStream subscribes to user stream events
func (k *KuCoinAdapter) SubscribeUserStream(ctx context.Context, ch chan<- common.UserEvent) error {
	return fmt.Errorf("KuCoin user stream not implemented yet")
}

// GetOrderStatus gets the status of a specific order
func (k *KuCoinAdapter) GetOrderStatus(ctx context.Context, orderID string) (common.OrderResponse, error) {
	return common.OrderResponse{}, fmt.Errorf("KuCoin order status not implemented yet")
}

// GetOpenOrders gets all open orders for a symbol
func (k *KuCoinAdapter) GetOpenOrders(ctx context.Context, symbol string) ([]common.OrderResponse, error) {
	return nil, fmt.Errorf("KuCoin open orders not implemented yet")
}

// IsConnected checks if the adapter is connected
func (k *KuCoinAdapter) IsConnected() bool {
	k.wsMutex.RLock()
	defer k.wsMutex.RUnlock()
	return k.connected && k.wsConn != nil
}

// Close closes the adapter
func (k *KuCoinAdapter) Close() error {
	close(k.stopChan)

	k.wsMutex.Lock()
	if k.wsConn != nil {
		k.wsConn.Close()
		k.wsConn = nil
	}
	k.connected = false
	k.wsMutex.Unlock()

	k.wg.Wait()
	return nil
}

// generateSignature generates signature for KuCoin API
func (k *KuCoinAdapter) generateSignature(timestamp, method, requestPath, body string) string {
	message := timestamp + method + requestPath + body
	h := hmac.New(sha256.New, []byte(k.config.SecretKey))
	h.Write([]byte(message))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}
