package mfnav

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// makeRequest sends an HTTP GET request to path with optional query parameters.
// If output is non-nil, makeRequest decodes the JSON response body into output, which must be a non-nil pointer.
// If ctx is nil, makeRequest returns an error that wraps [ErrInvalidArgument].
func (c *Client) makeRequest(ctx context.Context, path string, query url.Values, output any) error {
	if ctx == nil {
		return fmt.Errorf("%w: context must not be nil", ErrInvalidArgument)
	}
	fullURL := c.buildURL(path, query)
	for attempt := 0; ; attempt++ {
		body, err, retryable := c.execute(ctx, fullURL)
		if err == nil {
			if output != nil {
				if err := json.Unmarshal(body, output); err != nil {
					return fmt.Errorf("mfnav: decode response: %w", err)
				}
			}
			return nil
		}
		if attempt >= c.retries {
			return err
		}
		delay, shouldRetry := c.retry(err, retryable, attempt)
		if !shouldRetry {
			return err
		}
		if sleepErr := sleepContext(ctx, delay); sleepErr != nil {
			return sleepErr
		}
	}
}

// buildURL joins the client base URL, path and encoded query parameters into a request URL.
// buildURL preserves trailing slashes on path (for example, /api/categories/).
func (c *Client) buildURL(path string, query url.Values) string {
	base := strings.TrimRight(c.baseURL, "/")
	if path != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	full := base + path
	if encoded := query.Encode(); encoded != "" {
		full += "?" + encoded
	}
	return full
}

// execute sends one HTTP GET request and closes the response body before it returns.
func (c *Client) execute(ctx context.Context, fullURL string) (body []byte, err error, retryable bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("mfnav: build request: %w", err), false
	}
	req.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mfnav: send request: %w", err), isRetryableError(ctx, err)
	}
	defer res.Body.Close()
	body, exceeded, err := c.readResponse(res.Body)
	if err != nil {
		return nil, fmt.Errorf("mfnav: read response body: %w", err), isRetryableError(ctx, err)
	}
	// Check non-2xx status before exceeded so oversized error bodies preserve their HTTP status.
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, newAPIError(res.StatusCode, res.Header, body), false
	}
	if exceeded {
		return nil, fmt.Errorf("%w: response body is larger than limit of %d bytes", ErrResponseTooLarge, c.maxResponseBytes), false
	}
	return body, nil, false
}

// When maxResponseBytes is positive, readResponse reads a maximum of maxResponseBytes bytes from reader.
// If the response is larger than maxResponseBytes, readResponse truncates body to maxResponseBytes and returns true for exceeded.
func (c *Client) readResponse(reader io.Reader) (body []byte, exceeded bool, err error) {
	if c.maxResponseBytes <= 0 || c.maxResponseBytes == math.MaxInt64 {
		body, err = io.ReadAll(reader)
		return body, false, err
	}
	// Read one byte past maxResponseBytes to find oversized bodies without a full stream read.
	body, err = io.ReadAll(io.LimitReader(reader, c.maxResponseBytes+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(body)) > c.maxResponseBytes {
		return body[:c.maxResponseBytes], true, nil
	}
	return body, false, nil
}

// retry reports whether a failed request is retryable and returns the wait duration before the next retry.
func (c *Client) retry(err error, retryable bool, attempt int) (time.Duration, bool) {
	if apiErr, ok := errors.AsType[*APIError](err); ok {
		switch {
		case apiErr.StatusCode == http.StatusTooManyRequests:
			// Per-IP rate limit is 120 requests per minute.
			// When Retry-After is positive, obey it if it is not more than backoffMax. Otherwise, use exponential backoff.
			if apiErr.RetryAfter > 0 {
				if c.backoffMax > 0 && apiErr.RetryAfter > c.backoffMax {
					return 0, false
				}
				return apiErr.RetryAfter, true
			}
			return c.backoffDelay(attempt), true
		case apiErr.StatusCode >= 500 && apiErr.StatusCode <= 599:
			if apiErr.RetryAfter > 0 {
				delay := apiErr.RetryAfter
				if c.backoffMax > 0 && delay > c.backoffMax {
					delay = c.backoffMax
				}
				return delay, true
			}
			return c.backoffDelay(attempt), true
		default:
			return 0, false
		}
	}
	if retryable {
		return c.backoffDelay(attempt), true
	}
	return 0, false
}

// backoffDelay computes an overflow-safe exponential backoff duration with full jitter.
func (c *Client) backoffDelay(attempt int) time.Duration {
	delay := c.backoffInitial
	if delay <= 0 {
		return 0
	}
	for range attempt {
		if c.backoffMax > 0 && delay >= c.backoffMax {
			delay = c.backoffMax
			break
		}
		// Guard against int64 overflow before multiplication.
		if delay > math.MaxInt64/2 {
			delay = time.Duration(math.MaxInt64)
			break
		}
		delay *= 2
	}
	if c.backoffMax > 0 && delay > c.backoffMax {
		delay = c.backoffMax
	}
	return time.Duration(rand.Int64N(int64(delay)))
}

// isRetryableError reports whether a non-HTTP transport error is safe to retry for a GET request.
func isRetryableError(ctx context.Context, err error) bool {
	// Per-request http.Client.Timeout errors wrap context.DeadlineExceeded while ctx.Err() is nil.
	// Only caller context cancellation or expiration stops retries.
	if ctx.Err() != nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	// Do not retry permanent TLS or certificate verification failures.
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); ok {
		return false
	}
	if _, ok := errors.AsType[x509.CertificateInvalidError](err); ok {
		return false
	}
	if _, ok := errors.AsType[x509.HostnameError](err); ok {
		return false
	}
	if _, ok := errors.AsType[tls.RecordHeaderError](err); ok {
		return false
	}
	if _, ok := errors.AsType[x509.SystemRootsError](err); ok {
		return false
	}
	return true
}

// sleepContext waits for delay.
// If ctx is canceled before delay finishes, sleepContext returns ctx.Err().
func sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
