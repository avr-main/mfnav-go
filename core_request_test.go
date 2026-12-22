package mfnav

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type errReader struct {
	err error
}

func (er errReader) Read([]byte) (int, error) {
	return 0, er.err
}

func newFastTestClient(t *testing.T, baseURL string, retries int) *Client {
	t.Helper()

	cfg := DefaultConfig()
	cfg.BaseURL = baseURL
	cfg.Retries = retries
	cfg.BackoffInitial = time.Microsecond
	cfg.BackoffMax = 10 * time.Millisecond

	c, err := NewClientWithConfig(&cfg)
	if err != nil {
		t.Fatalf("NewClientWithConfig() unexpected error: %v", err)
	}
	return c
}

func TestClient_BuildURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		baseURL string
		path    string
		query   url.Values
		want    string
	}{
		{
			name:    "joins_cleanly",
			baseURL: "https://mfnav.in",
			path:    "/api/date/latest",
			want:    "https://mfnav.in/api/date/latest",
		},
		{
			name:    "trims_base_slash_and_adds_leading_path_slash",
			baseURL: "https://mfnav.in///",
			path:    "api/funds/100641",
			want:    "https://mfnav.in/api/funds/100641",
		},
		{
			name:    "preserves_trailing_slash",
			baseURL: "https://mfnav.in",
			path:    "/api/categories/",
			want:    "https://mfnav.in/api/categories/",
		},
		{
			name:    "encodes_query_parameters",
			baseURL: "https://mfnav.in",
			path:    "/api/funds/search",
			query:   url.Values{"q": {"sbi liquid"}, "page": {"2"}},
			want:    "https://mfnav.in/api/funds/search?page=2&q=sbi+liquid",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := &Client{baseURL: tc.baseURL}
			if got := c.buildURL(tc.path, tc.query); got != tc.want {
				t.Errorf("buildURL(%q, %v) = %q, want %q", tc.path, tc.query, got, tc.want)
			}
		})
	}
}

