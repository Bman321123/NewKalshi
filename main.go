package main

import (
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

//go:embed static
var staticFS embed.FS

func main() {
	_ = godotenv.Load() // optional .env
	accessKey := os.Getenv("KALSHI_ACCESS_KEY")
	pemStr := os.Getenv("KALSHI_PRIVATE_KEY")

	state := NewSafeState()
	arbState := NewSafeArbState()
	if accessKey != "" && pemStr != "" {
		pemStr = strings.ReplaceAll(pemStr, "\\n", "\n")
		key, err := LoadPrivateKeyFromPEM([]byte(pemStr))
		if err != nil {
			log.Fatalf("invalid KALSHI_PRIVATE_KEY: %v", err)
		}
		client := NewKalshiClient(accessKey, key)
		// Aggressive 1-second polling loop
		go func() {
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				resp, status, err := client.GetEvents()
				if status == 429 {
					log.Printf("rate limited (429); backing off 3s")
					time.Sleep(3 * time.Second)
					continue
				}
				if err != nil {
					log.Printf("GetEvents error: %v", err)
					continue
				}
				// Raw snapshot for legacy views (still keyed off simplified two-market view).
				// This is informational only; it does NOT drive the arbitrage logic.
				next := ParseEvents(resp)
				state.ReplaceAll(next)

				// Regex-Based Pairing Engine:
				// - Path 1: Universal Single-Market YES+NO hedge for every market.
				// - Path 2: Totals matcher (Over X vs Under X) via regex on market titles.
				// - Path 3: Spread matcher (+S vs -S) via regex on market titles.
				// Each pair is evaluated with full taker-fee math, and only profitable
				// opportunities (NetProfit > 0) are stored.
				arbs := buildArbitrageOpportunities(resp)
				arbState.ReplaceAll(arbs)
			}
		}()
	} else {
		log.Print("KALSHI_ACCESS_KEY / KALSHI_PRIVATE_KEY not set; serving UI with empty data. Add .env for live polling.")
	}

	// Static file server: serve embedded index.html at "/" with explicit
	// no-cache headers so that frontend changes are always visible.
	staticRoot, _ := fs.Sub(staticFS, "static")
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		f, err := staticRoot.Open("index.html")
		if err != nil {
			http.Error(w, "index.html not found", http.StatusInternalServerError)
			return
		}
		defer f.Close()
		_, _ = io.Copy(w, f)
	})

	http.HandleFunc("/api/raw", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		snap := state.Snapshot()
		if snap == nil {
			snap = []FourWayMarket{}
		}
		_ = json.NewEncoder(w).Encode(snap)
	})

	http.HandleFunc("/api/data", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		snap := arbState.Snapshot()
		if snap == nil {
			snap = []ArbitrageOpportunity{}
		} else {
			SortArbsByROIDesc(snap)
		}
		_ = json.NewEncoder(w).Encode(snap)
	})

	addr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		addr = ":" + p
	}
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}

// --- Regex-Based Pairing Engine ------------------------------------------------

// totalsRe matches "Over 215.5" / "Under 215.5" (case-insensitive) and captures the numeric threshold.
// Group 1: side ("over" or "under"); Group 2: numeric value as string.
var totalsRe = regexp.MustCompile(`(?i)(over|under)\s+(\d+(\.\d+)?)`)

// spreadRe matches point spreads like "+5.5" or "-7" embedded anywhere in the title.
// Group 1: signed numeric spread.
var spreadRe = regexp.MustCompile(`(?i)([+\-]\d+(?:\.\d+)?)`)

// buildArbitrageOpportunities runs the three safe paths over all events:
//   1. Single-Market YES+NO on every market (universal safe hedge).
//   2. Matched Totals: YES on Over X and YES on Under X where X matches exactly.
//   3. Matched Spreads: YES on +S and YES on -S where S matches exactly.
// Events whose titles or market titles contain time-based \"poison\" words are skipped.
func buildArbitrageOpportunities(resp *GetEventsResponse) []ArbitrageOpportunity {
	if resp == nil {
		return nil
	}
	now := time.Now().UTC().Unix()
	var out []ArbitrageOpportunity

	for _, ev := range resp.Events {
		// Basic category normalization.
		category := strings.TrimSpace(ev.Category)
		if category == "" {
			category = "Uncategorized"
		}

		// Time/date-based markets are hard to align (timeline risk), so we skip
		// any event whose title or market titles contain these substrings.
		if hasPoisonWords(ev) {
			continue
		}

		// PATH 1: Universal Single-Market Hedge (YES + NO on the same market).
		out = append(out, buildSingleMarketArbs(ev, category, now)...)

		// PATH 2: Totals matcher (Over X vs Under X, same X).
		out = append(out, buildMatchedTotalArbs(ev, category, now)...)

		// PATH 3: Spread matcher (+S vs -S, same |S|).
		out = append(out, buildMatchedSpreadArbs(ev, category, now)...)
	}

	return out
}

