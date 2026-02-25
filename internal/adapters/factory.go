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

// CreateOKXAdapter creates a new OKX adapter
func (f *AdapterFactoryImpl) CreateOKXAdapter(config OKXConfig) (ExchangeAdapter, error) {
	if config.APIKey == "" || config.SecretKey == "" {
		f.logger.Warn("OKX API credentials not provided - market data only mode")
	}

	if config.BaseURL == "" {
		config.BaseURL = "https://www.okx.com"
	}

	if config.WSBaseURL == "" {
		config.WSBaseURL = "wss://ws.okx.com:8443/ws/v5/public"
	}

	return NewOKXAdapter(config, f.logger), nil
}

// CreateKuCoinAdapter creates a new KuCoin adapter
func (f *AdapterFactoryImpl) CreateKuCoinAdapter(config KuCoinConfig) (ExchangeAdapter, error) {
	if config.APIKey == "" || config.SecretKey == "" {
		f.logger.Warn("KuCoin API credentials not provided - market data only mode")
	}

	if config.BaseURL == "" {
		config.BaseURL = "https://api.kucoin.com"
	}

	return NewKuCoinAdapter(config, f.logger), nil
}

// CreateGateAdapter creates a new Gate.io adapter
func (f *AdapterFactoryImpl) CreateGateAdapter(config GateConfig) (ExchangeAdapter, error) {
	if config.APIKey == "" || config.SecretKey == "" {
		f.logger.Warn("Gate.io API credentials not provided - market data only mode")
	}

	if config.BaseURL == "" {
		config.BaseURL = "https://api.gateio.ws"
	}

	if config.WSBaseURL == "" {
		config.WSBaseURL = "wss://api.gateio.ws/ws/v4/"
	}

	return NewGateAdapter(config, f.logger), nil
}

// CreateBitgetAdapter creates a new Bitget adapter
func (f *AdapterFactoryImpl) CreateBitgetAdapter(config BitgetConfig) (ExchangeAdapter, error) {
	if config.APIKey == "" || config.SecretKey == "" {
		f.logger.Warn("Bitget API credentials not provided - market data only mode")
	}

	if config.BaseURL == "" {
		config.BaseURL = "https://api.bitget.com"
	}

	if config.WSBaseURL == "" {
		config.WSBaseURL = "wss://ws.bitget.com/v2/ws/public"
	}

	return NewBitgetAdapter(config, f.logger), nil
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
