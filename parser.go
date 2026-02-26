package main

import (
	"strconv"
	"strings"
	"time"
)

// ParseEvents keeps events with exactly two markets (e.g. sports moneyline: side A vs side B).
// Each market has two options to buy (YES and NO). We show all such events with their ask prices.
func ParseEvents(resp *GetEventsResponse) map[string]FourWayMarket {
	out := make(map[string]FourWayMarket)
	if resp == nil {
		return out
	}
	for i := range resp.Events {
		ev := &resp.Events[i]
		// Exactly 2 markets = two moneyline sides (e.g. Lakers win, Heat win). No status filter so all games show.
		if len(ev.Markets) != 2 {
			continue
		}
		a, b := ev.Markets[0], ev.Markets[1]
		fw := FourWayMarket{
			EventTicker:   ev.EventTicker,
			EventTitle:    ev.Title,
			MarketATitle:  a.Title,
			MarketATicker: a.Ticker,
			MarketAYesAsk: marketAskCents(a, true),
			MarketANoAsk:  marketAskCents(a, false),
			MarketBTitle:  b.Title,
			MarketBTicker: b.Ticker,
			MarketBYesAsk: marketAskCents(b, true),
			MarketBNoAsk:  marketAskCents(b, false),
			LastUpdatedAt: time.Now().UTC(),
		}
		out[ev.EventTicker] = fw
	}
	return out
}

// marketAskCents returns the ask price in cents for the given market side.
// Prefers *_dollars string (convert to cents); falls back to yes_ask/no_ask number.
func marketAskCents(m KalshiMarket, yes bool) int {
	if yes {
		if m.YesAskDollars != "" {
			return dollarsToCents(m.YesAskDollars)
		}
		if m.YesAsk != nil {
			return int(*m.YesAsk)
		}
		return 0
	}
	if m.NoAskDollars != "" {
		return dollarsToCents(m.NoAskDollars)
	}
	if m.NoAsk != nil {
		return int(*m.NoAsk)
	}
	return 0
}

func dollarsToCents(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int(f*100 + 0.5)
}
