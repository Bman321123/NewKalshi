package main

import (
	"sync"
	"time"
)

// FourWayMarket represents a single event with exactly two binary markets
// yielding four tradable opportunities (A YES, A NO, B YES, B NO).
type FourWayMarket struct {
	EventTicker       string    `json:"event_ticker"`
	EventTitle        string    `json:"event_title"`
	Category          string    `json:"category"`
	MutuallyExclusive bool      `json:"mutually_exclusive"`
	MarketATitle      string    `json:"market_a_title"`
	MarketATicker     string    `json:"market_a_ticker"`
	MarketAYesAsk     int       `json:"market_a_yes_ask"` // cents
	MarketANoAsk      int       `json:"market_a_no_ask"`  // cents
	MarketBTitle      string    `json:"market_b_title"`
	MarketBTicker     string    `json:"market_b_ticker"`
	MarketBYesAsk     int       `json:"market_b_yes_ask"` // cents
	MarketBNoAsk      int       `json:"market_b_no_ask"`  // cents
	LastUpdatedAt     time.Time `json:"last_updated_at"`
}

// ArbitrageOpportunity is the exact JSON contract for the frontend.
type ArbitrageOpportunity struct {
	EventTicker     string  `json:"event_ticker"`
	EventTitle      string  `json:"event_title"`
	Category        string  `json:"category"`
	ArbType         string  `json:"arb_type"`
	Leg1Market      string  `json:"leg1_market"`
	Leg1Side        string  `json:"leg1_side"`
	Leg1AskCents    int64   `json:"leg1_ask_cents"`
	Leg1FeeCents    int64   `json:"leg1_fee_cents"`
	Leg1CostCents   int64   `json:"leg1_cost_cents"`
	Leg2Market      string  `json:"leg2_market"`
	Leg2Side        string  `json:"leg2_side"`
	Leg2AskCents    int64   `json:"leg2_ask_cents"`
	Leg2FeeCents    int64   `json:"leg2_fee_cents"`
	Leg2CostCents   int64   `json:"leg2_cost_cents"`
	TotalRiskCents  int64   `json:"total_risk_cents"`
	NetProfitCents  int64   `json:"net_profit_cents"`
	ROIPercent      float64 `json:"roi_pct"`
	Timestamp       int64   `json:"timestamp"`
}

// SafeState holds the in-memory map of event_ticker -> FourWayMarket
// and protects it with a read-write mutex so the poller and HTTP server
// can access it concurrently without blocking each other.
type SafeState struct {
	mu   sync.RWMutex
	Data map[string]FourWayMarket
}

// NewSafeState constructs an initialized SafeState.
func NewSafeState() *SafeState {
	return &SafeState{
		Data: make(map[string]FourWayMarket),
	}
}

// ReplaceAll replaces the entire map with a new one (caller builds the map).
// Used by the poller after a full parse pass.
func (s *SafeState) ReplaceAll(newData map[string]FourWayMarket) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Data = newData
}

// Snapshot returns a copy of the current map as a slice for JSON serialization.
// Uses RLock so the poller can continue writing.
func (s *SafeState) Snapshot() []FourWayMarket {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]FourWayMarket, 0, len(s.Data))
	for _, v := range s.Data {
		out = append(out, v)
	}
	return out
}

// SafeArbState holds the slice of ArbitrageOpportunity and protects it with RWMutex.
type SafeArbState struct {
	mu   sync.RWMutex
	Data []ArbitrageOpportunity
}

// NewSafeArbState constructs an initialized SafeArbState.
func NewSafeArbState() *SafeArbState {
	return &SafeArbState{Data: nil}
}

// ReplaceAll replaces the arb slice. Caller owns the slice; we store it as-is.
func (s *SafeArbState) ReplaceAll(arbs []ArbitrageOpportunity) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Data = arbs
}

// Snapshot returns a copy of the current arb slice. Caller may sort the copy.
func (s *SafeArbState) Snapshot() []ArbitrageOpportunity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.Data) == 0 {
		return nil
	}
	out := make([]ArbitrageOpportunity, len(s.Data))
	copy(out, s.Data)
	return out
}
