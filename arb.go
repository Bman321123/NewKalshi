package main

import (
	"math"
	"sort"
	"time"
)

const contractsPerEval = 1
const payoutCents = 100

// EvaluateArbitrages computes the best fee-adjusted arbitrage per event.
// Only three mathematically safe combos are evaluated: Single-Market A, Single-Market B,
// and Cross-Market NO (only when mutually_exclusive). The single best ROI per event is kept.
func EvaluateArbitrages(raw map[string]FourWayMarket) []ArbitrageOpportunity {
	var out []ArbitrageOpportunity
	now := time.Now().UTC().Unix()
	for _, m := range raw {
		best := bestArbForEvent(&m, now)
		if best != nil {
			out = append(out, *best)
		}
	}
	return out
}

// bestArbForEvent evaluates the three safe combinations and returns the single best by ROI, or nil if none profitable.
// Combo 3 (A NO + B NO) is only evaluated when m.MutuallyExclusive is true.
func bestArbForEvent(m *FourWayMarket, timestamp int64) *ArbitrageOpportunity {
	aYes, aNo := int64(m.MarketAYesAsk), int64(m.MarketANoAsk)
	bYes, bNo := int64(m.MarketBYesAsk), int64(m.MarketBNoAsk)

	type combo struct {
		arbType       string
		leg1Market    string
		leg1Side      string
		leg1Ask       int64
		leg2Market    string
		leg2Side      string
		leg2Ask       int64
	}
	combos := []combo{
		{"Single-Market Hedge", m.MarketATitle, "YES", aYes, m.MarketATitle, "NO", aNo},
		{"Single-Market Hedge", m.MarketBTitle, "YES", bYes, m.MarketBTitle, "NO", bNo},
	}
	if m.MutuallyExclusive {
		combos = append(combos, combo{"Mutually Exclusive Cross-NO Hedge", m.MarketATitle, "NO", aNo, m.MarketBTitle, "NO", bNo})
	}

	var best *ArbitrageOpportunity
	var bestROI float64 = -1

	for _, c := range combos {
		fee1 := CalculateTakerFeeCents(c.leg1Ask, contractsPerEval)
		fee2 := CalculateTakerFeeCents(c.leg2Ask, contractsPerEval)
		cost1 := c.leg1Ask + fee1
		cost2 := c.leg2Ask + fee2
		totalRisk := cost1 + cost2
		netProfit := payoutCents - totalRisk
		if netProfit <= 0 {
			continue
		}
		roi := float64(netProfit) / float64(totalRisk) * 100
		roi = math.Round(roi*100) / 100
		if roi > bestROI {
			bestROI = roi
			best = &ArbitrageOpportunity{
				EventTicker:    m.EventTicker,
				EventTitle:     m.EventTitle,
				Category:       m.Category,
				ArbType:        c.arbType,
				Leg1Market:     c.leg1Market,
				Leg1Side:       c.leg1Side,
				Leg1AskCents:   c.leg1Ask,
				Leg1FeeCents:   fee1,
				Leg1CostCents:  cost1,
				Leg2Market:     c.leg2Market,
				Leg2Side:       c.leg2Side,
				Leg2AskCents:   c.leg2Ask,
				Leg2FeeCents:   fee2,
				Leg2CostCents:  cost2,
				TotalRiskCents: totalRisk,
				NetProfitCents:  netProfit,
				ROIPercent:     roi,
				Timestamp:      timestamp,
			}
		}
	}
	return best
}

// SortArbsByROIDesc sorts the slice by ROI descending (caller's copy, not state).
func SortArbsByROIDesc(arbs []ArbitrageOpportunity) {
	sort.Slice(arbs, func(i, j int) bool {
		return arbs[i].ROIPercent > arbs[j].ROIPercent
	})
}
