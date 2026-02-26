package main

import (
	"math"
)

// CalculateTakerFeeCents returns the Kalshi taker fee in cents.
// Formula: Fee (cents) = ceil(0.07 * C * P * (1 - P) * 100)
// where C = contracts, P = price in dollars (e.g. 49¢ => P = 0.49).
func CalculateTakerFeeCents(priceCents int64, contracts int64) int64 {
	if contracts <= 0 {
		return 0
	}
	P := float64(priceCents) / 100.0
	if P <= 0 || P >= 1 {
		return 0
	}
	term := 0.07 * float64(contracts) * P * (1 - P) * 100
	return int64(math.Ceil(term))
}