func TestClient_MakeRequest(t *testing.T) {
	t.Parallel()

	t.Run("nil_context", func(t *testing.T) {
		t.Parallel()
		c := newFastTestClient(t, "https://mfnav.in", 0)
		var nilCtx context.Context
		err := c.makeRequest(nilCtx, "/api/date/latest", nil, nil)
		if !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("makeRequest(nilCtx) err = %v, want ErrInvalidArgument", err)
		}
	})

	t.Run("success_headers_and_decode", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf("Method = %q, want GET", r.Method)
			}
			if r.URL.Path != "/api/categories/" {
				t.Errorf("Path = %q, want /api/categories/", r.URL.Path)
			}
			if got := r.Header.Get("Accept"); got != "application/json" {
				t.Errorf("Accept = %q, want application/json", got)
			}
			if got := r.Header.Get("User-Agent"); got != defaultUserAgent {
				t.Errorf("User-Agent = %q, want %q", got, defaultUserAgent)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"latest_nav_date":"2026-12-05"}`))
		}))
		t.Cleanup(srv.Close)

		c := newFastTestClient(t, srv.URL, 0)
		var out struct {
			LatestNAVDate string `json:"latest_nav_date"`
		}
		if err := c.makeRequest(t.Context(), "/api/categories/", nil, &out); err != nil {
			t.Fatalf("makeRequest() unexpected error: %v", err)
		}
		if out.LatestNAVDate != "2026-12-05" {
			t.Errorf("out.LatestNAVDate = %q, want %q", out.LatestNAVDate, "2026-12-05")
		}
	})

	t.Run("nil_output_skips_decode", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`not-json`))
		}))
		t.Cleanup(srv.Close)

		c := newFastTestClient(t, srv.URL, 0)
		if err := c.makeRequest(t.Context(), "/api/date/latest", nil, nil); err != nil {
			t.Fatalf("makeRequest(..., nil) unexpected error: %v", err)
		}
	})

	t.Run("invalid_json_returns_decode_error", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{invalid`))
		}))
		t.Cleanup(srv.Close)

		c := newFastTestClient(t, srv.URL, 0)
		var out map[string]any
		err := c.makeRequest(t.Context(), "/api/date/latest", nil, &out)
		if err == nil || !strings.Contains(err.Error(), "decode response") {
			t.Fatalf("makeRequest() err = %v, want decode response error", err)
		}
	})

	t.Run("response_size_limit_exact_and_exceeded", func(t *testing.T) {
		t.Parallel()
		payload := `{"ok":true}`
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(payload))
		}))
		t.Cleanup(srv.Close)

		cExact := newFastTestClient(t, srv.URL, 0)
		cExact.maxResponseBytes = int64(len(payload))
		var out map[string]bool
		if err := cExact.makeRequest(t.Context(), "/ok", nil, &out); err != nil {
			t.Fatalf("makeRequest(exact limit) unexpected error: %v", err)
		}
		if !out["ok"] {
			t.Errorf("out[ok] = false, want true")
		}

		cSmall := newFastTestClient(t, srv.URL, 0)
		cSmall.maxResponseBytes = int64(len(payload) - 1)
		err := cSmall.makeRequest(t.Context(), "/ok", nil, &out)
		if !errors.Is(err, ErrResponseTooLarge) {
			t.Fatalf("makeRequest(exceeded) err = %v, want ErrResponseTooLarge", err)
		}
	})

	t.Run("oversized_error_body_preserves_api_error", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(strings.Repeat("x", 64)))
		}))
		t.Cleanup(srv.Close)

		c := newFastTestClient(t, srv.URL, 0)
		c.maxResponseBytes = 8
		err := c.makeRequest(t.Context(), "/api/funds/INF000000000", nil, nil)
		if !errors.Is(err, ErrConflict) {
			t.Fatalf("makeRequest() err = %v, want ErrConflict", err)
		}
		apiErr, ok := errors.AsType[*APIError](err)
		if !ok {
			t.Fatalf("err is not *APIError: %v", err)
		}
		if len(apiErr.Body) != 8 {
			t.Errorf("len(apiErr.Body) = %d, want 8", len(apiErr.Body))
		}
	})

	t.Run("retries_5xx_then_succeeds", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if attempts.Add(1) < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"detail":"unavailable"}`))
				return
			}
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(srv.Close)

		c := newFastTestClient(t, srv.URL, 3)
		var out map[string]bool
		if err := c.makeRequest(t.Context(), "/retry", nil, &out); err != nil {
			t.Fatalf("makeRequest() unexpected error: %v", err)
		}
		if got := attempts.Load(); got != 3 {
			t.Errorf("attempts = %d, want 3", got)
		}
	})

	t.Run("retries_429_without_retry_after_using_backoff", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"detail":"rate limited"}`))
				return
			}
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(srv.Close)

		c := newFastTestClient(t, srv.URL, 2)
		var out map[string]bool
		if err := c.makeRequest(t.Context(), "/rate", nil, &out); err != nil {
			t.Fatalf("makeRequest() unexpected error: %v", err)
		}
		if got := attempts.Load(); got != 2 {
			t.Errorf("attempts = %d, want 2", got)
		}
	})

	t.Run("does_not_retry_429_when_retry_after_exceeds_backoff_max", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			attempts.Add(1)
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"detail":"rate limited"}`))
		}))
		t.Cleanup(srv.Close)

		c := newFastTestClient(t, srv.URL, 3)
		err := c.makeRequest(t.Context(), "/rate", nil, nil)
		if !errors.Is(err, ErrTooManyRequests) {
			t.Fatalf("makeRequest() err = %v, want ErrTooManyRequests", err)
		}
		if got := attempts.Load(); got != 1 {
			t.Errorf("attempts = %d, want 1", got)
		}
	})

	t.Run("does_not_retry_409_conflict", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"detail":"ambiguous ISIN"}`))
		}))
		t.Cleanup(srv.Close)

		c := newFastTestClient(t, srv.URL, 3)
		err := c.makeRequest(t.Context(), "/api/funds/INF000000000", nil, nil)
		if !errors.Is(err, ErrConflict) {
			t.Fatalf("makeRequest() err = %v, want ErrConflict", err)
		}
		if got := attempts.Load(); got != 1 {
			t.Errorf("attempts = %d, want 1", got)
		}
	})

	t.Run("retries_exhausted_returns_last_error", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		}))
		t.Cleanup(srv.Close)

		c := newFastTestClient(t, srv.URL, 2)
		err := c.makeRequest(t.Context(), "/err", nil, nil)
		if !errors.Is(err, ErrServer) {
			t.Fatalf("makeRequest() err = %v, want ErrServer", err)
		}
		if got := attempts.Load(); got != 3 {
			t.Errorf("attempts = %d, want 3 (1 initial + 2 retries)", got)
		}
	})

	t.Run("transport_error_retried_until_success", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		cfg := DefaultConfig()
		cfg.BaseURL = "https://mfnav.in"
		cfg.Retries = 2
		cfg.BackoffInitial = time.Microsecond
		cfg.BackoffMax = time.Millisecond
		cfg.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				if attempts.Add(1) == 1 {
					return nil, errors.New("temporary reset")
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				}, nil
			}),
		}

		c, err := NewClientWithConfig(&cfg)
		if err != nil {
			t.Fatalf("NewClientWithConfig() unexpected error: %v", err)
		}
		var out map[string]bool
		if err := c.makeRequest(t.Context(), "/ok", nil, &out); err != nil {
			t.Fatalf("makeRequest() unexpected error: %v", err)
		}
		if got := attempts.Load(); got != 2 {
			t.Errorf("attempts = %d, want 2", got)
		}
	})

	t.Run("context_canceled_during_retry_sleep", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		t.Cleanup(srv.Close)

		cfg := DefaultConfig()
		cfg.BaseURL = srv.URL
		cfg.Retries = 2
		cfg.BackoffInitial = time.Millisecond
		cfg.BackoffMax = 5 * time.Second
		c, err := NewClientWithConfig(&cfg)
		if err != nil {
			t.Fatalf("NewClientWithConfig() unexpected error: %v", err)
		}

		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()

		err = c.makeRequest(ctx, "/rate", nil, nil)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("makeRequest() err = %v, want context.DeadlineExceeded", err)
		}
	})
}

