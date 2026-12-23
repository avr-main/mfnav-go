package mfnav

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client is an HTTP client for the mfnav.in API.
// A zero-value Client is not usable.
// Construct a Client with [NewClient] or [NewClientWithConfig].
// A Client is safe for concurrent use by multiple goroutines after construction.
type Client struct {
	baseURL          string
	httpClient       *http.Client
	userAgent        string
	retries          int
	backoffInitial   time.Duration
	backoffMax       time.Duration
	maxResponseBytes int64

	// Categories groups SEBI category endpoints.
	Categories *CategoriesService

	// Dates groups latest NAV date and daily snapshot endpoints.
	Dates *DatesService

	// Funds groups mutual fund search, detail and plan-listing endpoints.
	Funds *FundsService

	// NAV groups historical NAV endpoints for mutual fund schemes.
	NAV *NAVService
}

// NewClient constructs a validated [*Client] with optional [Option] overrides.
// The mfnav.in API does not require an API key or authentication header.
// NewClient ignores nil entries in opts.
// If an option is invalid, NewClient returns an error that wraps [ErrInvalidConfig].
func NewClient(opts ...Option) (*Client, error) {
	cfg := DefaultConfig()
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}
	return newClientFromConfig(cfg), nil
}

// NewClientWithConfig constructs a [*Client] directly from cfg and does not run option validators.
// Start from [DefaultConfig] before you override individual fields on cfg.
// If cfg is nil, NewClientWithConfig returns an error that wraps [ErrInvalidConfig].
func NewClientWithConfig(cfg *ClientConfig) (*Client, error) {
	if cfg == nil {
		return nil, fmt.Errorf("%w: client config must not be nil", ErrInvalidConfig)
	}
	return newClientFromConfig(*cfg), nil
}

// newClientFromConfig copies cfg into an immutable [*Client].
func newClientFromConfig(cfg ClientConfig) *Client {
	var hc *http.Client
	switch {
	case cfg.HTTPClient == nil:
		hc = &http.Client{Timeout: cfg.Timeout}
	case cfg.timeoutSet:
		// Copy the supplied http.Client so caller fields stay unchanged.
		copied := *cfg.HTTPClient
		copied.Timeout = cfg.Timeout
		hc = &copied
	default:
		hc = cfg.HTTPClient
	}
	nc := &Client{
		baseURL:          cfg.BaseURL,
		httpClient:       hc,
		userAgent:        cfg.UserAgent,
		retries:          cfg.Retries,
		backoffInitial:   cfg.BackoffInitial,
		backoffMax:       cfg.BackoffMax,
		maxResponseBytes: cfg.responseBytes(),
	}
	nc.Categories = &CategoriesService{client: nc}
	nc.Dates = &DatesService{client: nc}
	nc.Funds = &FundsService{client: nc}
	nc.NAV = &NAVService{client: nc}
	return nc
}

// Option configures a [*Client] during construction in [NewClient].
// If an option value is invalid, Option returns an error that wraps [ErrInvalidConfig].
type Option func(*ClientConfig) error

// WithBaseURL overrides the API base URL. The default is [DefaultBaseURL].
// The URL must use the http or https scheme, include a host and omit credentials, query parameters and fragments.
// If rawURL is invalid, WithBaseURL returns an error that wraps [ErrInvalidConfig].
func WithBaseURL(rawURL string) Option {
	return func(cfg *ClientConfig) error {
		// Trim only ASCII spaces so control characters fail URL validation.
		rawURL = strings.Trim(rawURL, " ")
		if rawURL == "" {
			return fmt.Errorf("%w: base URL is empty", ErrInvalidConfig)
		}
		parsedURL, err := url.Parse(rawURL)
		if err != nil {
			return fmt.Errorf("%w: invalid base URL: %w", ErrInvalidConfig, err)
		}
		if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
			return fmt.Errorf("%w: base URL protocol must be http or https (got %q)", ErrInvalidConfig, parsedURL.Scheme)
		}
		if parsedURL.Host == "" || parsedURL.Hostname() == "" {
			return fmt.Errorf("%w: base URL must include a host", ErrInvalidConfig)
		}
		if parsedURL.User != nil {
			return fmt.Errorf("%w: base URL must not include credentials", ErrInvalidConfig)
		}
		if parsedURL.ForceQuery || parsedURL.RawQuery != "" {
			return fmt.Errorf("%w: base URL must not include query parameters", ErrInvalidConfig)
		}
		if parsedURL.Fragment != "" {
			return fmt.Errorf("%w: base URL must not include fragments", ErrInvalidConfig)
		}
		parsedURL.Path = strings.TrimRight(parsedURL.Path, "/")
		cfg.BaseURL = parsedURL.String()
		return nil
	}
}

// WithHTTPClient supplies a custom [*http.Client] for API requests.
// If you also pass [WithTimeout], [NewClient] uses a shallow copy of hc with that timeout.
// If hc is nil, WithHTTPClient returns an error that wraps [ErrInvalidConfig].
// Do not modify hc after you pass hc to [NewClient].
func WithHTTPClient(hc *http.Client) Option {
	return func(cfg *ClientConfig) error {
		if hc == nil {
			return fmt.Errorf("%w: HTTP client must not be nil", ErrInvalidConfig)
		}
		cfg.HTTPClient = hc
		return nil
	}
}

