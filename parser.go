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
		// Poison-word filter: drop time/date-based events (hard to align for arbs).
		eventLower := strings.ToLower(ev.Title)
		aLower := strings.ToLower(a.Title)
		bLower := strings.ToLower(b.Title)
		var skip bool
		for _, sub := range []string{"before", "by ", "after", "until", "deadline"} {
			if strings.Contains(eventLower, sub) || strings.Contains(aLower, sub) || strings.Contains(bLower, sub) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		category := strings.TrimSpace(ev.Category)
		if category == "" {
			category = "Uncategorized"
		}
		fw := FourWayMarket{
			EventTicker:       ev.EventTicker,
			EventTitle:        ev.Title,
			Category:          category,
			MutuallyExclusive: ev.MutuallyExclusive,
			MarketATitle:      a.Title,
			MarketATicker:     a.Ticker,
			MarketAYesAsk:     marketAskCents(a, true),
			MarketANoAsk:      marketAskCents(a, false),
			MarketBTitle:      b.Title,
			MarketBTicker:     b.Ticker,
			MarketBYesAsk:     marketAskCents(b, true),
			MarketBNoAsk:      marketAskCents(b, false),
			LastUpdatedAt:     time.Now().UTC(),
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
