-- Initialize database schema for AI Arbitrage Engine
-- This script creates the necessary tables and indexes

-- Create extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- Orders table
CREATE TABLE IF NOT EXISTS orders (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    order_id VARCHAR(255) NOT NULL,
    client_order_id VARCHAR(255) NOT NULL,
    exchange VARCHAR(50) NOT NULL,
    symbol VARCHAR(20) NOT NULL,
    side VARCHAR(10) NOT NULL,
    type VARCHAR(20) NOT NULL,
    quantity DECIMAL(20, 8) NOT NULL,
    price DECIMAL(20, 8) NOT NULL,
    status VARCHAR(20) NOT NULL,
    filled_quantity DECIMAL(20, 8) DEFAULT 0,
    average_price DECIMAL(20, 8) DEFAULT 0,
    fees DECIMAL(20, 8) DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Trades table
CREATE TABLE IF NOT EXISTS trades (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    trade_id VARCHAR(255) UNIQUE NOT NULL,
    buy_order_id UUID REFERENCES orders(id),
    sell_order_id UUID REFERENCES orders(id),
    symbol VARCHAR(20) NOT NULL,
    direction VARCHAR(50) NOT NULL,
    quantity DECIMAL(20, 8) NOT NULL,
    avg_buy_price DECIMAL(20, 8) NOT NULL,
    avg_sell_price DECIMAL(20, 8) NOT NULL,
    buy_fees DECIMAL(20, 8) DEFAULT 0,
    sell_fees DECIMAL(20, 8) DEFAULT 0,
    net_pnl DECIMAL(20, 8) NOT NULL,
    net_pnl_pct DECIMAL(10, 4) NOT NULL,
    execution_time_ms INTEGER,
    status VARCHAR(20) NOT NULL DEFAULT 'completed',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Balances snapshot table
CREATE TABLE IF NOT EXISTS balances_snapshot (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    exchange VARCHAR(50) NOT NULL,
    asset VARCHAR(20) NOT NULL,
    available DECIMAL(20, 8) NOT NULL,
    locked DECIMAL(20, 8) NOT NULL,
    total DECIMAL(20, 8) NOT NULL,
    timestamp TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Arbitrage opportunities table
CREATE TABLE IF NOT EXISTS arbitrage_opportunities (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    opportunity_id VARCHAR(255) UNIQUE NOT NULL,
    symbol VARCHAR(20) NOT NULL,
    direction VARCHAR(50) NOT NULL,
    buy_exchange VARCHAR(50) NOT NULL,
    buy_price DECIMAL(20, 8) NOT NULL,
    sell_exchange VARCHAR(50) NOT NULL,
    sell_price DECIMAL(20, 8) NOT NULL,
    executable_volume DECIMAL(20, 8) NOT NULL,
    estimated_net_profit DECIMAL(20, 8) NOT NULL,
    estimated_net_profit_pct DECIMAL(10, 4) NOT NULL,
    confidence DECIMAL(5, 4) NOT NULL,
    executed BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Risk violations table
CREATE TABLE IF NOT EXISTS risk_violations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    violation_type VARCHAR(50) NOT NULL,
    description TEXT,
    severity VARCHAR(20) NOT NULL DEFAULT 'warning',
    resolved BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    resolved_at TIMESTAMP WITH TIME ZONE
);

-- System metrics table (for historical data)
CREATE TABLE IF NOT EXISTS system_metrics (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    metric_name VARCHAR(100) NOT NULL,
    metric_value DECIMAL(20, 8) NOT NULL,
    labels JSONB,
    timestamp TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Asset pairs table for dynamic trading pair management
CREATE TABLE IF NOT EXISTS asset_pairs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    symbol VARCHAR(20) UNIQUE NOT NULL,  -- e.g., BTC/USDT
    base_asset VARCHAR(10) NOT NULL,     -- e.g., BTC
    quote_asset VARCHAR(10) NOT NULL,    -- e.g., USDT
    enabled BOOLEAN DEFAULT TRUE,
    min_trade_value_usd DECIMAL(20, 8) DEFAULT 100.0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Exchange configs table for dynamic exchange configuration
CREATE TABLE IF NOT EXISTS exchange_configs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    exchange_name VARCHAR(50) UNIQUE NOT NULL,  -- binance, bybit, etc.
    enabled BOOLEAN DEFAULT TRUE,
    api_key_encrypted TEXT,                     -- Encrypted API key
    secret_key_encrypted TEXT,                  -- Encrypted secret key
    base_url VARCHAR(255),                      -- REST API base URL
    ws_url VARCHAR(255),                        -- WebSocket URL
    fee_rate DECIMAL(10, 6) DEFAULT 0.001,     -- Trading fee rate (0.1%)
    testnet BOOLEAN DEFAULT FALSE,
    rate_limit_per_second INTEGER DEFAULT 10,
    config_json JSONB,                          -- Additional config as JSON
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);



-- Create indexes for performance
CREATE INDEX IF NOT EXISTS idx_orders_exchange_symbol ON orders(exchange, symbol);
CREATE INDEX IF NOT EXISTS idx_orders_status ON orders(status);
CREATE INDEX IF NOT EXISTS idx_orders_created_at ON orders(created_at);
CREATE INDEX IF NOT EXISTS idx_orders_client_order_id ON orders(client_order_id);

CREATE INDEX IF NOT EXISTS idx_trades_symbol ON trades(symbol);
CREATE INDEX IF NOT EXISTS idx_trades_created_at ON trades(created_at);
CREATE INDEX IF NOT EXISTS idx_trades_status ON trades(status);

CREATE INDEX IF NOT EXISTS idx_balances_exchange_asset ON balances_snapshot(exchange, asset);
CREATE INDEX IF NOT EXISTS idx_balances_timestamp ON balances_snapshot(timestamp);

CREATE INDEX IF NOT EXISTS idx_arb_opps_symbol ON arbitrage_opportunities(symbol);
CREATE INDEX IF NOT EXISTS idx_arb_opps_created_at ON arbitrage_opportunities(created_at);
CREATE INDEX IF NOT EXISTS idx_arb_opps_executed ON arbitrage_opportunities(executed);

CREATE INDEX IF NOT EXISTS idx_risk_violations_type ON risk_violations(violation_type);
CREATE INDEX IF NOT EXISTS idx_risk_violations_resolved ON risk_violations(resolved);
CREATE INDEX IF NOT EXISTS idx_risk_violations_created_at ON risk_violations(created_at);

CREATE INDEX IF NOT EXISTS idx_system_metrics_name_timestamp ON system_metrics(metric_name, timestamp);

CREATE INDEX IF NOT EXISTS idx_asset_pairs_symbol ON asset_pairs(symbol);
CREATE INDEX IF NOT EXISTS idx_asset_pairs_enabled ON asset_pairs(enabled);
CREATE INDEX IF NOT EXISTS idx_asset_pairs_base_quote ON asset_pairs(base_asset, quote_asset);

CREATE INDEX IF NOT EXISTS idx_exchange_configs_name ON exchange_configs(exchange_name);
CREATE INDEX IF NOT EXISTS idx_exchange_configs_enabled ON exchange_configs(enabled);

-- Create updated_at trigger function
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

-- Create trigger for orders table
CREATE TRIGGER update_orders_updated_at 
    BEFORE UPDATE ON orders 
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Create trigger for asset_pairs table
CREATE TRIGGER update_asset_pairs_updated_at 
    BEFORE UPDATE ON asset_pairs 
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Create trigger for exchange_configs table
CREATE TRIGGER update_exchange_configs_updated_at 
    BEFORE UPDATE ON exchange_configs 
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Insert initial data
INSERT INTO risk_violations (violation_type, description, severity) VALUES
('system_startup', 'Arbitrage system started', 'info'),
('database_initialized', 'Database schema initialized successfully', 'info')
ON CONFLICT DO NOTHING;

-- Grant permissions
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO arbitrage;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO arbitrage;
