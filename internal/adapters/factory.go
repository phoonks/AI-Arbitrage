package adapters

import (
	"fmt"

	"github.com/ai-arbitrage/spot-arbitrage/pkg/common"
	"go.uber.org/zap"
)

// AdapterFactoryImpl implements the AdapterFactory interface
type AdapterFactoryImpl struct {
	logger *zap.Logger
}

// NewAdapterFactory creates a new adapter factory
func NewAdapterFactory(logger *zap.Logger) *AdapterFactoryImpl {
	return &AdapterFactoryImpl{
		logger: logger,
	}
}

// CreateBinanceAdapter creates a new Binance adapter
func (f *AdapterFactoryImpl) CreateBinanceAdapter(config BinanceConfig) (ExchangeAdapter, error) {
	// Allow empty API keys for market data testing
	// In production, you would want to validate API keys
	if config.APIKey == "" || config.SecretKey == "" {
		f.logger.Warn("Binance API credentials not provided - market data only mode")
	}

	if config.BaseURL == "" {
		config.BaseURL = "https://api.binance.com"
	}

	if config.WSBaseURL == "" {
		config.WSBaseURL = "wss://stream.binance.com:9443/ws"
	}

	return NewBinanceAdapter(config, f.logger), nil
}

// CreateBybitAdapter creates a new Bybit adapter
func (f *AdapterFactoryImpl) CreateBybitAdapter(config BybitConfig) (ExchangeAdapter, error) {
	// Allow empty API keys for market data testing
	// In production, you would want to validate API keys
	if config.APIKey == "" || config.SecretKey == "" {
		f.logger.Warn("Bybit API credentials not provided - market data only mode")
	}

	if config.BaseURL == "" {
		config.BaseURL = "https://api.bybit.com"
	}

	if config.WSBaseURL == "" {
		config.WSBaseURL = "wss://stream.bybit.com/v5/public/spot"
	}

	return NewBybitAdapter(config, f.logger), nil
}

// CreateAdapter creates an adapter based on exchange type
func (f *AdapterFactoryImpl) CreateAdapter(exchange common.Exchange, binanceConfig BinanceConfig, bybitConfig BybitConfig) (ExchangeAdapter, error) {
	switch exchange {
	case common.ExchangeBinance:
		return f.CreateBinanceAdapter(binanceConfig)
	case common.ExchangeBybit:
		return f.CreateBybitAdapter(bybitConfig)
	default:
		return nil, fmt.Errorf("unsupported exchange: %s", exchange)
	}
}
