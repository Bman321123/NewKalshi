package main

import (
	"sync"
	"time"
)

// FourWayMarket represents a single event with exactly two binary markets
// yielding four tradable opportunities (A YES, A NO, B YES, B NO).
type FourWayMarket struct {
	EventTicker  string  `json:"event_ticker"`
	EventTitle   string  `json:"event_title"`
	MarketATitle string  `json:"market_a_title"`
	MarketATicker string `json:"market_a_ticker"`
	MarketAYesAsk int    `json:"market_a_yes_ask"` // cents
	MarketANoAsk  int    `json:"market_a_no_ask"`   // cents
	MarketBTitle string  `json:"market_b_title"`
	MarketBTicker string `json:"market_b_ticker"`
	MarketBYesAsk int    `json:"market_b_yes_ask"` // cents
	MarketBNoAsk  int    `json:"market_b_no_ask"`  // cents
	LastUpdatedAt time.Time `json:"last_updated_at"`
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