func TestClient_ReadResponse(t *testing.T) {
	t.Parallel()

	t.Run("unlimited_zero_reads_all", func(t *testing.T) {
		t.Parallel()
		c := &Client{maxResponseBytes: 0}
		body, exceeded, err := c.readResponse(strings.NewReader("hello"))
		if err != nil || exceeded || string(body) != "hello" {
			t.Errorf("readResponse() = (%q, %t, %v), want (%q, false, nil)", body, exceeded, err, "hello")
		}
	})

	t.Run("read_error_propagates", func(t *testing.T) {
		t.Parallel()
		readErr := errors.New("read failed")
		c := &Client{maxResponseBytes: 10}
		_, _, err := c.readResponse(errReader{err: readErr})
		if !errors.Is(err, readErr) {
			t.Errorf("readResponse() err = %v, want %v", err, readErr)
		}
	})
}

func TestClient_RetryAndBackoff(t *testing.T) {
	t.Parallel()

	c := &Client{
		backoffInitial: 100 * time.Millisecond,
		backoffMax:     5 * time.Second,
	}

	t.Run("429_with_retry_after_within_max", func(t *testing.T) {
		t.Parallel()
		delay, ok := c.retry(&APIError{StatusCode: http.StatusTooManyRequests, RetryAfter: 3 * time.Second}, false, 0)
		if !ok || delay != 3*time.Second {
			t.Errorf("retry(429, 3s) = (%s, %t), want (3s, true)", delay, ok)
		}
	})

	t.Run("429_with_retry_after_more_than_max", func(t *testing.T) {
		t.Parallel()
		delay, ok := c.retry(&APIError{StatusCode: http.StatusTooManyRequests, RetryAfter: 6 * time.Second}, false, 0)
		if ok || delay != 0 {
			t.Errorf("retry(429, 6s) = (%s, %t), want (0s, false)", delay, ok)
		}
	})

	t.Run("429_without_retry_after_uses_backoff", func(t *testing.T) {
		t.Parallel()
		delay, ok := c.retry(&APIError{StatusCode: http.StatusTooManyRequests}, false, 0)
		if !ok || delay < 0 || delay >= c.backoffInitial {
			t.Errorf("retry(429, no Retry-After) = (%s, %t), want delay in [0, %s) and true", delay, ok, c.backoffInitial)
		}
	})

	t.Run("5xx_with_retry_after_capped_at_max", func(t *testing.T) {
		t.Parallel()
		delay, ok := c.retry(&APIError{StatusCode: http.StatusServiceUnavailable, RetryAfter: 12 * time.Second}, false, 0)
		if !ok || delay != c.backoffMax {
			t.Errorf("retry(503, 12s) = (%s, %t), want (%s, true)", delay, ok, c.backoffMax)
		}
	})

	t.Run("5xx_without_retry_after_uses_backoff", func(t *testing.T) {
		t.Parallel()
		delay, ok := c.retry(&APIError{StatusCode: http.StatusInternalServerError}, false, 1)
		if !ok || delay < 0 || delay >= 2*c.backoffInitial {
			t.Errorf("retry(500) = (%s, %t), want delay in [0, %s) and true", delay, ok, 2*c.backoffInitial)
		}
	})

	t.Run("4xx_not_retried", func(t *testing.T) {
		t.Parallel()
		for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity} {
			if delay, ok := c.retry(&APIError{StatusCode: status}, true, 0); ok || delay != 0 {
				t.Errorf("retry(%d) = (%s, %t), want (0s, false)", status, delay, ok)
			}
		}
	})

	t.Run("non_http_retryable_and_non_retryable", func(t *testing.T) {
		t.Parallel()
		if _, ok := c.retry(errors.New("eof"), true, 0); !ok {
			t.Errorf("retry(retryable=true) = false, want true")
		}
		if delay, ok := c.retry(errors.New("permanent"), false, 0); ok || delay != 0 {
			t.Errorf("retry(retryable=false) = (%s, %t), want (0s, false)", delay, ok)
		}
	})

	t.Run("backoff_zero_initial_and_overflow_safe", func(t *testing.T) {
		t.Parallel()
		zeroClient := &Client{backoffInitial: 0, backoffMax: time.Second}
		if got := zeroClient.backoffDelay(3); got != 0 {
			t.Errorf("backoffDelay(zero initial) = %s, want 0", got)
		}

		overflowClient := &Client{backoffInitial: time.Duration(math.MaxInt64 / 2), backoffMax: 0}
		got := overflowClient.backoffDelay(5)
		if got < 0 {
			t.Errorf("backoffDelay(overflow) = %s, want non-negative", got)
		}
	})
}

