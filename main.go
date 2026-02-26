package main

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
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
				next := ParseEvents(resp)
				state.ReplaceAll(next)
			}
		}()
	} else {
		log.Print("KALSHI_ACCESS_KEY / KALSHI_PRIVATE_KEY not set; serving UI with empty data. Add .env for live polling.")
	}

	// Static file server: serve from embedded static/ (index.html at /)
	staticRoot, _ := fs.Sub(staticFS, "static")
	http.Handle("/", http.FileServer(http.FS(staticRoot)))

	http.HandleFunc("/api/data", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		snap := state.Snapshot()
		if snap == nil {
			snap = []FourWayMarket{}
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
