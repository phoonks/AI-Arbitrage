package detector

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ai-arbitrage/spot-arbitrage/internal/adapters"
	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

// Detector implements the OpportunityDetector interface
type Detector struct {
	marketDataManager   adapters.MarketDataManager
	config              *Config
	logger              *zap.Logger
	stopChan            chan struct{}
	wg                  sync.WaitGroup
	opportunityChannels []chan<- common.ArbitrageOpportunity
	opportunityMux      sync.RWMutex
	metrics             *Metrics
}

// Config holds detector configuration
type Config struct {
	Symbols                 []string          `json:"symbols"`
	MinNetProfitPct         float64           `json:"minNetProfitPct"`
	MinTradeValueUSD        float64           `json:"minTradeValueUSD"`
	MaxPctOfBalancePerTrade float64           `json:"maxPctOfBalancePerTrade"`
	BookDepthLevels         int               `json:"bookDepthLevels"`
	MaxBookLatencyMs        int               `json:"maxBookLatencyMs"`
	Exchanges               []common.Exchange `json:"exchanges"`
	BinanceFeeRate          float64           `json:"binanceFeeRate"`
	BybitFeeRate            float64           `json:"bybitFeeRate"`
	UpdateInterval          time.Duration     `json:"updateInterval"`
}

// Metrics holds detector metrics
type Metrics struct {
	OpportunitiesDetected int64     `json:"opportunitiesDetected"`
	OpportunitiesExecuted int64     `json:"opportunitiesExecuted"`
	TotalProfit           float64   `json:"totalProfit"`
	LastOpportunityTime   time.Time `json:"lastOpportunityTime"`
	AverageSpreadPct      float64   `json:"averageSpreadPct"`
	Mutex                 sync.RWMutex
}

// NewDetector creates a new opportunity detector
func NewDetector(marketDataManager adapters.MarketDataManager, config *Config, logger *zap.Logger) *Detector {
	return &Detector{
		marketDataManager: marketDataManager,
		config:            config,
		logger:            logger,
		stopChan:          make(chan struct{}),
		metrics:           &Metrics{},
	}
}

// Start starts the detector
func (d *Detector) Start(ctx context.Context) error {
	d.logger.Info("Starting Opportunity Detector")

	// Start detection loop for each symbol
	for _, symbol := range d.config.Symbols {
		d.wg.Add(1)
		go d.detectOpportunities(ctx, symbol)
	}

	d.logger.Info("Opportunity Detector started successfully")
	return nil
}

// Stop stops the detector
func (d *Detector) Stop() error {
	d.logger.Info("Stopping Opportunity Detector")

	close(d.stopChan)
	d.wg.Wait()

	d.logger.Info("Opportunity Detector stopped")
	return nil
}

// detectOpportunities continuously detects arbitrage opportunities for a symbol
func (d *Detector) detectOpportunities(ctx context.Context, symbol string) {
	defer d.wg.Done()

	ticker := time.NewTicker(d.config.UpdateInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-d.stopChan:
			return
		case <-ticker.C:
			d.checkOpportunities(symbol)
		}
	}
}

// checkOpportunities checks for arbitrage opportunities for a specific symbol
func (d *Detector) checkOpportunities(symbol string) {
	// Get top of book prices for all exchanges
	prices := make(map[common.Exchange]struct {
		BestBid float64
		BestAsk float64
		Valid   bool
	})

	for _, exchange := range d.config.Exchanges {
		if !d.marketDataManager.IsConnected(exchange) {
			d.logger.Debug("Exchange not connected, skipping",
				zap.String("exchange", string(exchange)),
				zap.String("symbol", symbol))
			continue
		}

		bestBid, bestAsk, err := d.marketDataManager.GetTopOfBook(exchange, symbol)
		if err != nil {
			d.logger.Debug("Failed to get top of book",
				zap.String("exchange", string(exchange)),
				zap.String("symbol", symbol),
				zap.Error(err))
			continue
		}

		prices[exchange] = struct {
			BestBid float64
			BestAsk float64
			Valid   bool
		}{
			BestBid: bestBid,
			BestAsk: bestAsk,
			Valid:   true,
		}
	}

	// Check for arbitrage opportunities between exchanges
	d.checkBinanceToBybit(symbol, prices)
	d.checkBybitToBinance(symbol, prices)
}

