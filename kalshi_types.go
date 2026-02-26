package main

// Kalshi API response types for GET /trade-api/v2/events

// GetEventsResponse is the top-level response from GET /events.
type GetEventsResponse struct {
	Events   []KalshiEvent `json:"events"`
	Cursor   string        `json:"cursor"`
}

// KalshiEvent is a single event with optional nested markets.
type KalshiEvent struct {
	EventTicker       string        `json:"event_ticker"`
	Title             string        `json:"title"`
	Category          string        `json:"category,omitempty"`
	MutuallyExclusive bool          `json:"mutually_exclusive"`
	Markets           []KalshiMarket `json:"markets,omitempty"`
}

// KalshiMarket is a market with order book fields.
// Prices may be in yes_ask/no_ask (legacy number) or yes_ask_dollars/no_ask_dollars (string).
type KalshiMarket struct {
	Ticker      string  `json:"ticker"`
	Title       string  `json:"title"`
	Status      string  `json:"status"`
	YesAsk      *float64 `json:"yes_ask,omitempty"`       // legacy, may be cents
	NoAsk       *float64 `json:"no_ask,omitempty"`        // legacy
	YesAskDollars  string `json:"yes_ask_dollars,omitempty"`
	NoAskDollars   string `json:"no_ask_dollars,omitempty"`
}