// hasPoisonWords returns true if the event title or any market title contains
// time-related substrings that make timeline alignment difficult for arbs.
func hasPoisonWords(ev KalshiEvent) bool {
	poison := []string{"before", "by ", "after", "until", "deadline"}
	check := func(s string) bool {
		l := strings.ToLower(s)
		for _, sub := range poison {
			if strings.Contains(l, sub) {
				return true
			}
		}
		return false
	}
	if check(ev.Title) {
		return true
	}
	for _, m := range ev.Markets {
		if check(m.Title) {
			return true
		}
	}
	return false
}

// buildSingleMarketArbs evaluates PATH 1 (Single-Market YES + NO) for every market.
// This is mathematically safe because a single market's YES and NO are mutually
// exclusive and exhaustive: one of them must settle at 100¢.
func buildSingleMarketArbs(ev KalshiEvent, category string, ts int64) []ArbitrageOpportunity {
	var out []ArbitrageOpportunity
	for _, m := range ev.Markets {
		yes := int64(marketAskCents(m, true))
		no := int64(marketAskCents(m, false))
		if yes <= 0 || no <= 0 {
			continue
		}
		// Fee math (in cents):
		// Fee = ceil(0.07 * Contracts * P * (1 - P) * 100), P = price in dollars.
		fee1 := CalculateTakerFeeCents(yes, 1)
		fee2 := CalculateTakerFeeCents(no, 1)
		cost1 := yes + fee1
		cost2 := no + fee2
		totalRisk := cost1 + cost2
		netProfit := int64(100) - totalRisk // Worst-case payout is always 100¢.
		// Strict positive-EV only: discard non-profitable or breakeven pairs
		// before computing ROI to minimize work and payload size.
		if netProfit <= 0 {
			continue
		}
		roi := float64(netProfit) / float64(totalRisk) * 100
		roi = math.Round(roi*100) / 100

		out = append(out, ArbitrageOpportunity{
			EventTicker:    ev.EventTicker,
			EventTitle:     ev.Title,
			Category:       category,
			ArbType:        "Single-Market",
			Leg1Market:     m.Title,
			Leg1Side:       "YES",
			Leg1AskCents:   yes,
			Leg1FeeCents:   fee1,
			Leg1CostCents:  cost1,
			Leg2Market:     m.Title,
			Leg2Side:       "NO",
			Leg2AskCents:   no,
			Leg2FeeCents:   fee2,
			Leg2CostCents:  cost2,
			TotalRiskCents: totalRisk,
			NetProfitCents: netProfit,
			ROIPercent:     roi,
			Timestamp:      ts,
		})
	}
	return out
}