// checkBinanceToBybit checks for arbitrage opportunities from Binance to Bybit
func (d *Detector) checkBinanceToBybit(symbol string, prices map[common.Exchange]struct {
	BestBid float64
	BestAsk float64
	Valid   bool
}) {
	binancePrice, binanceExists := prices[common.ExchangeBinance]
	bybitPrice, bybitExists := prices[common.ExchangeBybit]

	if !binanceExists || !bybitExists || !binancePrice.Valid || !bybitPrice.Valid {
		return
	}

	// Buy on Binance (ask), sell on Bybit (bid)
	buyPrice := binancePrice.BestAsk
	sellPrice := bybitPrice.BestBid

	if sellPrice <= buyPrice {
		return // No arbitrage opportunity
	}

	// Calculate executable volume
	executableVolume := d.calculateExecutableVolume(symbol, common.ExchangeBinance, buyPrice, common.ExchangeBybit, sellPrice)
	if executableVolume <= 0 {
		return
	}

	// Calculate net profit
	netProfit, netProfitPct := d.calculateNetProfit(
		buyPrice, sellPrice, executableVolume,
		d.config.BinanceFeeRate, d.config.BybitFeeRate,
	)

	// Check if opportunity meets minimum thresholds
	if netProfitPct < d.config.MinNetProfitPct {
		return
	}

	tradeValue := executableVolume * buyPrice
	if tradeValue < d.config.MinTradeValueUSD {
		return
	}

	// Create arbitrage opportunity
	opportunity := common.ArbitrageOpportunity{
		ID:        d.generateOpportunityID(symbol, common.ArbDirectionBinanceBuyBybitSell),
		Symbol:    symbol,
		Direction: common.ArbDirectionBinanceBuyBybitSell,
		Buy: common.ArbitrageLeg{
			Exchange:          common.ExchangeBinance,
			Price:             buyPrice,
			ExecutableQty:     executableVolume,
			FeeRate:           d.config.BinanceFeeRate,
			EstimatedSlippage: d.estimateSlippage(common.ExchangeBinance, executableVolume),
		},
		Sell: common.ArbitrageLeg{
			Exchange:          common.ExchangeBybit,
			Price:             sellPrice,
			ExecutableQty:     executableVolume,
			FeeRate:           d.config.BybitFeeRate,
			EstimatedSlippage: d.estimateSlippage(common.ExchangeBybit, executableVolume),
		},
		EstimatedNetProfit:    netProfit,
		EstimatedNetProfitPct: netProfitPct,
		ExecutableVolume:      executableVolume,
		Confidence:            d.calculateConfidence(symbol, common.ExchangeBinance, common.ExchangeBybit),
		CreatedAt:             time.Now(),
	}

	d.logger.Info("Arbitrage opportunity detected",
		zap.String("id", opportunity.ID),
		zap.String("symbol", symbol),
		zap.String("direction", string(opportunity.Direction)),
		zap.Float64("buy_price", buyPrice),
		zap.Float64("sell_price", sellPrice),
		zap.Float64("net_profit", netProfit),
		zap.Float64("net_profit_pct", netProfitPct),
		zap.Float64("executable_volume", executableVolume))

	// Update metrics
	d.updateMetrics(opportunity)

	// Emit opportunity
	d.emitOpportunity(opportunity)
}