func TestIsRetryableError(t *testing.T) {
	t.Parallel()

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()

	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want bool
	}{
		{name: "generic_network_error", ctx: t.Context(), err: errors.New("connection reset"), want: true},
		{name: "http_client_timeout_with_live_ctx", ctx: t.Context(), err: context.DeadlineExceeded, want: true},
		{name: "caller_ctx_canceled", ctx: canceledCtx, err: errors.New("connection reset"), want: false},
		{name: "wrapped_context_canceled", ctx: t.Context(), err: context.Canceled, want: false},
		{name: "unknown_authority", ctx: t.Context(), err: x509.UnknownAuthorityError{}, want: false},
		{name: "certificate_invalid", ctx: t.Context(), err: x509.CertificateInvalidError{}, want: false},
		{name: "hostname_error", ctx: t.Context(), err: x509.HostnameError{}, want: false},
		{name: "tls_record_header", ctx: t.Context(), err: tls.RecordHeaderError{}, want: false},
		{name: "system_roots_error", ctx: t.Context(), err: x509.SystemRootsError{}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isRetryableError(tc.ctx, tc.err); got != tc.want {
				t.Errorf("isRetryableError(%s) = %t, want %t", tc.name, got, tc.want)
			}
		})
	}
}

func TestSleepContext(t *testing.T) {
	t.Parallel()

	t.Run("non_positive_delay_returns_ctx_err", func(t *testing.T) {
		t.Parallel()
		if err := sleepContext(t.Context(), 0); err != nil {
			t.Errorf("sleepContext(live, 0) = %v, want nil", err)
		}
		canceledCtx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := sleepContext(canceledCtx, -time.Millisecond); !errors.Is(err, context.Canceled) {
			t.Errorf("sleepContext(canceled, -1ms) = %v, want context.Canceled", err)
		}
	})

	t.Run("completes_normal_wait", func(t *testing.T) {
		t.Parallel()
		if err := sleepContext(t.Context(), time.Millisecond); err != nil {
			t.Errorf("sleepContext(1ms) = %v, want nil", err)
		}
	})
}
