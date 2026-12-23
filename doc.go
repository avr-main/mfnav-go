// Package mfnav is an unofficial Go client for the mfnav.in API.
// This package is not affiliated with or endorsed by mfnav.in or AMFI.
// The client accesses Indian mutual funds, SEBI categories, daily NAV snapshots,
// historical NAV series and calculated metrics.
//
// # Client Construction
//
// Construct a validated [*Client] with [NewClient] and optional [Option] overrides.
// The mfnav.in API requires no API key or authentication header.
// To override settings without running option validators, start from [DefaultConfig] and call
// [NewClientWithConfig].
// A zero-value [Client] is not usable.
//
// Functional options configure transport behavior:
//
//   - [WithBaseURL] overrides [DefaultBaseURL].
//   - [WithHTTPClient] supplies a custom [*net/http.Client].
//   - [WithTimeout] sets the per-request HTTP timeout (default 30s).
//   - [WithUserAgent] overrides the User-Agent header.
//   - [WithRetries] sets retry attempts after a retryable failure (default 3).
//   - [WithBackoff] sets initial and maximum backoff delays (default 500ms and 30s).
//   - [WithResponseSizeMB] sets the maximum response size read per request (default 10 MiB).
//
// # Concurrency
//
// A [Client] is safe for concurrent use by multiple goroutines after construction.
// Reuse one [*Client] across the application to share HTTP connection pools.
// Service structs and request builders are also safe for concurrent use by multiple goroutines.
// Do not modify a custom [*net/http.Client] after you pass that client to [NewClient] or
// [NewClientWithConfig].
//
// # Services and Endpoints
//
// Access endpoint groups through service fields on [*Client] or [Client.Get]:
//
//   - [Client.Categories] groups SEBI category listings and per-category fund listings.
//   - [Client.Dates] groups the latest NAV date and daily NAV snapshots across all schemes.
//   - [Client.Funds] groups fund search, scheme details, calculated metrics and plan listings.
//   - [Client.NAV] groups historical NAV series for one scheme by scheme code or ISIN.
//   - [Client.Get] sends low-level GET requests to paths without a typed builder.
//
// Construct each request builder through a service or client method and send the request with Do.
// Zero-value service structs and request builders are not usable.
//
// [FundsService.Get] and [NAVService.Get] accept an AMFI scheme code as a string or an ISIN.
// If a shared ISIN maps to two or more schemes with no single active scheme, the server responds
// with HTTP 409 ([ErrConflict]) and candidate codes in [APIError.Detail].
// On non-trading dates, [DatesService.NAVs] returns a [*DateNAVPage] with an empty Data slice.
//
// # Pagination
//
// Paginated endpoints return [*ResultsPage], [*DateNAVPage] or [*NAVHistoryPage] from Do.
// Each page struct exposes HasNext, and each paginated builder exposes Do, Iter and All:
//
//   - Do fetches one page (default 250 items per page).
//   - Iter returns a lazy [iter.Seq2] sequence and defaults to the maximum page size
//     when unset (500 for fund listings, 10000 for NAV data).
//   - All fetches all matching items from page 1 at the maximum page size.
//
// [CategoriesService.List] is unpaginated and returns all entries from Do or Iter.
// If a page request fails during All, All discards partial results and returns nil and the error.
//
// # Retries and Timeouts
//
// All mfnav.in API endpoints use HTTP GET and enforce a per-IP limit of 120 requests per minute.
// On retryable transport errors and HTTP 5xx responses, [*Client] retries a maximum of 3 times by
// default with exponential backoff and full jitter.
// When an HTTP 5xx response includes Retry-After, [*Client] waits for that delay limited to the
// configured maximum backoff.
// When an HTTP 429 response includes a positive Retry-After delay not more than the maximum
// backoff, [*Client] waits and retries.
// When Retry-After on HTTP 429 is more than the maximum backoff, [*Client] does not retry.
// When an HTTP 429 response omits Retry-After, [*Client] retries with exponential backoff and full
// jitter.
// [*Client] does not retry requests with a canceled context or permanent TLS errors.
//
// # Errors
//
// Local validation and size-limit failures wrap SDK sentinel errors that match with [errors.Is]:
//
//   - [ErrInvalidConfig] for invalid client configuration.
//   - [ErrInvalidArgument] for invalid request parameters, nil contexts or zero-value builders.
//   - [ErrResponseTooLarge] for 2xx response bodies larger than the configured size limit.
//
// Non-2xx HTTP responses return an [*APIError].
// Inspect response metadata with [errors.As] or [errors.AsType] for [*APIError].
// Match HTTP status categories with [errors.Is] against [ErrBadRequest], [ErrUnauthorized],
// [ErrForbidden], [ErrNotFound], [ErrConflict], [ErrUnprocessableContent], [ErrTooManyRequests] or
// [ErrServer].
//
// # Data Units and Attribution
//
// Raw NAV and scheme data originate from AMFI for informational purposes only.
// Verify figures with AMFI or the relevant AMC before you act on those figures.
// mfnav.in calculates and reserves [DailyMetrics] and [CategoryMetrics], and AMFI does not publish
// them.
// Ask mfnav.in before bulk redistribution or commercial use of those calculated metrics.
//
// AverageAUMLakhs on [FundDetail] is in INR lakhs (100 lakhs equals 1 INR crore).
// Return, drawdown, volatility and VaR values in [DailyMetrics] and [CategoryMetrics] are decimal
// fractions where 0.1234 equals 12.34%.
// DayChangePct and LatestDayChangePct are in percent.
//
// # Quickstart
//
// Construct one [*Client] and call endpoint builders:
//
//	client, err := mfnav.NewClient()
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	fund, err := client.Funds.Get("100641").Do(ctx)
//	if err != nil {
//		if errors.Is(err, mfnav.ErrNotFound) {
//			log.Print("fund not found")
//			return
//		}
//		if apiErr, ok := errors.AsType[*mfnav.APIError](err); ok {
//			log.Printf("api status %d: %s", apiErr.StatusCode, apiErr.Message)
//			return
//		}
//		log.Fatal(err)
//	}
//	fmt.Println(fund.SchemeCode, fund.SchemeName)
package mfnav