// checkBybitToBinance checks for arbitrage opportunities from Bybit to Binance
func (d *Detector) checkBybitToBinance(symbol string, prices map[common.Exchange]struct {
	BestBid float64
	BestAsk float64
	Valid   bool
}) {
	binancePrice, binanceExists := prices[common.ExchangeBinance]
	bybitPrice, bybitExists := prices[common.ExchangeBybit]

	if !binanceExists || !bybitExists || !binancePrice.Valid || !bybitPrice.Valid {
		return
	}

	// Buy on Bybit (ask), sell on Binance (bid)
	buyPrice := bybitPrice.BestAsk
	sellPrice := binancePrice.BestBid

	if sellPrice <= buyPrice {
		return // No arbitrage opportunity
	}

	// Calculate executable volume
	executableVolume := d.calculateExecutableVolume(symbol, common.ExchangeBybit, buyPrice, common.ExchangeBinance, sellPrice)
	if executableVolume <= 0 {
		return
	}

	// Calculate net profit
	netProfit, netProfitPct := d.calculateNetProfit(
		buyPrice, sellPrice, executableVolume,
		d.config.BybitFeeRate, d.config.BinanceFeeRate,
	)

	// Check if opportunity meets minimum thresholds
	if netProfitPct < d.config.MinNetProfitPct {
		return
	}

	tradeValue := executableVolume * buyPrice
	if tradeValue < d.config.MinTradeValueUSD {
		return
	}

	// Create arbitrage opportunity
	opportunity := common.ArbitrageOpportunity{
		ID:        d.generateOpportunityID(symbol, common.ArbDirectionBybitBuyBinanceSell),
		Symbol:    symbol,
		Direction: common.ArbDirectionBybitBuyBinanceSell,
		Buy: common.ArbitrageLeg{
			Exchange:          common.ExchangeBybit,
			Price:             buyPrice,
			ExecutableQty:     executableVolume,
			FeeRate:           d.config.BybitFeeRate,
			EstimatedSlippage: d.estimateSlippage(common.ExchangeBybit, executableVolume),
		},
		Sell: common.ArbitrageLeg{
			Exchange:          common.ExchangeBinance,
			Price:             sellPrice,
			ExecutableQty:     executableVolume,
			FeeRate:           d.config.BinanceFeeRate,
			EstimatedSlippage: d.estimateSlippage(common.ExchangeBinance, executableVolume),
		},
		EstimatedNetProfit:    netProfit,
		EstimatedNetProfitPct: netProfitPct,
		ExecutableVolume:      executableVolume,
		Confidence:            d.calculateConfidence(symbol, common.ExchangeBybit, common.ExchangeBinance),
		CreatedAt:             time.Now(),
	}

	d.logger.Info("Arbitrage opportunity detected",
		zap.String("id", opportunity.ID),
		zap.String("symbol", symbol),
		zap.String("direction", string(opportunity.Direction)),
		zap.Float64("buy_price", buyPrice),
		zap.Float64("sell_price", sellPrice),
		zap.Float64("net_profit", netProfit),
		zap.Float64("net_profit_pct", netProfitPct),
		zap.Float64("executable_volume", executableVolume))

	// Update metrics
	d.updateMetrics(opportunity)

	// Emit opportunity
	d.emitOpportunity(opportunity)
}

// calculateExecutableVolume calculates the maximum executable volume for an arbitrage trade
func (d *Detector) calculateExecutableVolume(symbol string, buyExchange common.Exchange, buyPrice float64, sellExchange common.Exchange, sellPrice float64) float64 {
	// Get orderbooks for both exchanges
	buyOrderbook, err := d.marketDataManager.GetOrderbook(buyExchange, symbol)
	if err != nil {
		d.logger.Debug("Failed to get buy orderbook",
			zap.String("exchange", string(buyExchange)),
			zap.String("symbol", symbol),
			zap.Error(err))
		return 0
	}

	sellOrderbook, err := d.marketDataManager.GetOrderbook(sellExchange, symbol)
	if err != nil {
		d.logger.Debug("Failed to get sell orderbook",
			zap.String("exchange", string(sellExchange)),
			zap.String("symbol", symbol),
			zap.Error(err))
		return 0
	}

	// Calculate executable volume by walking the orderbook
	buyVolume := d.walkOrderbook(buyOrderbook.Asks, buyPrice, true)     // Buy at ask prices
	sellVolume := d.walkOrderbook(sellOrderbook.Bids, sellPrice, false) // Sell at bid prices

	// Return the minimum of the two volumes
	executableVolume := buyVolume
	if sellVolume < executableVolume {
		executableVolume = sellVolume
	}

	return executableVolume
}

// walkOrderbook walks through the orderbook to calculate executable volume
func (d *Detector) walkOrderbook(levels []common.PriceLevel, targetPrice float64, isBuy bool) float64 {
	totalVolume := 0.0

	for _, level := range levels {
		if isBuy && level.Price > targetPrice {
			break // For buys, we can't execute at prices higher than target
		}
		if !isBuy && level.Price < targetPrice {
			break // For sells, we can't execute at prices lower than target
		}

		totalVolume += level.Quantity
	}

	return totalVolume
}

