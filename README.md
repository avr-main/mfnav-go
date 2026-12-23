# mfnav

An unofficial Go SDK for the [mfnav.in API](https://mfnav.in).

> **Note:** This library is an independent, unofficial client. It is not affiliated with or endorsed by mfnav.in or AMFI.

`mfnav` accesses Indian mutual fund metadata, SEBI categories, daily NAV snapshots, historical NAV series and calculated fund metrics. The SDK uses only the Go standard library and has zero third-party dependencies.

## Features

- **8 typed endpoint builders** across categories, dates, funds and NAV history, plus a low-level `Client.Get` builder for new or custom paths.
- **Idiomatic Go design** with `context.Context`, functional options, immutable value-receiver builders and zero external dependencies.
- **Lazy pagination** with `Do` (single page), `Iter` (`iter.Seq2` iterator) and `All` (full collection).
- **Resilient HTTP transport** with configurable timeouts, response-size caps, exponential backoff with full jitter and `Retry-After` support.
- **Structured errors** with `*APIError` inspection (`errors.As` and `errors.AsType`) and HTTP and SDK sentinel errors (`errors.Is`).
- **Concurrency safety** across `Client`, service structs and request builders.

## Requirements

- Go 1.26 or later (uses `iter.Seq2`, `math/rand/v2` and `errors.AsType`).
- No API key or authentication header is required.

## Installation

```bash
go get github.com/avr-main/mfnav-go
```

## Quickstart

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/avr-main/mfnav-go"
)

func main() {
	client, err := mfnav.NewClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	fund, err := client.Funds.Get("100641").Do(ctx)
	if err != nil {
		if errors.Is(err, mfnav.ErrNotFound) {
			log.Print("fund not found")
			return
		}
		if apiErr, ok := errors.AsType[*mfnav.APIError](err); ok {
			log.Printf("api status %d: %s", apiErr.StatusCode, apiErr.Message)
			return
		}
		log.Fatal(err)
	}

	fmt.Printf("%d: %s (%s)\n", fund.SchemeCode, fund.SchemeName, fund.FundHouse)
}
```

## Configuration

Construct a validated `*Client` with `NewClient` and functional options:

```go
client, err := mfnav.NewClient(
	mfnav.WithTimeout(15*time.Second),
	mfnav.WithRetries(5),
	mfnav.WithBackoff(250*time.Millisecond, 10*time.Second),
	mfnav.WithResponseSizeMB(20),
	mfnav.WithUserAgent("my-app/1.0"),
)
```

| Option                      | Default                | Valid Range / Rules                                                |
| --------------------------- | ---------------------- | ------------------------------------------------------------------ |
| `WithBaseURL(rawURL)`       | `https://mfnav.in`     | `http` or `https` URL with host, no credentials, query or fragment |
| `WithHTTPClient(hc)`        | Default `*http.Client` | Must not be `nil`, do not modify `hc` after passing                |
| `WithTimeout(d)`            | `30s`                  | `100ms` through `5m`                                               |
| `WithUserAgent(ua)`         | `mfnav-go/<Version>`   | 1–256 printable ASCII bytes with balanced parentheses              |
| `WithRetries(n)`            | `3`                    | `0` through `10` (`0` disables retries)                            |
| `WithBackoff(initial, max)` | `500ms`, `30s`         | `50ms` through `5m`, `initial` must not be more than `max`         |
| `WithResponseSizeMB(mb)`    | `10`                   | `1` through `128` MiB                                              |

To bypass option validation, start from `DefaultConfig()` and call `NewClientWithConfig(&cfg)`.

## Services and Endpoints

| Service / Root      | Methods  | Endpoints                                               |
| ------------------- | -------- | ------------------------------------------------------- |
| `Client.Categories` | `List`   | `/api/categories/`                                      |
|                     | `Funds`  | `/api/categories/{id_or_slug}/funds`                    |
|                     |          |                                                         |
| `Client.Dates`      | `Latest` | `/api/date/latest`                                      |
|                     | `NAVs`   | `/api/date` and `/api/date/{nav_date}`                  |
|                     |          |                                                         |
| `Client.Funds`      | `Search` | `/api/funds/search`                                     |
|                     | `Get`    | `/api/funds/{scheme_code}` and `/api/funds/{isin_code}` |
|                     | `Plan`   | `/api/funds/{plan}` and `/api/funds/{plan}/{option}`    |
|                     |          |                                                         |
| `Client.NAV`        | `Get`    | `/api/nav/{scheme_code}` and `/api/nav/{isin_code}`     |
|                     |          |                                                         |
| Root `Client`       | `Get`    | `/{path}`                                               |

`Categories.List` preserves the trailing slash on `/api/categories/` (the server also exposes `/api/categories/count/` as an identical alias). `Dates.NAVs` targets `/api/date` by default and switches to `/api/date/{nav_date}` when `.Date(d)` is chained. `Funds.Plan` switches to `/api/funds/{plan}/{option}` when `.Option(opt)` is chained.

