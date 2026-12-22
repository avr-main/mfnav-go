package mfnav

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// HTTP sentinel errors match [*APIError] values with [errors.Is].
var (
	// ErrBadRequest represents invalid request parameters or a validation failure (HTTP 400).
	ErrBadRequest = errors.New("mfnav: bad request")

	// ErrUnauthorized represents an unauthenticated request response (HTTP 401).
	ErrUnauthorized = errors.New("mfnav: unauthorized")

	// ErrForbidden represents a denied resource or proxy access response (HTTP 403).
	ErrForbidden = errors.New("mfnav: forbidden")

	// ErrNotFound represents a missing resource (HTTP 404).
	ErrNotFound = errors.New("mfnav: not found")

	// ErrConflict represents an ambiguous shared ISIN with no single active scheme (HTTP 409).
	ErrConflict = errors.New("mfnav: conflict")

	// ErrUnprocessableContent represents a server validation error (HTTP 422).
	ErrUnprocessableContent = errors.New("mfnav: unprocessable content")

	// ErrTooManyRequests represents a request that hits the per-IP rate limit (HTTP 429).
	ErrTooManyRequests = errors.New("mfnav: too many requests")

	// ErrServer represents a server-side failure in the mfnav.in API (HTTP 5xx).
	ErrServer = errors.New("mfnav: server error")
)

// SDK sentinel errors report local validation or response-size failures and match with [errors.Is].
var (
	// ErrInvalidConfig represents invalid client configuration (for example, a malformed base URL or out-of-range timeout).
	ErrInvalidConfig = errors.New("mfnav: invalid config")

	// ErrInvalidArgument represents an invalid method parameter (for example, a non-positive scheme code or malformed date).
	ErrInvalidArgument = errors.New("mfnav: invalid argument")

	// ErrResponseTooLarge represents a 2xx response body larger than the configured size limit.
	ErrResponseTooLarge = errors.New("mfnav: response too large")
)

// APIError represents a non-2xx HTTP response from the mfnav.in API.
// Use [errors.As] or [errors.AsType] with [*APIError] to inspect response metadata.
// Use [errors.Is] to match against HTTP sentinel errors ([ErrBadRequest], [ErrUnauthorized],
// [ErrForbidden], [ErrNotFound], [ErrConflict], [ErrUnprocessableContent], [ErrTooManyRequests], [ErrServer]).
type APIError struct {
	// StatusCode is the HTTP status code from the server.
	StatusCode int

	// Message is a human-readable message from the JSON detail field or the HTTP status text as a fallback.
	Message string

	// When the response includes a non-null detail field, Detail holds its raw JSON value.
	// [json.RawMessage] preserves string details, HTTP 409 candidate payloads and HTTP 422 validation arrays.
	Detail json.RawMessage

	// When the server sends a valid positive Retry-After header, RetryAfter holds that duration.
	// When no valid Retry-After header is present, RetryAfter is zero.
	RetryAfter time.Duration

	// Body holds an independent copy of the raw response bytes.
	Body []byte
}

// Error implements the error interface.
// If ae is nil, Error returns "mfnav: api error (<nil>)".
func (ae *APIError) Error() string {
	if ae == nil {
		return "mfnav: api error (<nil>)"
	}
	if ae.Message != "" {
		return fmt.Sprintf("mfnav: api error (status %d): %s", ae.StatusCode, ae.Message)
	}
	return fmt.Sprintf("mfnav: api error (status %d)", ae.StatusCode)
}

// Is reports whether ae matches a package HTTP sentinel error for [errors.Is].
// If ae is nil, Is returns false.
func (ae *APIError) Is(err error) bool {
	if ae == nil {
		return false
	}
	switch err {
	case ErrBadRequest:
		return ae.StatusCode == http.StatusBadRequest
	case ErrUnauthorized:
		return ae.StatusCode == http.StatusUnauthorized
	case ErrForbidden:
		return ae.StatusCode == http.StatusForbidden
	case ErrNotFound:
		return ae.StatusCode == http.StatusNotFound
	case ErrConflict:
		return ae.StatusCode == http.StatusConflict
	case ErrUnprocessableContent:
		return ae.StatusCode == http.StatusUnprocessableEntity
	case ErrTooManyRequests:
		return ae.StatusCode == http.StatusTooManyRequests
	case ErrServer:
		return ae.StatusCode >= 500 && ae.StatusCode <= 599
	default:
		return false
	}
}

// newAPIError constructs an [*APIError] from an HTTP status code, headers and body.
func newAPIError(statusCode int, headers http.Header, body []byte) *APIError {
	// Clone body so caller mutations cannot affect APIError.Body.
	apiErr := &APIError{
		StatusCode: statusCode,
		Body:       bytes.Clone(body),
	}
	if headers != nil {
		apiErr.RetryAfter = parseRetryAfter(headers.Get("Retry-After"), time.Now())
	}
	var envelope struct {
		Detail json.RawMessage `json:"detail"`
	}
	if len(body) > 0 && json.Unmarshal(body, &envelope) == nil {
		trimmed := bytes.TrimSpace(envelope.Detail)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			apiErr.Detail = bytes.Clone(trimmed)
			// Decode string details directly. For structured 409 or 422 payloads, store compact JSON.
			var msg string
			if json.Unmarshal(trimmed, &msg) == nil {
				apiErr.Message = strings.TrimSpace(msg)
			} else {
				var compact bytes.Buffer
				if json.Compact(&compact, trimmed) == nil {
					apiErr.Message = compact.String()
				} else {
					apiErr.Message = string(trimmed)
				}
			}
		}
	}
	if apiErr.Message == "" {
		apiErr.Message = http.StatusText(statusCode)
	}
	return apiErr
}

// maxRetryAfterSeconds is the largest integer second value that converts to [time.Duration] without int64 overflow.
const maxRetryAfterSeconds = math.MaxInt64 / int64(time.Second)

// parseRetryAfter parses an HTTP Retry-After header in delta-seconds or HTTP-date format.
// If after is empty, invalid, non-positive, in the past or overflows [time.Duration], parseRetryAfter returns 0.
func parseRetryAfter(after string, now time.Time) time.Duration {
	after = strings.TrimSpace(after)
	if after == "" {
		return 0
	}
	if sec, err := strconv.ParseInt(after, 10, 64); err == nil {
		if sec <= 0 || sec > maxRetryAfterSeconds {
			return 0
		}
		return time.Duration(sec) * time.Second
	}
	if t, err := http.ParseTime(after); err == nil {
		delay := t.Sub(now)
		if delay <= 0 {
			return 0
		}
		return delay
	}
	return 0
}