// calculateNetProfit calculates net profit after fees
func (d *Detector) calculateNetProfit(buyPrice, sellPrice, volume, buyFeeRate, sellFeeRate float64) (netProfit, netProfitPct float64) {
	// Calculate gross profit per unit
	grossProfitPerUnit := sellPrice - buyPrice

	// Calculate fees
	buyFee := buyPrice * volume * buyFeeRate
	sellFee := sellPrice * volume * sellFeeRate
	totalFees := buyFee + sellFee

	// Calculate net profit
	netProfit = (grossProfitPerUnit * volume) - totalFees
	netProfitPct = (netProfit / (buyPrice * volume)) * 100

	return netProfit, netProfitPct
}

// estimateSlippage estimates slippage for a given volume
func (d *Detector) estimateSlippage(exchange common.Exchange, volume float64) float64 {
	// Simple slippage estimation based on volume
	// In production, this would be more sophisticated
	baseSlippage := 0.001 // 0.1% base slippage

	// Increase slippage with volume
	volumeSlippage := volume * 0.0001 // 0.01% per unit

	return baseSlippage + volumeSlippage
}

// calculateConfidence calculates confidence score for an opportunity
func (d *Detector) calculateConfidence(symbol string, buyExchange, sellExchange common.Exchange) float64 {
	confidence := 1.0

	// Reduce confidence if exchanges are not connected
	if !d.marketDataManager.IsConnected(buyExchange) {
		confidence *= 0.5
	}
	if !d.marketDataManager.IsConnected(sellExchange) {
		confidence *= 0.5
	}

	// Reduce confidence for smaller volumes (higher slippage risk)
	// This is a simplified calculation
	confidence *= 0.9

	return confidence
}

// generateOpportunityID generates a unique opportunity ID
func (d *Detector) generateOpportunityID(symbol string, direction common.ArbitrageDirection) string {
	timestamp := time.Now().Unix()
	return fmt.Sprintf("arb-%s-%s-%d", symbol, direction, timestamp)
}

// updateMetrics updates detector metrics
func (d *Detector) updateMetrics(opportunity common.ArbitrageOpportunity) {
	d.metrics.Mutex.Lock()
	defer d.metrics.Mutex.Unlock()

	d.metrics.OpportunitiesDetected++
	d.metrics.TotalProfit += opportunity.EstimatedNetProfit
	d.metrics.LastOpportunityTime = opportunity.CreatedAt

	// Update average spread percentage
	if d.metrics.OpportunitiesDetected > 0 {
		d.metrics.AverageSpreadPct = (d.metrics.AverageSpreadPct*float64(d.metrics.OpportunitiesDetected-1) + opportunity.EstimatedNetProfitPct) / float64(d.metrics.OpportunitiesDetected)
	}
}

// emitOpportunity emits an arbitrage opportunity to all subscribers
func (d *Detector) emitOpportunity(opportunity common.ArbitrageOpportunity) {
	d.opportunityMux.RLock()
	defer d.opportunityMux.RUnlock()

	for _, ch := range d.opportunityChannels {
		select {
		case ch <- opportunity:
		default:
			// Channel is full, skip this opportunity
			d.logger.Warn("Opportunity channel full, dropping opportunity",
				zap.String("id", opportunity.ID),
				zap.String("symbol", opportunity.Symbol))
		}
	}
}

// SubscribeToOpportunities subscribes to arbitrage opportunities
func (d *Detector) SubscribeToOpportunities(ch chan<- common.ArbitrageOpportunity) error {
	d.opportunityMux.Lock()
	defer d.opportunityMux.Unlock()

	d.opportunityChannels = append(d.opportunityChannels, ch)
	return nil
}

// GetMetrics returns detector metrics
func (d *Detector) GetMetrics() map[string]interface{} {
	d.metrics.Mutex.RLock()
	defer d.metrics.Mutex.RUnlock()

	return map[string]interface{}{
		"opportunities_detected": d.metrics.OpportunitiesDetected,
		"opportunities_executed": d.metrics.OpportunitiesExecuted,
		"total_profit":           d.metrics.TotalProfit,
		"last_opportunity_time":  d.metrics.LastOpportunityTime,
		"average_spread_pct":     d.metrics.AverageSpreadPct,
	}
}