// WithTimeout sets the per-request HTTP timeout. The default is 30s.
// Valid values are 100ms through 5m.
// If timeout is out of range, WithTimeout returns an error that wraps [ErrInvalidConfig].
func WithTimeout(timeout time.Duration) Option {
	return func(cfg *ClientConfig) error {
		if timeout < minTimeout || timeout > maxTimeout {
			return fmt.Errorf("%w: timeout must be between %s and %s (got %s)", ErrInvalidConfig, minTimeout, maxTimeout, timeout)
		}
		cfg.Timeout = timeout
		// Record explicit configuration so NewClient overrides a custom http.Client timeout.
		cfg.timeoutSet = true
		return nil
	}
}

// WithUserAgent overrides the User-Agent header sent on API requests.
// ua must contain 1 through 256 printable ASCII characters (0x20 through 0x7E) with balanced comment parentheses.
// If ua contains control characters, newlines, non-ASCII bytes or a trailing escape, WithUserAgent returns an error that wraps [ErrInvalidConfig].
func WithUserAgent(ua string) Option {
	return func(cfg *ClientConfig) error {
		// Trim only ASCII spaces so control characters fail validation.
		ua = strings.Trim(ua, " ")
		if ua == "" {
			return fmt.Errorf("%w: user agent must not be empty", ErrInvalidConfig)
		}
		if len(ua) > maxUserAgentLength {
			return fmt.Errorf("%w: user agent length must not be more than %d bytes (got %d)", ErrInvalidConfig, maxUserAgentLength, len(ua))
		}
		depth := 0
		escaped := false
		for i := 0; i < len(ua); i++ {
			char := ua[i]
			if char < 0x20 || char > 0x7e {
				return fmt.Errorf("%w: user agent must contain only printable ASCII characters", ErrInvalidConfig)
			}
			if escaped {
				escaped = false
				continue
			}
			// As specified in RFC 9110, backslash escapes are valid only inside comment parentheses.
			if char == '\\' && depth > 0 {
				escaped = true
				continue
			}
			switch char {
			case '(':
				depth++
			case ')':
				depth--
				if depth < 0 {
					return fmt.Errorf("%w: user agent has unbalanced parentheses", ErrInvalidConfig)
				}
			}
		}
		if escaped {
			return fmt.Errorf("%w: user agent ends with a trailing escape character", ErrInvalidConfig)
		}
		if depth != 0 {
			return fmt.Errorf("%w: user agent has unbalanced parentheses", ErrInvalidConfig)
		}
		cfg.UserAgent = ua
		return nil
	}
}

// WithRetries sets the maximum number of retries after a retryable failure. The default is 3.
// Valid values are 0 through 10. A value of 0 disables retries.
// If retries is out of range, WithRetries returns an error that wraps [ErrInvalidConfig].
func WithRetries(retries int) Option {
	return func(cfg *ClientConfig) error {
		if retries < minRetries || retries > maxRetries {
			return fmt.Errorf("%w: max retries must be between %d and %d (got %d)", ErrInvalidConfig, minRetries, maxRetries, retries)
		}
		cfg.Retries = retries
		return nil
	}
}

// WithBackoff sets the initial and maximum delays for retry backoff.
// Defaults are 500ms for initial and 30s for maxDelay.
// Each delay must be between 50ms and 5m, and initial must not be more than maxDelay.
// If a delay is invalid, WithBackoff returns an error that wraps [ErrInvalidConfig].
func WithBackoff(initial, maxDelay time.Duration) Option {
	return func(cfg *ClientConfig) error {
		if initial < minBackoff || initial > maxBackoff {
			return fmt.Errorf("%w: initial backoff must be between %s and %s (got %s)", ErrInvalidConfig, minBackoff, maxBackoff, initial)
		}
		if maxDelay < minBackoff || maxDelay > maxBackoff {
			return fmt.Errorf("%w: maximum backoff must be between %s and %s (got %s)", ErrInvalidConfig, minBackoff, maxBackoff, maxDelay)
		}
		if initial > maxDelay {
			return fmt.Errorf("%w: initial backoff (%s) must not be more than maximum backoff (%s)", ErrInvalidConfig, initial, maxDelay)
		}
		cfg.BackoffInitial = initial
		cfg.BackoffMax = maxDelay
		return nil
	}
}

// WithResponseSizeMB sets the maximum response size in MiB read per request. The default is 10 MiB.
// Valid values are 1 through 128.
// If mb is out of range, WithResponseSizeMB returns an error that wraps [ErrInvalidConfig].
func WithResponseSizeMB(mb int) Option {
	return func(cfg *ClientConfig) error {
		if mb < minResponseSizeMB || mb > maxResponseSizeMB {
			return fmt.Errorf("%w: max response size must be between %d and %d MiB (got %d)", ErrInvalidConfig, minResponseSizeMB, maxResponseSizeMB, mb)
		}
		cfg.ResponseSizeMB = mb
		return nil
	}
}