## Usage Examples

### Fund Search and Plan Listings

```go
page, err := client.Funds.Search().
	Query("SBI").
	Category("Debt Scheme").
	PageSize(20).
	Do(ctx)

directGrowth, err := client.Funds.Plan("direct").
	Option("growth").
	PageSize(100).
	Do(ctx)
```

### Pagination with `Iter` and `All`

Paginated builders expose `Do`, `Iter` and `All`:

```go
// Stream historical NAV rows lazily across pages. Iter defaults to 10000 rows per page.
for point, err := range client.NAV.Get("100641").StartDate("2026-01-01").Iter(ctx) {
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(point.NAVDate, point.NAV)
}

// Fetch all active funds in one category into one slice.
funds, err := client.Categories.Funds("equity-scheme-large-cap-fund").
	ActiveOnly(true).
	All(ctx)
```

> **Note:** Each fetched page counts as one request against the per-IP rate limit of `120` requests per minute. If a page request fails during `All`, `All` discards partial results and returns `nil` and the error.

### Scheme Codes and Shared ISINs

`Funds.Get` and `NAV.Get` accept an AMFI scheme code as a string or an ISIN. When a shared ISIN maps to two or more schemes with no single active scheme, the API responds with HTTP `409` (`ErrConflict`):

```go
fund, err := client.Funds.Get("INF200K01LJ4").Do(ctx)
if errors.Is(err, mfnav.ErrConflict) {
	if apiErr, ok := errors.AsType[*mfnav.APIError](err); ok {
		fmt.Printf("ambiguous ISIN detail: %s\n", apiErr.Detail)
	}
}
```

### Daily NAV Snapshots

```go
latest, err := client.Dates.Latest().Do(ctx)
if err != nil {
	log.Fatal(err)
}

snapshot, err := client.Dates.NAVs().
	Date(latest.LatestNAVDate).
	PageSize(500).
	Do(ctx)
```

### Low-Level Requests

Use `Client.Get` for endpoints without a typed builder (for example, `/api/categories/count/`):

```go
var counts struct {
	Results []mfnav.Category `json:"results"`
}
err := client.Get("/api/categories/count/").Do(ctx, &counts)
```

## Errors

Local validation and response-size failures wrap SDK sentinel errors:

- `ErrInvalidConfig` — invalid client configuration in `NewClient` or `NewClientWithConfig`.
- `ErrInvalidArgument` — invalid request parameters, `nil` context or zero-value builder.
- `ErrResponseTooLarge` — a `2xx` response body is larger than the configured size limit.

Non-`2xx` HTTP responses return `*APIError`, which matches HTTP sentinel errors with `errors.Is`:

- `ErrBadRequest` (400)
- `ErrUnauthorized` (401)
- `ErrForbidden` (403)
- `ErrNotFound` (404)
- `ErrConflict` (409)
- `ErrUnprocessableContent` (422)
- `ErrTooManyRequests` (429)
- `ErrServer` (5xx)

Inspect response details (`StatusCode`, `Message`, `Detail`, `RetryAfter`, `Body`) with `errors.As` or `errors.AsType[*APIError]`.

## Retries and Concurrency

- **Retries:** All mfnav.in endpoints use HTTP `GET`. `Client` retries retryable transport errors and `5xx` responses with exponential backoff and full jitter (waiting for `Retry-After` capped at the maximum backoff when set on `5xx`). On `429` responses, `Client` obeys a positive `Retry-After` delay when it is not more than the maximum backoff, skips retries when `Retry-After` is more than the maximum backoff and uses exponential backoff with full jitter when `Retry-After` is omitted. `Client` does not retry canceled contexts or permanent TLS errors.
- **Concurrency:** Reuse one `*Client` across goroutines to share HTTP connection pools. `Client`, service structs and request builders are safe for concurrent use by multiple goroutines.

## Important API Notes

- **Data source and attribution:** Raw NAV and scheme data originate from AMFI for informational purposes only. Verify figures with AMFI or the relevant AMC before you act on those figures. mfnav.in calculates and reserves `DailyMetrics` and `CategoryMetrics`, and AMFI does not publish them. Ask mfnav.in before bulk redistribution or commercial use of those calculated metrics.
- **Units:** `AverageAUMLakhs` on `FundDetail` is in INR lakhs (`100` lakhs equals `1` INR crore). Return, drawdown, volatility and VaR values in `DailyMetrics` and `CategoryMetrics` are decimal fractions (`0.1234` equals `12.34%`). `DayChangePct` and `LatestDayChangePct` are in percent.
- **Omitted and null fields:** Uncomputed metrics in `DailyMetrics` and `CategoryMetricStats` are omitted from JSON and decode as `nil`. On non-trading dates, `Dates.NAVs` responds with HTTP `200` and an empty `Data` slice (`Total == 0`).
- **Rate limits:** The mfnav.in API enforces a per-IP limit of `120` requests per minute.
