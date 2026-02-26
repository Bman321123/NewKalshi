package main

import (
	"bytes"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"
)

const (
	baseURL     = "https://api.elections.kalshi.com"
	eventsPath  = "/trade-api/v2/events"
	eventsQuery = "?status=open&with_nested_markets=true&limit=200"
)

// KalshiClient performs authenticated requests to the Kalshi Trade API v2.
type KalshiClient struct {
	BaseURL    string
	AccessKey  string
	PrivateKey *rsa.PrivateKey
	HTTP       *http.Client
}

// NewKalshiClient builds a client. privateKey must be non-nil.
func NewKalshiClient(accessKey string, privateKey *rsa.PrivateKey) *KalshiClient {
	return &KalshiClient{
		BaseURL:    baseURL,
		AccessKey:  accessKey,
		PrivateKey: privateKey,
		HTTP:       &http.Client{Timeout: 15 * time.Second},
	}
}

// GetEvents fetches open events with nested markets, following cursor until no more pages.
// On HTTP 429, returns (nil, 429, nil) so the caller can back off.
func (c *KalshiClient) GetEvents() (*GetEventsResponse, int, error) {
	var allEvents []KalshiEvent
	cursor := ""

	for {
		path := eventsPath + eventsQuery
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		req, err := http.NewRequest(http.MethodGet, c.BaseURL+path, nil)
		if err != nil {
			return nil, 0, err
		}
		c.setAuthHeaders(req, path)

		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, 0, err
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode == 429 {
			return nil, 429, nil
		}
		if resp.StatusCode != 200 {
			return nil, resp.StatusCode, fmt.Errorf("events request failed: %d %s", resp.StatusCode, string(body))
		}

		var page GetEventsResponse
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, 0, err
		}
		allEvents = append(allEvents, page.Events...)
		if page.Cursor == "" {
			break
		}
		cursor = page.Cursor
	}

	return &GetEventsResponse{Events: allEvents, Cursor: ""}, 0, nil
}

func (c *KalshiClient) setAuthHeaders(req *http.Request, pathWithQuery string) {
	// Sign path without query
	pathOnly := eventsPath
	if idx := bytes.IndexByte([]byte(pathWithQuery), '?'); idx >= 0 {
		pathOnly = pathWithQuery[:idx]
	}
	ts := time.Now().UnixMilli()
	sig, err := SignRequest(c.PrivateKey, ts, req.Method, pathOnly)
	if err != nil {
		log.Printf("sign error: %v", err)
		return
	}
	req.Header.Set("KALSHI-ACCESS-KEY", c.AccessKey)
	req.Header.Set("KALSHI-ACCESS-TIMESTAMP", strconv.FormatInt(ts, 10))
	req.Header.Set("KALSHI-ACCESS-SIGNATURE", sig)
	req.Header.Set("Accept", "application/json")
}
