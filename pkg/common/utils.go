package common

import (
	"fmt"
	"math"
	"time"
)

// GenerateExecutionID generates a unique execution ID
func GenerateExecutionID() string {
	return fmt.Sprintf("exec-%d", time.Now().UnixNano())
}

// GenerateOpportunityID generates a unique opportunity ID
func GenerateOpportunityID() string {
	return fmt.Sprintf("opp-%d", time.Now().UnixNano())
}

// CalculateNetProfit calculates net profit after fees
func CalculateNetProfit(buyPrice, sellPrice, quantity, buyFeeRate, sellFeeRate float64) float64 {
	buyCost := buyPrice * quantity * (1 + buyFeeRate)
	sellRevenue := sellPrice * quantity * (1 - sellFeeRate)
	return sellRevenue - buyCost
}

// CalculateNetProfitPercentage calculates net profit as a percentage
func CalculateNetProfitPercentage(buyPrice, sellPrice, buyFeeRate, sellFeeRate float64) float64 {
	netProfitPct := (sellPrice*(1-sellFeeRate) - buyPrice*(1+buyFeeRate)) / buyPrice * 100
	return math.Max(0, netProfitPct)
}

// CalculateExecutableVolume calculates the maximum executable volume at given price levels
func CalculateExecutableVolume(levels []PriceLevel, maxQuantity float64) float64 {
	var totalVolume float64
	for _, level := range levels {
		if totalVolume+level.Quantity >= maxQuantity {
			return maxQuantity
		}
		totalVolume += level.Quantity
	}
	return totalVolume
}

// IsValidSymbol checks if a symbol is valid for arbitrage
func IsValidSymbol(symbol string) bool {
	// For now, support BTC/USDT and ETH/USDT
	validSymbols := map[string]bool{
		"BTC/USDT": true,
		"ETH/USDT": true,
	}
	return validSymbols[symbol]
}

// FormatPrice formats a price to appropriate decimal places
func FormatPrice(price float64) float64 {
	return math.Round(price*100000) / 100000 // 5 decimal places
}

// FormatQuantity formats a quantity to appropriate decimal places
func FormatQuantity(quantity float64) float64 {
	return math.Round(quantity*100000) / 100000 // 5 decimal places
}

// IsProfitable checks if an opportunity is profitable given minimum thresholds
func IsProfitable(netProfitPct, minProfitPct float64) bool {
	return netProfitPct >= minProfitPct
}

// GetAssetFromSymbol extracts the base asset from a trading pair
func GetAssetFromSymbol(symbol string) string {
	switch symbol {
	case "BTC/USDT":
		return "BTC"
	case "ETH/USDT":
		return "ETH"
	default:
		return ""
	}
}

// GetQuoteFromSymbol extracts the quote asset from a trading pair
func GetQuoteFromSymbol(symbol string) string {
	switch symbol {
	case "BTC/USDT":
		return "USDT"
	case "ETH/USDT":
		return "USDT"
	default:
		return ""
	}
}
