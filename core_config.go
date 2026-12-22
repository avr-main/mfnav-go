package mfnav

import (
	"math"
	"net/http"
	"time"
)

// Version is the semantic version of the mfnav-go SDK.
const Version = "0.1.0"

// DefaultBaseURL is the production base URL for the mfnav.in API.
const DefaultBaseURL = "https://mfnav.in"

// Default configuration values for [DefaultConfig] and [NewClient].
const (
	defaultTimeout        = 30 * time.Second
	defaultRetries        = 3
	defaultBackoffInitial = 500 * time.Millisecond
	defaultBackoffMax     = 30 * time.Second
	defaultResponseSizeMB = 10
	defaultUserAgent      = "mfnav-go/" + Version
)

// Validation bounds for functional [Option] values.
const (
	minTimeout = 100 * time.Millisecond
	maxTimeout = 5 * time.Minute

	minRetries = 0
	maxRetries = 10

	minBackoff = 50 * time.Millisecond
	maxBackoff = 5 * time.Minute

	minResponseSizeMB = 1
	maxResponseSizeMB = 128

	maxUserAgentLength = 256

	bytesPerMiB int64 = 1 << 20
)

// ClientConfig holds settings that construct a [*Client].
// Start from [DefaultConfig] when you call [NewClientWithConfig].
type ClientConfig struct {
	// BaseURL is the base URL for the mfnav.in API.
	BaseURL string

	// HTTPClient is an optional custom [*http.Client] that sends API requests.
	// If HTTPClient is nil, the SDK constructs a default [*http.Client] with Timeout.
	// Do not modify HTTPClient after you construct a [*Client].
	HTTPClient *http.Client

	// Timeout is the per-request HTTP timeout.
	// If HTTPClient is non-nil, [NewClientWithConfig] ignores Timeout.
	// Pass [WithTimeout] to [NewClient] to override Timeout on a custom [*http.Client].
	Timeout time.Duration

	// timeoutSet records whether [WithTimeout] explicitly set Timeout so [NewClient] overrides a custom [*http.Client] timeout.
	timeoutSet bool

	// UserAgent is the User-Agent header value sent on each API request.
	UserAgent string

	// Retries is the maximum number of retries after a retryable failure.
	// Set Retries to 0 to disable retries.
	Retries int

	// BackoffInitial is the initial delay for exponential retry backoff.
	BackoffInitial time.Duration

	// BackoffMax is the maximum delay for exponential backoff and server Retry-After waits.
	BackoffMax time.Duration

	// ResponseSizeMB is the maximum response size in MiB read per request.
	// If ResponseSizeMB is zero or negative, response size is unlimited.
	ResponseSizeMB int
}

// DefaultConfig returns a [ClientConfig] set to the recommended SDK defaults.
func DefaultConfig() ClientConfig {
	return ClientConfig{
		BaseURL:        DefaultBaseURL,
		Timeout:        defaultTimeout,
		UserAgent:      defaultUserAgent,
		Retries:        defaultRetries,
		BackoffInitial: defaultBackoffInitial,
		BackoffMax:     defaultBackoffMax,
		ResponseSizeMB: defaultResponseSizeMB,
	}
}

// responseBytes converts ResponseSizeMB to bytes.
// If ResponseSizeMB is zero or negative, responseBytes returns 0.
// If the byte count overflows int64, responseBytes returns math.MaxInt64 - 1 so readResponse can add 1 safely.
func (cfg *ClientConfig) responseBytes() int64 {
	if cfg.ResponseSizeMB <= 0 {
		return 0
	}
	// Reserve 1 byte less than math.MaxInt64 because readResponse passes maxResponseBytes+1 to io.LimitReader.
	const maxSafeResponseSizeMB = (math.MaxInt64 - 1) / bytesPerMiB
	if int64(cfg.ResponseSizeMB) > maxSafeResponseSizeMB {
		return math.MaxInt64 - 1
	}
	return int64(cfg.ResponseSizeMB) * bytesPerMiB
}
