-- Triangular Arbitrage Opportunities Table
CREATE TABLE IF NOT EXISTS triangular_opportunities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    opportunity_id VARCHAR(255) UNIQUE NOT NULL,
    exchange VARCHAR(50) NOT NULL,
    path_name VARCHAR(100) NOT NULL,
    
    -- Trading path
    step1_market VARCHAR(50) NOT NULL,  -- e.g., BTC/USDT
    step1_side VARCHAR(10) NOT NULL,    -- BUY or SELL
    step1_price DECIMAL(20, 8) NOT NULL,
    
    step2_market VARCHAR(50) NOT NULL,  -- e.g., ETH/BTC
    step2_side VARCHAR(10) NOT NULL,
    step2_price DECIMAL(20, 8) NOT NULL,
    
    step3_market VARCHAR(50) NOT NULL,  -- e.g., ETH/USDT
    step3_side VARCHAR(10) NOT NULL,
    step3_price DECIMAL(20, 8) NOT NULL,
    
    -- Financial details
    start_amount DECIMAL(20, 8) NOT NULL,
    end_amount DECIMAL(20, 8) NOT NULL,
    estimated_profit DECIMAL(20, 8) NOT NULL,
    estimated_profit_pct DECIMAL(10, 4) NOT NULL,
    
    -- Execution details
    confidence DECIMAL(5, 4) DEFAULT 1.0,
    executed BOOLEAN DEFAULT FALSE,
    execution_id VARCHAR(255),
    
    -- Timestamps
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    executed_at TIMESTAMP
);

-- Create indexes separately
CREATE INDEX IF NOT EXISTS idx_triangular_exchange ON triangular_opportunities(exchange);
CREATE INDEX IF NOT EXISTS idx_triangular_created_at ON triangular_opportunities(created_at);
CREATE INDEX IF NOT EXISTS idx_triangular_executed ON triangular_opportunities(executed);
CREATE INDEX IF NOT EXISTS idx_triangular_profit_pct ON triangular_opportunities(estimated_profit_pct);

-- Add comment
COMMENT ON TABLE triangular_opportunities IS 'Stores triangular arbitrage opportunities detected on single exchanges';

-- Sample query to view recent opportunities
-- SELECT 
--     path_name,
--     step1_market, step2_market, step3_market,
--     start_amount, end_amount,
--     estimated_profit, estimated_profit_pct,
--     executed,
--     created_at
-- FROM triangular_opportunities
-- ORDER BY created_at DESC
-- LIMIT 20;