// buildMatchedTotalArbs evaluates PATH 2 (Matched Totals YES + YES).
// We use a regex on the market title to find pairs like:
//   "Over 215.5"  and  "Under 215.5"
// extracting the numeric threshold (215.5) and pairing markets with the same value.
func buildMatchedTotalArbs(ev KalshiEvent, category string, ts int64) []ArbitrageOpportunity {
	type leg struct {
		title string
		side  string // "over" or "under"
		value float64
		yes   int64
	}
	byValue := make(map[float64][]leg)

	for _, m := range ev.Markets {
		match := totalsRe.FindStringSubmatch(m.Title)
		if len(match) < 3 {
			continue
		}
		side := strings.ToLower(match[1])
		valStr := match[2]
		v, err := strconv.ParseFloat(valStr, 64)
		if err != nil {
			continue
		}
		yes := int64(marketAskCents(m, true))
		if yes <= 0 {
			continue
		}
		byValue[v] = append(byValue[v], leg{
			title: m.Title,
			side:  side,
			value: v,
			yes:   yes,
		})
	}

	var out []ArbitrageOpportunity
	for _, legs := range byValue {
		var overs, unders []leg
		for _, lg := range legs {
			if lg.side == "over" {
				overs = append(overs, lg)
			} else if lg.side == "under" {
				unders = append(unders, lg)
			}
		}
		for _, o := range overs {
			for _, u := range unders {
				fee1 := CalculateTakerFeeCents(o.yes, 1)
				fee2 := CalculateTakerFeeCents(u.yes, 1)
				cost1 := o.yes + fee1
				cost2 := u.yes + fee2
				totalRisk := cost1 + cost2
				netProfit := int64(100) - totalRisk
				if netProfit <= 0 {
					continue
				}
				roi := float64(netProfit) / float64(totalRisk) * 100
				roi = math.Round(roi*100) / 100

				out = append(out, ArbitrageOpportunity{
					EventTicker:    ev.EventTicker,
					EventTitle:     ev.Title,
					Category:       category,
					ArbType:        "Matched Total",
					Leg1Market:     o.title,
					Leg1Side:       "YES",
					Leg1AskCents:   o.yes,
					Leg1FeeCents:   fee1,
					Leg1CostCents:  cost1,
					Leg2Market:     u.title,
					Leg2Side:       "YES",
					Leg2AskCents:   u.yes,
					Leg2FeeCents:   fee2,
					Leg2CostCents:  cost2,
					TotalRiskCents: totalRisk,
					NetProfitCents: netProfit,
					ROIPercent:     roi,
					Timestamp:      ts,
				})
			}
		}
	}
	return out
}

// buildMatchedSpreadArbs evaluates PATH 3 (Matched Spread YES + YES).
// Using spreadRe, we extract a signed number like +5.5 or -5.5 from each title,
// then pair markets whose spreads are exact opposites (same |S|, opposite sign).
func buildMatchedSpreadArbs(ev KalshiEvent, category string, ts int64) []ArbitrageOpportunity {
	type leg struct {
		title string
		val   float64 // signed spread
		yes   int64
	}
	// Group by absolute spread value.
	byAbs := make(map[float64][]leg)

	for _, m := range ev.Markets {
		match := spreadRe.FindStringSubmatch(m.Title)
		if len(match) < 2 {
			continue
		}
		valStr := match[1]
		v, err := strconv.ParseFloat(valStr, 64)
		if err != nil {
			continue
		}
		yes := int64(marketAskCents(m, true))
		if yes <= 0 {
			continue
		}
		abs := math.Abs(v)
		byAbs[abs] = append(byAbs[abs], leg{
			title: m.Title,
			val:   v,
			yes:   yes,
		})
	}

	var out []ArbitrageOpportunity
	for _, legs := range byAbs {
		var pos, neg []leg
		for _, lg := range legs {
			if lg.val > 0 {
				pos = append(pos, lg)
			} else if lg.val < 0 {
				neg = append(neg, lg)
			}
		}
		for _, p := range pos {
			for _, n := range neg {
				fee1 := CalculateTakerFeeCents(p.yes, 1)
				fee2 := CalculateTakerFeeCents(n.yes, 1)
				cost1 := p.yes + fee1
				cost2 := n.yes + fee2
				totalRisk := cost1 + cost2
				netProfit := int64(100) - totalRisk
				if netProfit <= 0 {
					continue
				}
				roi := float64(netProfit) / float64(totalRisk) * 100
				roi = math.Round(roi*100) / 100

				out = append(out, ArbitrageOpportunity{
					EventTicker:    ev.EventTicker,
					EventTitle:     ev.Title,
					Category:       category,
					ArbType:        "Matched Spread",
					Leg1Market:     p.title,
					Leg1Side:       "YES",
					Leg1AskCents:   p.yes,
					Leg1FeeCents:   fee1,
					Leg1CostCents:  cost1,
					Leg2Market:     n.title,
					Leg2Side:       "YES",
					Leg2AskCents:   n.yes,
					Leg2FeeCents:   fee2,
					Leg2CostCents:  cost2,
					TotalRiskCents: totalRisk,
					NetProfitCents: netProfit,
					ROIPercent:     roi,
					Timestamp:      ts,
				})
			}
		}
	}
	return out
}

