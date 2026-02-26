# Kalshi Four-Way Opportunities (V1)

High-performance, concurrent data extraction and visualization for the **Kalshi Trade API v2**. Fetches open events with nested markets, keeps only events that have **exactly two active markets** (four tradable opportunities: A YES, A NO, B YES, B NO), and serves them to a dark-mode web UI.

**No trading or arbitrage logic** — data fetch, filter, and display only.

## Requirements

- **Go 1.21+**
- Kalshi API key (RSA key pair) from [Kalshi Account → API Keys](https://kalshi.com/account/api-keys).

## Setup

### 1. Clone or copy the project

```bash
cd /path/to/NewKalshi
```

### 2. Environment variables (.env)

Create a `.env` file in the project root (or export variables in your shell):

```bash
cp .env.example .env
# Edit .env and set:
#   KALSHI_ACCESS_KEY  = your API key ID
#   KALSHI_PRIVATE_KEY = full PEM of your RSA private key
```

- **KALSHI_ACCESS_KEY**: The key ID from Kalshi (e.g. `a1b2c3d4-...`).
- **KALSHI_PRIVATE_KEY**: The entire PEM block. If you paste it on one line, use `\n` for newlines:
  ```env
  KALSHI_PRIVATE_KEY="-----BEGIN RSA PRIVATE KEY-----\nMIIE...\n-----END RSA PRIVATE KEY-----"
  ```
  The app also loads from `.env` via `godotenv`, so you can keep the key in `.env` and run the binary from this directory.

### 3. Build and run

```bash
go mod download
go build -o kalshi-fourway .
./kalshi-fourway
```

Or run without building:

```bash
go run .
```

By default the server listens on **:8080**. Set `PORT` to change it (e.g. `PORT=3000 ./kalshi-fourway`).

- **Web UI**: http://localhost:8080/
- **JSON API**: http://localhost:8080/api/data

## Behavior

- **Polling**: Requests `GET /trade-api/v2/events?status=open&with_nested_markets=true` every **1 second**. On **HTTP 429**, the client backs off for 3 seconds and then continues.
- **Filter (4-opportunity rule)**: Only events with **exactly two active markets** are kept. Each market contributes a YES ask and a NO ask (in cents).
- **State**: Filtered results are stored in memory behind a read-write mutex. The HTTP server reads a snapshot of this state for `/api/data` without blocking the poller.

## Project layout

| File | Purpose |
|------|--------|
| `main.go` | Entrypoint, 1s ticker loop, HTTP server, embedded static files |
| `models.go` | `FourWayMarket` struct, `SafeState` (map + RWMutex) |
| `kalshi_types.go` | Kalshi API response types (`GetEventsResponse`, `KalshiEvent`, `KalshiMarket`) |
| `auth.go` | RSA-PSS SHA256 request signing for Kalshi headers |
| `client.go` | Authenticated HTTP client, pagination, 429 handling |
| `parser.go` | Gatekeeper: filter events to exactly 2 active markets, extract ask cents |
| `static/index.html` | Dark-mode table UI; polls `/api/data` every 1s |

## License

Use as you like; no warranty.
