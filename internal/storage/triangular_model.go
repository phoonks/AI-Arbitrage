package storage

import (
	"time"

	"github.com/google/uuid"
)

// TriangularOpportunity represents a triangular arbitrage opportunity
type TriangularOpportunity struct {
	ID            uuid.UUID `db:"id"`
	OpportunityID string    `db:"opportunity_id"`
	Exchange      string    `db:"exchange"`
	PathName      string    `db:"path_name"`

	// Step 1
	Step1Market string  `db:"step1_market"`
	Step1Side   string  `db:"step1_side"`
	Step1Price  float64 `db:"step1_price"`

	// Step 2
	Step2Market string  `db:"step2_market"`
	Step2Side   string  `db:"step2_side"`
	Step2Price  float64 `db:"step2_price"`

	// Step 3
	Step3Market string  `db:"step3_market"`
	Step3Side   string  `db:"step3_side"`
	Step3Price  float64 `db:"step3_price"`

	// Financial
	StartAmount        float64 `db:"start_amount"`
	EndAmount          float64 `db:"end_amount"`
	EstimatedProfit    float64 `db:"estimated_profit"`
	EstimatedProfitPct float64 `db:"estimated_profit_pct"`

	// Execution
	Confidence  float64 `db:"confidence"`
	Executed    bool    `db:"executed"`
	ExecutionID *string `db:"execution_id"`

	// Timestamps
	CreatedAt  time.Time  `db:"created_at"`
	ExecutedAt *time.Time `db:"executed_at"`
}
